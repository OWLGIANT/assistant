package services

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/schedule"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/tool"
)

// TaskService 任务服务：统一代码任务模型（需求 → LLM 生成代码 → 确认 → 隔离执行）。
type TaskService struct {
	store   *store.Store
	CodeGen *TaskCodeGenerator
}

// NewTaskService 创建任务服务
func NewTaskService(store *store.Store, cfg *config.Settings) *TaskService {
	return &TaskService{
		store:   store,
		CodeGen: NewTaskCodeGenerator(cfg, store),
	}
}

// generateDraft 由大模型生成代码并创建草稿任务。
func (s *TaskService) generateDraft(ctx context.Context, userID string, req GenerateTaskRequest, previousCode, failureLogs string, fixCount int) (*models.BackgroundTask, error) {
	template := models.GetTaskTemplate(req.TemplateID)
	if template == nil {
		return nil, fmt.Errorf("无效的任务模板: %s", req.TemplateID)
	}

	runtime := models.TaskRuntime(req.Runtime)
	if runtime == "" {
		runtime = models.TaskRuntime(template.Runtime)
	}
	if runtime != models.RuntimeDocker && runtime != models.RuntimeK3s {
		return nil, fmt.Errorf("无效的执行环境: %s（可选 docker / k3s）", req.Runtime)
	}

	taskMode := req.Mode
	scheduleSpec := req.Schedule
	var err error
	if req.IsRecurring {
		taskMode = models.TaskModeRecurring
	}
	if taskMode == "" && scheduleSpec != "" {
		taskMode = models.TaskModeRecurring
	}
	generatingMode := taskMode == ""
	if generatingMode {
		taskMode, scheduleSpec, err = s.CodeGen.GenerateTaskMode(ctx, userID, req.LLMKeyID, req.Requirement)
		if err != nil {
			return nil, err
		}
	}
	if taskMode == models.TaskModeRecurring && scheduleSpec == "" {
		if generatingMode {
			return nil, fmt.Errorf("运行计划不明确，请描述清楚重复频率和时间")
		}
	}
	if taskMode != models.TaskModeOneShot && taskMode != models.TaskModeRecurring && taskMode != models.TaskModeService {
		return nil, fmt.Errorf("无效的任务运行方式: %s", taskMode)
	}
	if taskMode == models.TaskModeService {
		runtime = models.RuntimeK3s
	}
	code, err := s.CodeGen.GenerateCode(ctx, userID, req.LLMKeyID, template, req.Requirement, taskMode, previousCode, failureLogs)
	if err != nil {
		return nil, err
	}

	task := &models.BackgroundTask{
		UserID:         userID,
		TemplateID:     template.ID,
		Name:           req.Name,
		Requirement:    req.Requirement,
		Code:           code,
		Mode:           taskMode,
		Runtime:        runtime,
		Image:          req.Image,
		MemoryGB:       req.MemoryGB,
		CPU:            req.CPU,
		TimeoutMinutes: req.TimeoutMinutes,
		ConfirmStatus:  models.ConfirmPending,
		Status:         models.TaskStatusDraft,
		MaxRetries:     req.MaxRetries,
		FixCount:       fixCount,
	}
	if task.Image == "" {
		task.Image = template.Image
	}
	if task.Name == "" {
		task.Name = template.Name
	}
	if task.MemoryGB <= 0 {
		task.MemoryGB = 1
	}
	if task.CPU <= 0 {
		task.CPU = 1
	}
	if task.TimeoutMinutes <= 0 {
		task.TimeoutMinutes = 30
	}
	if task.MaxRetries <= 0 {
		task.MaxRetries = 1
	}

	// 定时任务：校验 Cron 表达式并计算首次执行时间
	if taskMode == models.TaskModeRecurring {
		if scheduleSpec == "" {
			return nil, fmt.Errorf("循环任务缺少运行计划")
		}
		nextRun, err := schedule.NextRun(scheduleSpec, time.Now())
		if err != nil {
			if generatingMode {
				return nil, fmt.Errorf("Agent 生成的循环计划无效，请重新描述频率和时间")
			}
			return nil, err
		}
		task.IsRecurring = true
		task.Schedule = scheduleSpec
		task.NextRunAt = &nextRun
	} else if scheduleSpec != "" {
		return nil, fmt.Errorf("该运行方式不应包含循环计划")
	}

	if err := s.store.CreateTask(task); err != nil {
		return nil, fmt.Errorf("创建任务失败: %w", err)
	}
	return task, nil
}

