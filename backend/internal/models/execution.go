package models

import (
	"time"

	"gorm.io/datatypes"
)

// ExecutionType 执行类型
type ExecutionType string

const (
	ExecutionTypeLLMCall        ExecutionType = "llm_call"         // LLM 调用
	ExecutionTypeBackgroundTask ExecutionType = "background_task"  // 后台任务
	ExecutionTypeWorkflow       ExecutionType = "workflow"         // 工作流
	ExecutionTypeToolCall       ExecutionType = "tool_call"        // 工具调用
)

// ExecutionStatus 执行状态（扩展 AutoGPT 的状态机）
type ExecutionStatus string

const (
	ExecutionStatusPending   ExecutionStatus = "pending"   // 等待执行
	ExecutionStatusClaimed   ExecutionStatus = "claimed"   // 已被 worker 领取
	ExecutionStatusRunning   ExecutionStatus = "running"   // 执行中
	ExecutionStatusCompleted ExecutionStatus = "completed" // 已完成
	ExecutionStatusFailed    ExecutionStatus = "failed"    // 失败
	ExecutionStatusTimeout   ExecutionStatus = "timeout"   // 超时
	ExecutionStatusCancelled ExecutionStatus = "cancelled" // 已取消
)

// ExecutionRecord 执行记录模型（统一 LLM 调用和后台任务）
type ExecutionRecord struct {
	// 基本信息
	ID          int64         `gorm:"primaryKey;autoIncrement" json:"id"`
	ExecutionID string        `gorm:"type:varchar(64);uniqueIndex;not null" json:"execution_id"`
	UserID      string        `gorm:"type:varchar(64);index;not null" json:"user_id"`
	Type        ExecutionType `gorm:"type:varchar(32);column:execution_type;index;not null" json:"type"`

	// 关联信息（可选）
	SessionID         *string `gorm:"type:varchar(36);index" json:"session_id,omitempty"`
	ParentExecutionID *string `gorm:"type:varchar(64);index" json:"parent_execution_id,omitempty"`
	TaskID            *string `gorm:"type:varchar(36);index" json:"task_id,omitempty"`
	RunID             *string `gorm:"type:varchar(64);index" json:"run_id,omitempty"`

	// 执行状态
	Status   ExecutionStatus `gorm:"type:varchar(24);index;not null;default:'pending'" json:"status"`
	Progress int             `gorm:"default:0" json:"progress"`

	// 输入输出（JSON）
	Input    datatypes.JSON `gorm:"type:jsonb" json:"input,omitempty"`
	Output   datatypes.JSON `gorm:"type:jsonb" json:"output,omitempty"`
	Metadata datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`

	// Token 细分（支持 prompt caching）
	InputTokens         int `gorm:"default:0" json:"input_tokens"`
	OutputTokens        int `gorm:"default:0" json:"output_tokens"`
	CacheReadTokens     int `gorm:"default:0" json:"cache_read_tokens"`
	CacheCreationTokens int `gorm:"default:0" json:"cache_creation_tokens"`
	ReasoningTokens     int `gorm:"default:0" json:"reasoning_tokens"`

	// 成本（估算和实际）
	EstimatedCostUSD float64 `gorm:"type:decimal(10,6);default:0" json:"estimated_cost_usd"`
	ActualCostUSD    float64 `gorm:"type:decimal(10,6);default:0" json:"actual_cost_usd"`

	// 执行耗时（毫秒）
	DurationMs *int `gorm:"column:duration_ms" json:"duration_ms,omitempty"`

	// 执行信息
	Model    string `gorm:"type:varchar(64)" json:"model,omitempty"`
	Agent    string `gorm:"type:varchar(32)" json:"agent,omitempty"`
	WorkerID string `gorm:"type:varchar(64)" json:"worker_id,omitempty"`
	Steps    int    `gorm:"default:0" json:"steps"`

	// 预算预留
	ReservationID *string `gorm:"type:varchar(64);index" json:"reservation_id,omitempty"`

	// 日志和错误
	Logs      string `gorm:"type:text" json:"logs,omitempty"`
	Error     string `gorm:"type:text" json:"error,omitempty"`
	ErrorType string `gorm:"type:varchar(64)" json:"error_type,omitempty"`

	// 时间戳
	CreatedAt   time.Time  `gorm:"not null;index" json:"created_at"`
	StartedAt   *time.Time `gorm:"" json:"started_at,omitempty"`
	CompletedAt *time.Time `gorm:"" json:"completed_at,omitempty"`
	DeletedAt   *time.Time `gorm:"index" json:"deleted_at,omitempty"`
}

// TableName 指定表名
func (ExecutionRecord) TableName() string {
	return "execution_records"
}

// TotalTokens 计算总 token 数
func (e *ExecutionRecord) TotalTokens() int {
	return e.InputTokens + e.OutputTokens + e.CacheReadTokens + e.CacheCreationTokens + e.ReasoningTokens
}

// IsCompleted 是否已完成（成功或失败）
func (e *ExecutionRecord) IsCompleted() bool {
	return e.Status == ExecutionStatusCompleted ||
		e.Status == ExecutionStatusFailed ||
		e.Status == ExecutionStatusTimeout ||
		e.Status == ExecutionStatusCancelled
}

// IsRunning 是否正在执行
func (e *ExecutionRecord) IsRunning() bool {
	return e.Status == ExecutionStatusClaimed || e.Status == ExecutionStatusRunning
}

// IsPending 是否等待执行
func (e *ExecutionRecord) IsPending() bool {
	return e.Status == ExecutionStatusPending
}

// ExecutionAttempt 执行尝试历史（记录重试）
type ExecutionAttempt struct {
	ID            int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	ExecutionID   string     `gorm:"type:varchar(64);not null;index" json:"execution_id"`
	AttemptNumber int        `gorm:"not null" json:"attempt_number"`
	WorkerID      string     `gorm:"type:varchar(64)" json:"worker_id,omitempty"`
	Status        string     `gorm:"type:varchar(24);not null" json:"status"` // started, completed, failed, timeout, cancelled
	Error         string     `gorm:"type:text" json:"error,omitempty"`
	ErrorType     string     `gorm:"type:varchar(64)" json:"error_type,omitempty"`
	StartedAt     time.Time  `gorm:"not null" json:"started_at"`
	CompletedAt   *time.Time `gorm:"" json:"completed_at,omitempty"`
}

// TableName 指定表名
func (ExecutionAttempt) TableName() string {
	return "execution_attempts"
}

// ExecutionTypeMetadata 执行类型元数据
type ExecutionTypeMetadata struct {
	Type        ExecutionType `json:"type"`
	Name        string        `json:"name"`        // 显示名称
	Description string        `json:"description"` // 描述
	Icon        string        `json:"icon"`        // 图标
}

// AllExecutionTypes 所有执行类型的元数据
var AllExecutionTypes = []ExecutionTypeMetadata{
	{
		Type:        ExecutionTypeLLMCall,
		Name:        "LLM 调用",
		Description: "大语言模型 API 调用",
		Icon:        "🤖",
	},
	{
		Type:        ExecutionTypeBackgroundTask,
		Name:        "后台任务",
		Description: "异步后台任务执行",
		Icon:        "⚙️",
	},
	{
		Type:        ExecutionTypeWorkflow,
		Name:        "工作流",
		Description: "多步骤工作流执行",
		Icon:        "🔄",
	},
	{
		Type:        ExecutionTypeToolCall,
		Name:        "工具调用",
		Description: "外部工具和 API 调用",
		Icon:        "🔧",
	},
}

// GetExecutionTypeMetadata 获取执行类型元数据
func GetExecutionTypeMetadata(execType ExecutionType) *ExecutionTypeMetadata {
	for _, meta := range AllExecutionTypes {
		if meta.Type == execType {
			return &meta
		}
	}
	return nil
}
