package models

import "time"

// TaskStatus 任务状态
type TaskStatus string

const (
	TaskStatusDraft     TaskStatus = "draft"     // 大模型已生成代码，等待用户确认
	TaskStatusPending   TaskStatus = "pending"   // 等待执行
	TaskStatusRunning   TaskStatus = "running"   // 执行中
	TaskStatusCompleted TaskStatus = "completed" // 已完成
	TaskStatusFailed    TaskStatus = "failed"    // 失败
	TaskStatusTimeout   TaskStatus = "timeout"   // 超时
	TaskStatusCancelled TaskStatus = "cancelled" // 已取消
)

// TaskRuntime 任务执行环境
type TaskRuntime string

const (
	RuntimeDocker TaskRuntime = "docker" // Docker 沙箱执行（默认）
	RuntimeK3s    TaskRuntime = "k3s"    // K8s/K3s 集群执行
)

// TaskMode 描述任务的生命周期，而不是它使用的计算环境。
type TaskMode string

const (
	TaskModeOneShot   TaskMode = "one_shot"
	TaskModeRecurring TaskMode = "recurring"
	TaskModeService   TaskMode = "service"
)

// ConfirmStatus 用户确认状态
const (
	ConfirmPending   = "pending"   // 等待用户确认代码
	ConfirmConfirmed = "confirmed" // 用户已确认，允许执行
)