// GenerateTask 大模型根据需求生成代码，创建待确认的草稿任务。
func (s *TaskService) GenerateTask(ctx context.Context, userID string, req GenerateTaskRequest) (*models.BackgroundTask, error) {
	if req.Requirement == "" {
		return nil, fmt.Errorf("任务需求不能为空")
	}
	return s.generateDraft(ctx, userID, req, "", "", 0)
}

// FixTask 执行失败后，让大模型读取失败日志修复代码；生成新草稿等待再次确认。
func (s *TaskService) FixTask(ctx context.Context, id, userID string) (*models.BackgroundTask, error) {
	task, err := s.store.GetTaskByUser(id, userID)
	if err != nil {
		return nil, err
	}
	if task.Status != models.TaskStatusFailed && task.Status != models.TaskStatusTimeout {
		return nil, fmt.Errorf("只有失败或超时的任务才能修复")
	}
	if task.Code == "" {
		return nil, fmt.Errorf("任务没有可修复的代码")
	}

	req := GenerateTaskRequest{
		TemplateID:     task.TemplateID,
		Name:           task.Name,
		Requirement:    task.Requirement,
		Mode:           task.Mode,
		Runtime:        string(task.Runtime),
		Image:          task.Image,
		MemoryGB:       task.MemoryGB,
		CPU:            task.CPU,
		TimeoutMinutes: task.TimeoutMinutes,
		MaxRetries:     task.MaxRetries,
		IsRecurring:    task.IsRecurring,
		Schedule:       task.Schedule,
	}

	// 失败日志截取尾部，避免超出上下文
	logs := task.Logs
	if len(logs) > 6000 {
		logs = logs[len(logs)-6000:]
	}
	if task.Error != "" {
		logs = "错误: " + task.Error + "\n" + logs
	}

	fixed, err := s.generateDraft(ctx, userID, req, task.Code, logs, task.FixCount+1)
	if err != nil {
		return nil, err
	}
	return fixed, nil
}

// ConfirmTask 用户确认代码，任务进入执行队列。
func (s *TaskService) ConfirmTask(ctx context.Context, id, userID string) (*models.BackgroundTask, error) {
	task, err := s.store.GetTaskByUser(id, userID)
	if err != nil {
		return nil, err
	}
	if task.Status != models.TaskStatusDraft {
		return nil, fmt.Errorf("只有草稿任务需要确认（当前状态: %s）", task.Status)
	}
	if task.Code == "" {
		return nil, fmt.Errorf("任务代码为空，无法确认")
	}
	if task.PreflightStatus != "passed" || task.PreflightCodeHash != taskCodeHash(task.Code) {
		return nil, fmt.Errorf("请先对当前代码运行 sandbox 预检并通过")
	}
	if task.Mode == models.TaskModeService {
		if task.Runtime != models.RuntimeK3s {
			return nil, fmt.Errorf("持续在线服务需要 K8s 执行环境")
		}
		service, err := tool.StartUserCodeServiceInK3s(ctx, tool.CodeRunOptions{
			TaskID: task.ID, Code: task.Code, Image: task.Image,
			MemoryGB: task.MemoryGB, CPU: task.CPU,
		})
		if err != nil {
			return nil, fmt.Errorf("启动持续服务失败: %w", err)
		}
		if err := s.store.UpdateTask(id, map[string]interface{}{
			"status": models.TaskStatusRunning, "confirm_status": models.ConfirmConfirmed,
			"run_id": service.DeploymentName, "started_at": time.Now(),
			"completed_at": nil, "progress": 0, "progress_message": "",
		}); err != nil {
			_ = tool.StopUserCodeServiceInK3s(context.Background(), service.DeploymentName)
			return nil, fmt.Errorf("保存服务状态失败: %w", err)
		}
		return s.store.GetTaskByUser(id, userID)
	}

	updates := map[string]interface{}{
		"status":         models.TaskStatusPending,
		"confirm_status": models.ConfirmConfirmed,
	}
	if task.IsRecurring {
		updates["enabled"] = true
	}
	if err := s.store.UpdateTask(id, updates); err != nil {
		return nil, fmt.Errorf("确认任务失败: %w", err)
	}
	return s.store.GetTaskByUser(id, userID)
}

