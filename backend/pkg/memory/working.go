// Package memory 提供对话记忆管理功能。
// 包含四种记忆类型：
//  1. 短期记忆（对话历史）：临时，会话结束清除
//  2. 长期记忆（持久化事实）：持久化，跨会话可用
//  3. 用户画像（用户信息）：持久化，每次加载
//  4. 工作记忆（任务状态）：临时，任务完成清除
//
// 工作记忆用于多步任务的中间状态管理，存储任务执行过程中的：
//   - 临时变量（键值对）
//   - 步骤历史（动作、输入、输出、状态）
//   - 任务元数据（ID、类型、时间）
//
// 不访问数据库，所有状态存储在内存中。
//
// 使用示例：
//
//	manager := NewManager(30 * time.Minute)
//	wm := manager.GetOrCreate("task-123", "tool_calling")
//	wm.Set("query", "今天天气")
//	stepID := wm.AddStep("call_api", params)
//	wm.UpdateStep(stepID, result, StepSuccess, nil)
//	manager.Delete("task-123") // 任务完成后清理
package memory

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"time"
)

// ---------- 步骤状态定义 ----------

// StepStatus 步骤执行状态
type StepStatus string

const (
	StepPending StepStatus = "pending" // 待执行
	StepRunning StepStatus = "running" // 执行中
	StepSuccess StepStatus = "success" // 成功
	StepFailed  StepStatus = "failed"  // 失败
)

// ---------- 任务步骤定义 ----------

// TaskStep 任务执行步骤，记录单个动作的输入输出和状态
type TaskStep struct {
	StepID     int         `json:"step_id"`     // 步骤序号（从 1 开始）
	Action     string      `json:"action"`      // 动作描述（如：call_weather_api, vector_search）
	Input      interface{} `json:"input"`       // 输入参数（结构化数据）
	Output     interface{} `json:"output"`      // 输出结果
	Status     StepStatus  `json:"status"`      // 执行状态
	Error      string      `json:"error"`       // 错误信息（失败时）
	ExecutedAt time.Time   `json:"executed_at"` // 执行时间戳
}

// ---------- 工作记忆定义 ----------

// WorkingMemory 工作记忆，管理单个任务执行过程中的临时状态和中间结果
type WorkingMemory struct {
	mu        sync.RWMutex           // 并发保护（读写锁）
	taskID    string                 // 任务唯一标识
	taskType  string                 // 任务类型（tool_calling, planning, retrieval 等）
	variables map[string]interface{} // 变量存储（键值对）
	steps     []TaskStep             // 步骤执行历史
	createdAt time.Time              // 创建时间
	updatedAt time.Time              // 最后更新时间
}

// NewWorkingMemory 创建新的工作记忆实例
func NewWorkingMemory(taskID, taskType string) *WorkingMemory {
	now := time.Now()
	return &WorkingMemory{
		taskID:    taskID,
		taskType:  taskType,
		variables: make(map[string]interface{}),
		steps:     make([]TaskStep, 0),
		createdAt: now,
		updatedAt: now,
	}
}

// ---------- 变量操作方法 ----------

// Get 读取变量值，返回值和是否存在的标志
func (wm *WorkingMemory) Get(key string) (interface{}, bool) {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	val, ok := wm.variables[key]
	return val, ok
}

// Set 设置变量值，自动更新 updatedAt
func (wm *WorkingMemory) Set(key string, value interface{}) {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	wm.variables[key] = value
	wm.updatedAt = time.Now()
}

// Delete 删除指定变量
func (wm *WorkingMemory) Delete(key string) {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	delete(wm.variables, key)
	wm.updatedAt = time.Now()
}

// GetAll 获取所有变量的副本，防止外部修改内部状态
func (wm *WorkingMemory) GetAll() map[string]interface{} {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	// 创建副本
	result := make(map[string]interface{}, len(wm.variables))
	for k, v := range wm.variables {
		result[k] = v
	}
	return result
}

// Clear 清空所有变量
func (wm *WorkingMemory) Clear() {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	wm.variables = make(map[string]interface{})
	wm.updatedAt = time.Now()
}

// ---------- 步骤管理方法 ----------

// AddStep 添加新的执行步骤，返回步骤 ID（从 1 开始）
func (wm *WorkingMemory) AddStep(action string, input interface{}) int {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	stepID := len(wm.steps) + 1
	step := TaskStep{
		StepID:     stepID,
		Action:     action,
		Input:      input,
		Status:     StepPending,
		ExecutedAt: time.Now(),
	}

	wm.steps = append(wm.steps, step)
	wm.updatedAt = time.Now()

	return stepID
}

// UpdateStep 更新指定步骤的状态和输出，err 为 nil 时 Error 字段为空
func (wm *WorkingMemory) UpdateStep(stepID int, output interface{}, status StepStatus, err error) error {
	wm.mu.Lock()
	defer wm.mu.Unlock()

	// 验证 stepID 有效性（从 1 开始）
	if stepID < 1 || stepID > len(wm.steps) {
		return fmt.Errorf("无效的步骤 ID: %d", stepID)
	}

	// 更新步骤（stepID 从 1 开始，数组索引从 0 开始）
	step := &wm.steps[stepID-1]
	step.Output = output
	step.Status = status
	step.ExecutedAt = time.Now()

	if err != nil {
		step.Error = err.Error()
	} else {
		step.Error = ""
	}

	wm.updatedAt = time.Now()
	return nil
}

// GetSteps 获取所有步骤的副本
func (wm *WorkingMemory) GetSteps() []TaskStep {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	// 创建副本
	result := make([]TaskStep, len(wm.steps))
	copy(result, wm.steps)
	return result
}