// BackgroundTask 后台任务模型。
//
// 统一模型：用户向大模型描述需求 → 大模型生成 Python 代码 → 用户确认 →
// 在隔离环境（Docker 沙箱或 K8s Job）中执行。定时任务、量化回测等
// 都是通过模板（预设镜像 + 引导 Prompt）和触发方式（一次性/cron）组合出来的，
// 不再是独立的任务类型。
type BackgroundTask struct {
	ID     string `json:"id" gorm:"primaryKey"`
	UserID string `json:"user_id" gorm:"not null;index"`

	// 模板与展示
	TemplateID string `json:"template_id" gorm:"not null;index"` // 关联 TaskTemplate.ID
	Name       string `json:"name,omitempty"`

	// 用户需求与大模型生成的产物
	Requirement       string                 `json:"requirement" gorm:"type:text"`    // 用户的自然语言需求
	Code              string                 `json:"code,omitempty" gorm:"type:text"` // 大模型生成的 Python 代码
	FixCount          int                    `json:"fix_count" gorm:"default:0"`      // 失败后让大模型修复的次数
	PreflightStatus   string                 `json:"preflight_status" gorm:"default:''"`
	PreflightCodeHash string                 `json:"preflight_code_hash,omitempty" gorm:"size:64"`
	PreflightOutput   map[string]interface{} `json:"preflight_output,omitempty" gorm:"serializer:json"`

	// 执行环境
	Mode           TaskMode    `json:"mode" gorm:"not null;default:'one_shot';index"`
	Runtime        TaskRuntime `json:"runtime" gorm:"not null;default:'docker'"`
	Image          string      `json:"image,omitempty"` // 覆盖模板默认镜像
	MemoryGB       float64     `json:"memory_gb" gorm:"default:1"`
	CPU            float64     `json:"cpu" gorm:"default:1"`
	TimeoutMinutes int         `json:"timeout_minutes" gorm:"default:30"`

	// 确认状态：draft 任务必须经用户确认后才进入执行队列
	ConfirmStatus string `json:"confirm_status" gorm:"not null;default:'pending'"`

	Status TaskStatus `json:"status" gorm:"not null;default:'draft';index"`

	// 输出结果
	Output map[string]interface{} `json:"output,omitempty" gorm:"serializer:json"`

	// 执行信息
	WorkerID   string `json:"worker_id,omitempty"`
	RunID      string `json:"run_id,omitempty"`
	ExitCode   *int   `json:"exit_code,omitempty"`
	DurationMs *int   `json:"duration_ms,omitempty"`

	// 进度
	Progress        int    `json:"progress" gorm:"default:0"`
	ProgressMessage string `json:"progress_message,omitempty"`

	// 日志和错误
	Logs      string `json:"logs,omitempty" gorm:"type:text"`
	Error     string `json:"error,omitempty" gorm:"type:text"`
	ErrorType string `json:"error_type,omitempty"`

	// 重试
	RetryCount int `json:"retry_count" gorm:"default:0"`
	MaxRetries int `json:"max_retries" gorm:"default:3"`

	// 优先级
	Priority int `json:"priority" gorm:"default:5"`

	// 定时任务字段
	IsRecurring  bool       `json:"is_recurring" gorm:"default:false"`
	Schedule     string     `json:"schedule,omitempty"` // Cron 表达式
	Enabled      bool       `json:"enabled" gorm:"default:true"`
	NextRunAt    *time.Time `json:"next_run_at,omitempty"`
	LastRunAt    *time.Time `json:"last_run_at,omitempty"`
	ParentTaskID *string    `json:"parent_task_id,omitempty"` // 定时任务的执行记录指向父任务

	// 时间戳
	CreatedAt   time.Time  `json:"created_at" gorm:"autoCreateTime"`
	UpdatedAt   time.Time  `json:"updated_at" gorm:"autoUpdateTime"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
	DeletedAt   *time.Time `json:"deleted_at,omitempty" gorm:"index"`
}

// TableName 指定表名
func (BackgroundTask) TableName() string {
	return "background_tasks"
}

// TaskTemplate 任务模板：预设镜像 + 引导大模型写代码的系统提示。
//
// 模板不是任务类型，而是"大模型生成什么代码、用什么镜像跑"的预设组合。
type TaskTemplate struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Category    string `json:"category"`
	Description string `json:"description"`
	Image       string `json:"image"`    // 默认执行镜像
	Deps        string `json:"deps"`     // 镜像内预装的依赖说明
	Runtime     string `json:"runtime"`  // 建议执行环境: docker / k3s
	Guidance    string `json:"guidance"` // 引导大模型生成代码的系统提示片段
}

// AllTaskTemplates 内置模板注册表。
var AllTaskTemplates = []TaskTemplate{
	{
		ID:          "python_general",
		Name:        "通用 Python 脚本",
		Category:    "代码执行",
		Description: "描述任意需求，大模型生成 Python 脚本并在隔离容器中执行",
		Image:       "python:3.13-slim",
		Deps:        "仅标准库",
		Runtime:     "docker",
		Guidance: "你是后端任务代码生成器。根据用户需求编写一段自包含的 Python 脚本（单文件 main.py），" +
			"在断网的 Docker 容器中运行。注意：容器无网络，不能 pip install，只能用标准库；" +
			"脚本结束后打印执行结果摘要到 stdout。只输出代码，用 ```python 包裹。",
	},
	{
		ID:          "data_analysis",
		Name:        "数据分析",
		Category:    "数据处理",
		Description: "使用 CSV 和 Python 标准库进行数据清洗与统计分析",
		Image:       "python:3.13-slim",
		Deps:        "仅标准库",
		Runtime:     "docker",
		Guidance: "你是数据分析任务代码生成器。根据用户需求编写 Python 脚本（单文件 main.py），" +
			"使用 csv、statistics、datetime 等 Python 标准库完成数据处理与统计，分析结论 print 到 stdout。" +
			"容器无网络，输入数据需用户在需求中给出（内联数据或已挂载的 /work 下文件）。" +
			"只输出代码，用 ```python 包裹。",
	},
	{
		ID:          "quant_backtest",
		Name:        "量化交易回测",
		Category:    "量化交易",
		Description: "策略回测、因子分析和参数分析，支持 CSV 行情数据",
		Image:       "python:3.13-slim",
		Deps:        "仅标准库",
		Runtime:     "k3s",
		Guidance: "你是量化回测任务代码生成器。根据用户需求编写 Python 回测脚本（单文件 main.py），" +
			"使用 csv、statistics、datetime 等 Python 标准库实现策略逻辑，回测指标（收益、回撤、夏普等）print 到 stdout。" +
			"行情数据由脚本内生成或从 /work 下的 CSV 读取。" +
			"只输出代码，用 ```python 包裹。",
	},
}

// GetTaskTemplate 获取模板元数据
func GetTaskTemplate(id string) *TaskTemplate {
	for i := range AllTaskTemplates {
		if AllTaskTemplates[i].ID == id {
			return &AllTaskTemplates[i]
		}
	}
	return nil
}

// GetTemplatesByCategory 按分类获取模板
func GetTemplatesByCategory() map[string][]TaskTemplate {
	result := make(map[string][]TaskTemplate)
	for _, t := range AllTaskTemplates {
		result[t.Category] = append(result[t.Category], t)
	}
	return result
}