func taskCodeHash(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:])
}

// PreflightTask 在 Docker sandbox 中试运行草稿代码；代码变更会使预检失效。
func (s *TaskService) PreflightTask(ctx context.Context, id, userID string) (map[string]interface{}, error) {
	task, err := s.store.GetTaskByUser(id, userID)
	if err != nil {
		return nil, err
	}
	if task.Status != models.TaskStatusDraft {
		return nil, fmt.Errorf("只有草稿任务可以预检")
	}
	if task.Code == "" {
		return nil, fmt.Errorf("代码为空，无法预检")
	}
	preflightTimeout := task.TimeoutMinutes
	if preflightTimeout <= 0 || preflightTimeout > 5 {
		preflightTimeout = 5
	}
	runtime := task.Runtime
	if runtime == models.RuntimeDocker && !tool.DockerSandboxReady(task.Image) && tool.K3sRuntimeAvailable() {
		runtime = models.RuntimeK3s
		if err := s.store.UpdateTask(id, map[string]interface{}{"runtime": runtime}); err != nil {
			return nil, fmt.Errorf("切换到可用的 K3s 预检环境失败: %w", err)
		}
		task.Runtime = runtime
	}
	opts := tool.CodeRunOptions{
		TaskID: task.ID + "-preflight", Code: task.Code, Image: task.Image,
		MemoryGB: task.MemoryGB, CPU: task.CPU, TimeoutMinutes: preflightTimeout,
		PreflightOnly: task.Mode == models.TaskModeService,
	}
	var output map[string]interface{}
	status := "failed"
	if runtime == models.RuntimeK3s {
		result := tool.RunUserCodeInK3s(ctx, opts)
		b, _ := json.Marshal(result)
		_ = json.Unmarshal(b, &output)
		if result.Status == "completed" && result.ExitCode != nil && *result.ExitCode == 0 {
			status = "passed"
		}
	} else {
		result := tool.RunUserCodeInDocker(ctx, opts)
		b, _ := json.Marshal(result)
		_ = json.Unmarshal(b, &output)
		if result.Status == "completed" && result.ExitCode != nil && *result.ExitCode == 0 {
			status = "passed"
		}
	}
	if err := s.store.UpdateTask(id, map[string]interface{}{
		"preflight_status":    status,
		"preflight_code_hash": taskCodeHash(task.Code),
		"preflight_output":    output,
	}); err != nil {
		return nil, fmt.Errorf("保存预检结果失败: %w", err)
	}
	return output, nil
}

// UpdateTaskCode 用户在确认前手工修改生成的代码。
func (s *TaskService) UpdateTaskCode(ctx context.Context, id, userID, code string) error {
	task, err := s.store.GetTaskByUser(id, userID)
	if err != nil {
		return err
	}
	if task.Status != models.TaskStatusDraft {
		return fmt.Errorf("只有草稿任务可以修改代码")
	}
	if code == "" {
		return fmt.Errorf("代码不能为空")
	}
	return s.store.UpdateTask(id, map[string]interface{}{
		"code": code, "preflight_status": "", "preflight_code_hash": "", "preflight_output": nil,
	})
}

// GetTask 获取任务详情
func (s *TaskService) GetTask(ctx context.Context, id, userID string) (*models.BackgroundTask, error) {
	task, err := s.store.GetTaskByUser(id, userID)
	if err != nil {
		return nil, err
	}
	s.syncServiceStates(ctx, []*models.BackgroundTask{task})
	if task.Mode == models.TaskModeService {
		if logs, err := tool.GetUserCodeServiceLogs(ctx, task.ID); err == nil {
			task.Logs = logs
		}
	}
	return task, nil
}

func (s *TaskService) syncServiceStates(ctx context.Context, tasks []*models.BackgroundTask) {
	var names []string
	byName := make(map[string]*models.BackgroundTask)
	for _, task := range tasks {
		if task.Mode == models.TaskModeService && task.RunID != "" {
			names = append(names, task.RunID)
			byName[task.RunID] = task
		}
	}
	states, err := tool.GetUserCodeServiceStates(ctx, names)
	if err != nil {
		return
	}
	for name, state := range states {
		task := byName[name]
		switch state {
		case "running":
			task.Status = models.TaskStatusRunning
		case "pending", "missing":
			task.Status = models.TaskStatusPending
		}
	}
}