// GetStep 获取指定步骤，返回步骤副本和是否存在的标志
func (wm *WorkingMemory) GetStep(stepID int) (*TaskStep, bool) {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	// 验证 stepID 有效性
	if stepID < 1 || stepID > len(wm.steps) {
		return nil, false
	}

	// 返回副本
	step := wm.steps[stepID-1]
	return &step, true
}

// GetLastStep 获取最后一个步骤，无步骤时返回 nil 和 false
func (wm *WorkingMemory) GetLastStep() (*TaskStep, bool) {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	if len(wm.steps) == 0 {
		return nil, false
	}

	// 返回副本
	step := wm.steps[len(wm.steps)-1]
	return &step, true
}

// ---------- 序列化方法 ----------

// WorkingMemorySnapshot 工作记忆快照，用于序列化
type WorkingMemorySnapshot struct {
	TaskID    string                 `json:"task_id"`
	TaskType  string                 `json:"task_type"`
	Variables map[string]interface{} `json:"variables"`
	Steps     []TaskStep             `json:"steps"`
	CreatedAt time.Time              `json:"created_at"`
	UpdatedAt time.Time              `json:"updated_at"`
}

// Snapshot 创建工作记忆的快照
func (wm *WorkingMemory) Snapshot() *WorkingMemorySnapshot {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	// 复制变量
	variables := make(map[string]interface{}, len(wm.variables))
	for k, v := range wm.variables {
		variables[k] = v
	}

	// 复制步骤
	steps := make([]TaskStep, len(wm.steps))
	copy(steps, wm.steps)

	return &WorkingMemorySnapshot{
		TaskID:    wm.taskID,
		TaskType:  wm.taskType,
		Variables: variables,
		Steps:     steps,
		CreatedAt: wm.createdAt,
		UpdatedAt: wm.updatedAt,
	}
}

// String 格式化输出工作记忆摘要信息，用于日志
func (wm *WorkingMemory) String() string {
	wm.mu.RLock()
	defer wm.mu.RUnlock()

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("WorkingMemory[%s/%s]", wm.taskType, wm.taskID))
	sb.WriteString(fmt.Sprintf(" vars=%d", len(wm.variables)))
	sb.WriteString(fmt.Sprintf(" steps=%d", len(wm.steps)))

	// 统计步骤状态
	statusCounts := make(map[StepStatus]int)
	for _, step := range wm.steps {
		statusCounts[step.Status]++
	}

	if len(statusCounts) > 0 {
		sb.WriteString(" (")
		first := true
		for status, count := range statusCounts {
			if !first {
				sb.WriteString(", ")
			}
			sb.WriteString(fmt.Sprintf("%s=%d", status, count))
			first = false
		}
		sb.WriteString(")")
	}

	return sb.String()
}

// ToJSON 将工作记忆序列化为 JSON
func (wm *WorkingMemory) ToJSON() ([]byte, error) {
	snapshot := wm.Snapshot()
	return json.Marshal(snapshot)
}

// FromJSON 从 JSON 反序列化工作记忆
func FromJSON(data []byte) (*WorkingMemory, error) {
	var snapshot WorkingMemorySnapshot
	if err := json.Unmarshal(data, &snapshot); err != nil {
		return nil, fmt.Errorf("解析 JSON 失败: %w", err)
	}

	// 重建 WorkingMemory
	wm := &WorkingMemory{
		taskID:    snapshot.TaskID,
		taskType:  snapshot.TaskType,
		variables: snapshot.Variables,
		steps:     snapshot.Steps,
		createdAt: snapshot.CreatedAt,
		updatedAt: snapshot.UpdatedAt,
	}

	return wm, nil
}

// ---------- 管理器定义 ----------

// Manager 工作记忆管理器，负责多个工作记忆的生命周期管理
type Manager struct {
	mu       sync.RWMutex
	memories map[string]*WorkingMemory // taskID -> WorkingMemory 映射
	maxAge   time.Duration             // 最大存活时间（过期自动清理）
}

// NewManager 创建工作记忆管理器，maxAge 为工作记忆的最大存活时间
func NewManager(maxAge time.Duration) *Manager {
	return &Manager{
		memories: make(map[string]*WorkingMemory),
		maxAge:   maxAge,
	}
}

// GetOrCreate 获取或创建工作记忆，不存在时自动创建
func (m *Manager) GetOrCreate(taskID, taskType string) *WorkingMemory {
	m.mu.Lock()
	defer m.mu.Unlock()

	// 已存在则直接返回
	if wm, ok := m.memories[taskID]; ok {
		return wm
	}

	// 创建新的工作记忆
	wm := NewWorkingMemory(taskID, taskType)
	m.memories[taskID] = wm
	return wm
}

// Get 获取工作记忆，不存在时返回 nil 和 false
func (m *Manager) Get(taskID string) (*WorkingMemory, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	wm, ok := m.memories[taskID]
	return wm, ok
}

// Delete 删除指定的工作记忆
func (m *Manager) Delete(taskID string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	delete(m.memories, taskID)
}

// CleanExpired 清理过期的工作记忆，建议在后台 goroutine 定期调用
func (m *Manager) CleanExpired() {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for taskID, wm := range m.memories {
		// 检查是否过期（基于最后更新时间）
		wm.mu.RLock()
		age := now.Sub(wm.updatedAt)
		wm.mu.RUnlock()

		if age > m.maxAge {
			delete(m.memories, taskID)
		}
	}
}

// Count 返回当前管理的工作记忆数量
func (m *Manager) Count() int {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return len(m.memories)
}