// ListTasks 获取任务列表
func (s *TaskService) ListTasks(ctx context.Context, userID string, req ListTasksRequest) (*ListTasksResponse, error) {
	filters := store.TaskListFilters{
		Status:      req.Status,
		Type:        req.Type,
		IsRecurring: req.IsRecurring,
		Limit:       req.Limit,
		Offset:      req.Offset,
		OrderBy:     req.OrderBy,
		Order:       req.Order,
	}

	tasks, total, err := s.store.ListTasks(userID, filters)
	if err != nil {
		return nil, fmt.Errorf("获取任务列表失败: %w", err)
	}
	s.syncServiceStates(ctx, tasks)

	return &ListTasksResponse{
		Total: total,
		Items: tasks,
	}, nil
}

// CancelTask 取消任务
func (s *TaskService) CancelTask(ctx context.Context, id, userID string) error {
	task, err := s.store.GetTaskByUser(id, userID)
	if err != nil {
		return err
	}
	if task.Mode == models.TaskModeService && task.RunID != "" {
		if err := tool.StopUserCodeServiceInK3s(ctx, task.RunID); err != nil {
			return fmt.Errorf("停止持续服务失败: %w", err)
		}
	}
	return s.store.CancelTask(id, userID)
}

// RetryTask 重试任务
func (s *TaskService) RetryTask(ctx context.Context, id, userID string) error {
	return s.store.RetryTask(id, userID)
}

// DeleteTask 删除任务
func (s *TaskService) DeleteTask(ctx context.Context, id, userID string) error {
	task, err := s.store.GetTaskByUser(id, userID)
	if err != nil {
		return err
	}
	if task.Status == models.TaskStatusPending || task.Status == models.TaskStatusRunning {
		return fmt.Errorf("无法删除进行中的任务")
	}
	return s.store.DeleteTask(id)
}

// GetTaskStats 获取任务统计
func (s *TaskService) GetTaskStats(ctx context.Context, userID string) (map[string]interface{}, error) {
	return s.store.GetTaskStats(userID)
}

// SetTaskEnabled 启用/停用定时任务；启用时重新计算下次执行时间。
func (s *TaskService) SetTaskEnabled(ctx context.Context, id, userID string, enabled bool) error {
	var nextRun *time.Time
	if enabled {
		task, err := s.store.GetTaskByUser(id, userID)
		if err != nil {
			return err
		}
		if !task.IsRecurring {
			return fmt.Errorf("该任务不是定时任务")
		}
		if task.Status == models.TaskStatusCancelled {
			return fmt.Errorf("已取消的定时任务不能重新启用，请创建新任务")
		}
		if task.ConfirmStatus != models.ConfirmConfirmed || task.PreflightStatus != "passed" || task.PreflightCodeHash != taskCodeHash(task.Code) {
			return fmt.Errorf("任务必须先通过当前代码的 sandbox 预检并确认，才能启用定时运行")
		}
		if task.Schedule == "" {
			return fmt.Errorf("定时任务缺少 schedule 配置")
		}
		next, err := schedule.NextRun(task.Schedule, time.Now())
		if err != nil {
			return err
		}
		nextRun = &next
	}
	return s.store.SetTaskEnabled(id, userID, enabled, nextRun)
}

// GetTemplates 获取任务模板列表（按分类分组）
func (s *TaskService) GetTemplates(ctx context.Context) map[string][]models.TaskTemplate {
	return models.GetTemplatesByCategory()
}

// CreateCodeTask 用户直接提交代码创建任务（不经过大模型生成）。
func (s *TaskService) CreateCodeTask(ctx context.Context, userID string, req CreateCodeTaskRequest) (*models.BackgroundTask, error) {
	if req.Code == "" {
		return nil, fmt.Errorf("代码不能为空")
	}
	template := models.GetTaskTemplate(req.TemplateID)
	if template == nil {
		return nil, fmt.Errorf("无效的任务模板: %s", req.TemplateID)
	}

	runtime := models.TaskRuntime(req.Runtime)
	if runtime == "" {
		runtime = models.TaskRuntime(template.Runtime)
	}
	if runtime != models.RuntimeDocker && runtime != models.RuntimeK3s {
		return nil, fmt.Errorf("无效的执行环境: %s", req.Runtime)
	}

	task := &models.BackgroundTask{
		UserID:         userID,
		TemplateID:     template.ID,
		Name:           req.Name,
		Requirement:    req.Requirement,
		Code:           req.Code,
		Mode:           req.Mode,
		Runtime:        runtime,
		Image:          req.Image,
		MemoryGB:       req.MemoryGB,
		CPU:            req.CPU,
		TimeoutMinutes: req.TimeoutMinutes,
		ConfirmStatus:  models.ConfirmPending,
		Status:         models.TaskStatusDraft,
		MaxRetries:     req.MaxRetries,
	}
	if task.Mode == "" {
		task.Mode = models.TaskModeOneShot
	}
	if req.IsRecurring {
		task.Mode = models.TaskModeRecurring
	}
	if task.Mode == models.TaskModeService {
		task.Runtime = models.RuntimeK3s
	}
	if task.Mode != models.TaskModeOneShot && task.Mode != models.TaskModeRecurring && task.Mode != models.TaskModeService {
		return nil, fmt.Errorf("无效的任务运行方式: %s", task.Mode)
	}
	if task.Image == "" {
		task.Image = template.Image
	}
	if task.Name == "" {
		task.Name = template.Name
	}
	if task.MemoryGB <= 0 {
		task.MemoryGB = 1
	}
	if task.CPU <= 0 {
		task.CPU = 1
	}
	if task.TimeoutMinutes <= 0 {
		task.TimeoutMinutes = 30
	}
	if task.MaxRetries <= 0 {
		task.MaxRetries = 1
	}

	if task.Mode == models.TaskModeRecurring {
		if req.Schedule == "" {
			return nil, fmt.Errorf("循环任务缺少运行计划")
		}
		nextRun, err := schedule.NextRun(req.Schedule, time.Now())
		if err != nil {
			return nil, err
		}
		task.IsRecurring = true
		task.Schedule = req.Schedule
		task.NextRunAt = &nextRun
	}

	if err := s.store.CreateTask(task); err != nil {
		return nil, fmt.Errorf("创建任务失败: %w", err)
	}
	return task, nil
}

// GenerateTaskRequest 大模型生成任务的请求。
type GenerateTaskRequest struct {
	TemplateID     string          `json:"template_id" binding:"required"`
	Name           string          `json:"name"`
	Requirement    string          `json:"requirement" binding:"required"`
	Runtime        string          `json:"runtime"` // docker / k3s，缺省用模板建议
	Mode           models.TaskMode `json:"mode,omitempty"`
	Image          string          `json:"image,omitempty"`
	MemoryGB       float64         `json:"memory_gb"`
	CPU            float64         `json:"cpu"`
	TimeoutMinutes int             `json:"timeout_minutes"`
	MaxRetries     int             `json:"max_retries"`
	LLMKeyID       int64           `json:"llm_key_id"` // 用户自带模型端点，0 用服务端默认
	IsRecurring    bool            `json:"is_recurring"`
	Schedule       string          `json:"schedule"`
}

// CreateCodeTaskRequest 直接提交代码创建任务。
type CreateCodeTaskRequest struct {
	TemplateID     string          `json:"template_id" binding:"required"`
	Name           string          `json:"name"`
	Requirement    string          `json:"requirement"`
	Code           string          `json:"code" binding:"required"`
	Runtime        string          `json:"runtime"`
	Mode           models.TaskMode `json:"mode,omitempty"`
	Image          string          `json:"image,omitempty"`
	MemoryGB       float64         `json:"memory_gb"`
	CPU            float64         `json:"cpu"`
	TimeoutMinutes int             `json:"timeout_minutes"`
	MaxRetries     int             `json:"max_retries"`
	IsRecurring    bool            `json:"is_recurring"`
	Schedule       string          `json:"schedule"`
}

// UpdateCodeRequest 修改草稿代码。
type UpdateCodeRequest struct {
	Code string `json:"code" binding:"required"`
}

// ListTasksRequest 任务列表请求
type ListTasksRequest struct {
	Status      string `form:"status"`
	Type        string `form:"type"`
	IsRecurring *bool  `form:"is_recurring"`
	Limit       int    `form:"limit"`
	Offset      int    `form:"offset"`
	OrderBy     string `form:"order_by"`
	Order       string `form:"order"`
}

// ListTasksResponse 任务列表响应
type ListTasksResponse struct {
	Total int64                    `json:"total"`
	Items []*models.BackgroundTask `json:"items"`
}
