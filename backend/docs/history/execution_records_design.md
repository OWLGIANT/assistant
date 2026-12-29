# 用量与调度记录模块重构设计

## 1. 现状分析

### 1.1 现有系统

**后端模型：**
- `UsageRow` (assistant_usage 表)：记录 LLM token 用量
  - 字段：run_id, user_id, question, model, tokens_in/out, cost_usd, steps, agent, created_at
  - 用途：统计 token 使用和成本
  
- `BackgroundTask` (background_tasks 表)：后台任务管理
  - 字段：id, user_id, type, status, input/output, worker_id, duration_ms, progress, logs, error, retry_count, priority, schedule, timestamps
  - 用途：异步任务执行和生命周期管理

**前端页面：**
- UsagePage：只显示 token 用量统计
  - 今日用量和配额
  - 近 N 天用量趋势图
  - 调用记录列表（简单）

### 1.2 核心问题

1. **概念混乱**：
   - "用量"（Usage）只关注 token 消耗
   - "任务"（Task）关注执行状态和进度
   - 缺少统一的"执行记录"（Execution）概念

2. **信息孤岛**：
   - 用量记录和任务记录是两个独立系统
   - 无法关联一次 LLM 调用和它触发的后台任务
   - 用户无法看到完整的"调度历史"

3. **视角单一**：
   - 用量页面只显示 token，不显示任务执行
   - 没有任务管理页面
   - 缺少统一的时间线视图

4. **功能缺失**：
   - 没有预算控制和准入机制
   - 没有成本归因和预估
   - 没有实时进度跟踪
   - 没有详细的执行日志

## 2. 设计目标

### 2.1 核心理念

**统一执行记录（Unified Execution Records）**：
- 无论是 LLM 调用还是后台任务，都是一次"执行"（Execution）
- 每次执行都有：类型、状态、输入输出、资源消耗、成本、时间

**多维度视角（Multi-Dimensional Views）**：
- **用量视角**：关注资源消耗（token、CPU、内存、成本）
- **任务视角**：关注执行状态（pending、running、completed、failed）
- **调度视角**：关注时间线、依赖关系、执行历史

### 2.2 功能需求

**必需功能：**
1. 统一的执行记录查询（列表、详情、筛选、搜索）
2. 资源用量统计（token、成本、时间）
3. 任务状态追踪（进度、日志、错误）
4. 时间线视图（按时间顺序展示所有执行）

**可选功能：**
1. 预算控制和准入机制
2. 成本预估和归因
3. 实时进度推送
4. 执行依赖关系图

## 3. 架构设计

### 3.1 数据模型

#### 方案 A：创建新的统一表（推荐）

```sql
-- 执行记录表（execution_records）
CREATE TABLE execution_records (
    -- 基本信息
    id BIGSERIAL PRIMARY KEY,
    execution_id VARCHAR(64) UNIQUE NOT NULL,  -- 全局唯一执行 ID
    user_id VARCHAR(64) NOT NULL,
    execution_type VARCHAR(32) NOT NULL,  -- 'llm_call', 'background_task', 'workflow'
    
    -- 关联信息
    session_id VARCHAR(36),  -- 关联会话
    parent_execution_id VARCHAR(64),  -- 父执行（嵌套场景）
    task_id VARCHAR(36),  -- 关联后台任务（如果是任务）
    run_id VARCHAR(64),  -- 关联 runner（如果是 LLM 调用）
    
    -- 执行状态
    status VARCHAR(24) NOT NULL,  -- 'pending', 'running', 'completed', 'failed', 'cancelled', 'timeout'
    progress INTEGER DEFAULT 0,  -- 进度 0-100
    
    -- 输入输出
    input JSONB,  -- 输入参数
    output JSONB,  -- 输出结果
    metadata JSONB,  -- 其他元数据
    
    -- 资源消耗
    tokens_in INTEGER DEFAULT 0,
    tokens_out INTEGER DEFAULT 0,
    cost_usd DECIMAL(10, 6) DEFAULT 0,
    duration_ms INTEGER,  -- 执行耗时（毫秒）
    
    -- 执行信息
    model VARCHAR(64),  -- LLM 模型
    agent VARCHAR(32),  -- 代理类型
    worker_id VARCHAR(64),  -- 执行 worker
    steps INTEGER DEFAULT 0,  -- 执行步骤数
    
    -- 日志和错误
    logs TEXT,
    error TEXT,
    error_type VARCHAR(64),
    
    -- 时间戳
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    deleted_at TIMESTAMP,
    
    -- 索引
    INDEX idx_execution_records_user_id (user_id),
    INDEX idx_execution_records_execution_id (execution_id),
    INDEX idx_execution_records_session_id (session_id),
    INDEX idx_execution_records_type (execution_type),
    INDEX idx_execution_records_status (status),
    INDEX idx_execution_records_created_at (created_at),
    INDEX idx_execution_records_deleted_at (deleted_at)
);
```

**优点：**
- 统一的数据模型，易于查询和统计
- 支持多种执行类型（LLM、任务、工作流）
- 支持嵌套执行（parent_execution_id）
- 完整的生命周期跟踪

**缺点：**
- 需要迁移现有数据
- 表结构较大，需要优化查询性能

#### 方案 B：保留现有表，添加关联（向后兼容）

保留 `assistant_usage` 和 `background_tasks` 表，添加：
1. `assistant_usage.task_id` 字段，关联到 `background_tasks.id`
2. `background_tasks.usage_id` 字段，关联到 `assistant_usage.id`
3. 创建视图 `v_execution_records` 聚合两表数据

**优点：**
- 向后兼容，不破坏现有系统
- 迁移成本低

**缺点：**
- 数据模型仍然分散
- 查询复杂，需要 JOIN
- 难以扩展新的执行类型

### 3.2 Go 模型定义

```go
// ExecutionType 执行类型
type ExecutionType string

const (
    ExecutionTypeLLMCall        ExecutionType = "llm_call"         // LLM 调用
    ExecutionTypeBackgroundTask ExecutionType = "background_task"  // 后台任务
    ExecutionTypeWorkflow       ExecutionType = "workflow"         // 工作流
)

// ExecutionStatus 执行状态
type ExecutionStatus string

const (
    ExecutionStatusPending   ExecutionStatus = "pending"   // 等待执行
    ExecutionStatusRunning   ExecutionStatus = "running"   // 执行中
    ExecutionStatusCompleted ExecutionStatus = "completed" // 已完成
    ExecutionStatusFailed    ExecutionStatus = "failed"    // 失败
    ExecutionStatusTimeout   ExecutionStatus = "timeout"   // 超时
    ExecutionStatusCancelled ExecutionStatus = "cancelled" // 已取消
)

// ExecutionRecord 执行记录模型
type ExecutionRecord struct {
    // 基本信息
    ID            int64         `gorm:"primaryKey;autoIncrement" json:"id"`
    ExecutionID   string        `gorm:"type:varchar(64);uniqueIndex;not null" json:"execution_id"`
    UserID        string        `gorm:"type:varchar(64);index;not null" json:"user_id"`
    ExecutionType ExecutionType `gorm:"type:varchar(32);index;not null" json:"execution_type"`
    
    // 关联信息
    SessionID         *string `gorm:"type:varchar(36);index" json:"session_id,omitempty"`
    ParentExecutionID *string `gorm:"type:varchar(64);index" json:"parent_execution_id,omitempty"`
    TaskID            *string `gorm:"type:varchar(36);index" json:"task_id,omitempty"`
    RunID             *string `gorm:"type:varchar(64);index" json:"run_id,omitempty"`
    
    // 执行状态
    Status   ExecutionStatus `gorm:"type:varchar(24);index;not null" json:"status"`
    Progress int             `gorm:"default:0" json:"progress"`
    
    // 输入输出
    Input    datatypes.JSON `gorm:"type:jsonb" json:"input,omitempty"`
    Output   datatypes.JSON `gorm:"type:jsonb" json:"output,omitempty"`
    Metadata datatypes.JSON `gorm:"type:jsonb" json:"metadata,omitempty"`
    
    // 资源消耗
    TokensIn   int     `gorm:"default:0" json:"tokens_in"`
    TokensOut  int     `gorm:"default:0" json:"tokens_out"`
    CostUSD    float64 `gorm:"type:decimal(10,6);default:0" json:"cost_usd"`
    DurationMs *int    `gorm:"" json:"duration_ms,omitempty"`
    
    // 执行信息
    Model    string `gorm:"type:varchar(64)" json:"model,omitempty"`
    Agent    string `gorm:"type:varchar(32)" json:"agent,omitempty"`
    WorkerID string `gorm:"type:varchar(64)" json:"worker_id,omitempty"`
    Steps    int    `gorm:"default:0" json:"steps"`
    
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

func (ExecutionRecord) TableName() string {
    return "execution_records"
}
```

### 3.3 API 设计

#### 3.3.1 查询接口

```
GET /api/v1/executions?page=1&limit=20&type=llm_call&status=completed&from=2024-01-01&to=2024-01-31
```

**查询参数：**
- `page`, `limit`: 分页
- `type`: 执行类型筛选（llm_call, background_task, workflow）
- `status`: 状态筛选（pending, running, completed, failed）
- `from`, `to`: 时间范围
- `session_id`: 按会话筛选
- `search`: 搜索关键词

**响应：**
```json
{
  "items": [
    {
      "id": 123,
      "execution_id": "exec_abc123",
      "user_id": "user_xyz",
      "execution_type": "llm_call",
      "status": "completed",
      "progress": 100,
      "tokens_in": 1000,
      "tokens_out": 500,
      "cost_usd": 0.0025,
      "duration_ms": 1500,
      "model": "claude-3-5-sonnet-20241022",
      "agent": "assistant",
      "steps": 3,
      "created_at": "2024-01-15T10:30:00Z",
      "started_at": "2024-01-15T10:30:01Z",
      "completed_at": "2024-01-15T10:30:02Z"
    }
  ],
  "total": 150,
  "page": 1,
  "limit": 20
}
```

#### 3.3.2 详情接口

```
GET /api/v1/executions/{execution_id}
```

**响应：**
```json
{
  "id": 123,
  "execution_id": "exec_abc123",
  "execution_type": "llm_call",
  "status": "completed",
  "progress": 100,
  "input": {
    "question": "What is the weather today?"
  },
  "output": {
    "answer": "The weather is sunny with a high of 25°C."
  },
  "metadata": {
    "knowledge_bases": ["kb_1", "kb_2"]
  },
  "tokens_in": 1000,
  "tokens_out": 500,
  "cost_usd": 0.0025,
  "duration_ms": 1500,
  "model": "claude-3-5-sonnet-20241022",
  "steps": 3,
  "logs": "Step 1: Search knowledge base...\nStep 2: Generate response...\n",
  "created_at": "2024-01-15T10:30:00Z",
  "completed_at": "2024-01-15T10:30:02Z"
}
```

#### 3.3.3 统计接口

```
GET /api/v1/executions/stats?from=2024-01-01&to=2024-01-31&group_by=day
```

**响应：**
```json
{
  "summary": {
    "total_executions": 1500,
    "total_tokens": 2500000,
    "total_cost_usd": 12.50,
    "avg_duration_ms": 1200
  },
  "by_type": {
    "llm_call": {
      "count": 1200,
      "tokens": 2000000,
      "cost_usd": 10.00
    },
    "background_task": {
      "count": 300,
      "tokens": 500000,
      "cost_usd": 2.50
    }
  },
  "time_series": [
    {
      "date": "2024-01-01",
      "executions": 50,
      "tokens": 85000,
      "cost_usd": 0.42
    }
  ]
}
```

### 3.4 前端设计

#### 3.4.1 页面结构

```
ExecutionPage
├── Header (标题、刷新、导出)
├── Filters (类型、状态、时间范围、搜索)
├── Stats (统计卡片：总执行次数、总用量、总成本、平均耗时)
├── Chart (趋势图：按天/周/月)
└── ExecutionList (执行记录列表)
    └── ExecutionItem (单条记录)
        ├── 类型图标 + 状态标签
        ├── 时间 + 耗时
        ├── 资源消耗（token、成本）
        ├── 进度条（如果进行中）
        └── 操作（查看详情、取消、重试）
```

#### 3.4.2 执行详情 Modal

```
ExecutionDetailModal
├── 基本信息（类型、状态、时间）
├── 输入输出
├── 资源消耗（token、成本、耗时）
├── 执行步骤（如果有）
├── 日志（实时滚动）
├── 错误信息（如果失败）
└── 操作（重试、取消、删除）
```

## 4. 实施计划

### Phase 1: 数据模型和迁移（1-2 天）
1. 创建 `execution_records` 表
2. 编写数据迁移脚本（从 `assistant_usage` 迁移）
3. 更新 Go 模型定义
4. 实现 Store 层方法

### Phase 2: 后端 API（1-2 天）
1. 实现 ExecutionHandler
2. 实现查询、详情、统计接口
3. 添加 Swagger 文档
4. 编写单元测试

### Phase 3: 前端页面（2-3 天）
1. 创建 ExecutionPage 组件
2. 实现筛选、搜索、分页
3. 实现统计卡片和趋势图
4. 实现执行列表和详情 Modal
5. 样式优化

### Phase 4: 测试和验收（1 天）
1. 功能测试
2. 性能测试
3. 数据一致性验证
4. 编写测试报告

## 5. 技术细节

### 5.1 数据迁移策略

```go
// 从 assistant_usage 迁移到 execution_records
func MigrateUsageToExecutions(db *gorm.DB) error {
    var usageRows []UsageRow
    if err := db.Find(&usageRows).Error; err != nil {
        return err
    }
    
    for _, usage := range usageRows {
        exec := ExecutionRecord{
            ExecutionID:   usage.RunID,
            UserID:        usage.UserID,
            ExecutionType: ExecutionTypeLLMCall,
            Status:        ExecutionStatusCompleted,
            Progress:      100,
            RunID:         &usage.RunID,
            TokensIn:      usage.TokensIn,
            TokensOut:     usage.TokensOut,
            CostUSD:       usage.CostUSD,
            Model:         usage.Model,
            Agent:         usage.Agent,
            Steps:         usage.Steps,
            CreatedAt:     usage.CreatedAt,
            CompletedAt:   &usage.CreatedAt,
        }
        
        if err := db.Create(&exec).Error; err != nil {
            return err
        }
    }
    
    return nil
}
```

### 5.2 查询优化

1. **索引策略**：
   - `user_id`, `execution_id`, `session_id`: 单列索引
   - `(execution_type, status)`: 复合索引
   - `created_at`: 时间范围查询索引

2. **分页优化**：
   - 使用游标分页（cursor-based）代替 offset
   - 缓存总数（避免 COUNT(*) 查询）

3. **统计优化**：
   - 使用 Redis 缓存统计数据
   - 异步更新统计（后台任务）

### 5.3 实时更新

**WebSocket 推送**：
```go
// 执行状态变更时推送
func (h *ExecutionHandler) UpdateStatus(executionID string, status ExecutionStatus) {
    // 更新数据库
    // ...
    
    // 推送 WebSocket 消息
    h.ws.Publish("execution.status", map[string]interface{}{
        "execution_id": executionID,
        "status": status,
        "progress": progress,
    })
}
```

## 6. 调研发现和最佳实践

### 6.1 LLMKit 的预留-结算模式（Reservation Pattern）

**核心思想：**
> "If the enforcement isn't atomic, it's a suggestion."

传统的 "check-then-act" 模式在并发场景下有竞态条件：
```
❌ 传统做法（有漏洞）：
1. 检查用户余额是否足够
2. 执行 LLM 调用
3. 扣除余额

问题：步骤 1 和 3 之间有间隙，多个请求同时到达会超支
```

**正确做法：预留-结算模式**
```
✅ 原子预留：
1. 原子操作：预留估算成本（成功继续，失败拒绝）
2. 执行 LLM 调用
3. 原子操作：结算实际成本，退还差额
4. 失败处理：自动退还预留金额
```

**实现方式：Redis Lua 脚本**
```lua
-- 预留预算（原子操作）
local user_id = KEYS[1]
local estimated_cost = tonumber(ARGV[1])
local daily_limit = tonumber(ARGV[2])

local today = os.date("%Y-%m-%d")
local key = "budget:" .. user_id .. ":" .. today
local used = tonumber(redis.call("GET", key) or 0)

if used + estimated_cost > daily_limit then
    return 0  -- 拒绝
end

redis.call("INCRBY", key, estimated_cost)
redis.call("EXPIRE", key, 86400)
return 1  -- 成功
```

**数据模型：**
```sql
CREATE TABLE budget_reservations (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id VARCHAR(64) NOT NULL,
    execution_id VARCHAR(64) NOT NULL,
    estimated_cost DECIMAL(10,6) NOT NULL,
    actual_cost DECIMAL(10,6),
    refunded_cost DECIMAL(10,6),
    status VARCHAR(20) NOT NULL,  -- 'reserved', 'settled', 'refunded'
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    settled_at TIMESTAMP,
    INDEX idx_budget_reservations_user (user_id, created_at),
    INDEX idx_budget_reservations_execution (execution_id)
);
```

**关键收益：**
- ✅ 原子性保证，无并发漏洞
- ✅ 失败自动退款
- ✅ 支持成本预估
- ✅ 易于审计

### 6.2 AutoGPT 的任务状态机

**核心设计：原子任务领取**

使用 PostgreSQL 的 `SELECT FOR UPDATE SKIP LOCKED` 实现无锁争抢：

```sql
-- 原子领取任务
SELECT * FROM tasks 
WHERE status = 'pending' 
  AND (assigned_to IS NULL OR assigned_to = ?)
ORDER BY priority DESC, created_at ASC
LIMIT 1
FOR UPDATE SKIP LOCKED;

-- 更新为已领取
UPDATE tasks 
SET status = 'claimed', 
    assigned_to = ?,
    claimed_at = NOW()
WHERE id = ?;
```

**状态转换：**
```
TODO → CLAIMED → IN_PROGRESS → COMPLETED
                              → FAILED
                              → TIMEOUT
                              → CANCELLED
```

**执行历史记录：**
```sql
CREATE TABLE task_attempts (
    id BIGSERIAL PRIMARY KEY,
    task_id UUID NOT NULL,
    worker_id VARCHAR(64) NOT NULL,
    attempt_number INTEGER NOT NULL,
    status VARCHAR(20) NOT NULL,
    error TEXT,
    started_at TIMESTAMP NOT NULL,
    completed_at TIMESTAMP,
    INDEX idx_task_attempts_task (task_id, attempt_number)
);
```

**关键收益：**
- ✅ 多 worker 并发安全
- ✅ 避免锁等待（SKIP LOCKED）
- ✅ 完整的执行历史
- ✅ 支持重试机制

### 6.3 calc-session-tokens 的层级聚合

**核心设计：细粒度 Token 追踪**

```sql
-- 细分 Token 类型
CREATE TABLE llm_requests (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id UUID NOT NULL,
    parent_session_id UUID,  -- 支持子代理
    model VARCHAR(100) NOT NULL,
    
    -- Token 细分（支持 prompt caching）
    input_tokens BIGINT DEFAULT 0,
    output_tokens BIGINT DEFAULT 0,
    cache_read_tokens BIGINT DEFAULT 0,       -- 从缓存读取
    cache_creation_tokens BIGINT DEFAULT 0,   -- 写入缓存
    reasoning_tokens BIGINT DEFAULT 0,        -- 思维链
    
    -- 成本计算（不同类型价格不同）
    estimated_cost DECIMAL(10,6),
    actual_cost DECIMAL(10,6),
    
    created_at TIMESTAMP DEFAULT NOW(),
    INDEX idx_llm_requests_session (session_id, created_at)
);
```

**递归聚合查询：**
```sql
-- 计算会话及其所有子会话的总用量
WITH RECURSIVE session_tree AS (
    SELECT id, parent_session_id, 
           input_tokens, output_tokens, cache_read_tokens
    FROM llm_requests
    WHERE session_id = ?
    
    UNION ALL
    
    SELECT r.id, r.parent_session_id,
           r.input_tokens, r.output_tokens, r.cache_read_tokens
    FROM llm_requests r
    INNER JOIN session_tree st ON r.parent_session_id = st.id
)
SELECT 
    SUM(input_tokens) as total_input,
    SUM(output_tokens) as total_output,
    SUM(cache_read_tokens) as total_cache_read
FROM session_tree;
```

**关键收益：**
- ✅ 精确的成本计算（区分缓存/非缓存）
- ✅ 支持子代理追踪
- ✅ 易于成本归因

### 6.4 整合到我们的设计

基于调研结果，我们的数据模型需要以下改进：

#### 改进 1：添加预算预留表

```sql
CREATE TABLE budget_reservations (
    id BIGSERIAL PRIMARY KEY,
    reservation_id VARCHAR(64) UNIQUE NOT NULL,
    user_id VARCHAR(64) NOT NULL,
    execution_id VARCHAR(64) NOT NULL,
    estimated_tokens INTEGER NOT NULL,
    estimated_cost DECIMAL(10,6) NOT NULL,
    actual_tokens INTEGER,
    actual_cost DECIMAL(10,6),
    refunded_cost DECIMAL(10,6),
    status VARCHAR(20) NOT NULL,  -- 'reserved', 'settled', 'refunded', 'expired'
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    settled_at TIMESTAMP,
    expired_at TIMESTAMP,
    INDEX idx_budget_reservations_user (user_id, created_at),
    INDEX idx_budget_reservations_execution (execution_id),
    INDEX idx_budget_reservations_status (status, created_at)
);
```

#### 改进 2：细化 ExecutionRecord 的 Token 字段

```go
type ExecutionRecord struct {
    // ... 其他字段 ...
    
    // Token 细分（支持 prompt caching）
    InputTokens          int `gorm:"default:0" json:"input_tokens"`
    OutputTokens         int `gorm:"default:0" json:"output_tokens"`
    CacheReadTokens      int `gorm:"default:0" json:"cache_read_tokens"`
    CacheCreationTokens  int `gorm:"default:0" json:"cache_creation_tokens"`
    ReasoningTokens      int `gorm:"default:0" json:"reasoning_tokens"`
    
    // 成本（估算和实际）
    EstimatedCostUSD float64 `gorm:"type:decimal(10,6);default:0" json:"estimated_cost_usd"`
    ActualCostUSD    float64 `gorm:"type:decimal(10,6);default:0" json:"actual_cost_usd"`
    
    // 预算预留
    ReservationID *string `gorm:"type:varchar(64);index" json:"reservation_id,omitempty"`
    
    // ... 其他字段 ...
}
```

#### 改进 3：改进任务状态机

```go
// ExecutionStatus 执行状态（参考 AutoGPT）
type ExecutionStatus string

const (
    ExecutionStatusPending   ExecutionStatus = "pending"   // 等待执行
    ExecutionStatusClaimed   ExecutionStatus = "claimed"   // 已被 worker 领取（新增）
    ExecutionStatusRunning   ExecutionStatus = "running"   // 执行中
    ExecutionStatusCompleted ExecutionStatus = "completed" // 已完成
    ExecutionStatusFailed    ExecutionStatus = "failed"    // 失败
    ExecutionStatusTimeout   ExecutionStatus = "timeout"   // 超时
    ExecutionStatusCancelled ExecutionStatus = "cancelled" // 已取消
)
```

#### 改进 4：支持层级执行（子代理）

```sql
-- 在 execution_records 表中
ALTER TABLE execution_records 
ADD COLUMN parent_execution_id VARCHAR(64);

CREATE INDEX idx_execution_records_parent 
ON execution_records(parent_execution_id, created_at);
```

## 7. 实施计划（更新）

### Phase 1: 核心数据模型（2-3 天）

1. **创建数据表**：
   - `execution_records` - 统一执行记录
   - `budget_reservations` - 预算预留
   - `execution_attempts` - 执行尝试历史（可选）

2. **数据迁移**：
   - 从 `assistant_usage` 迁移历史数据
   - 保留 `background_tasks` 表（向后兼容）

3. **Store 层实现**：
   - ExecutionStore - CRUD 和查询
   - BudgetStore - 预留和结算
   - 使用事务保证一致性

### Phase 2: 预算控制服务（1-2 天）

1. **Redis 预留服务**：
   - Lua 脚本实现原子预留
   - 预留、结算、退款接口
   - 过期清理机制

2. **成本估算器**：
   - 基于历史数据估算
   - 支持不同模型的价格
   - 区分缓存/非缓存 token

### Phase 3: 任务执行服务（1-2 天）

1. **原子任务领取**：
   - `SELECT FOR UPDATE SKIP LOCKED`
   - Worker 心跳机制
   - 超时自动释放

2. **执行记录跟踪**：
   - 状态变更
   - 进度更新
   - 日志收集

### Phase 4: API 接口（1-2 天）

1. **执行记录接口**：
   - 列表查询（筛选、分页、搜索）
   - 详情查询
   - 统计汇总

2. **预算接口**：
   - 查询预算状态
   - 预留历史
   - 成本报告

### Phase 5: 前端页面（2-3 天）

1. **ExecutionPage 组件**：
   - 筛选器（类型、状态、时间）
   - 统计卡片（用量、成本、次数）
   - 趋势图（按天/周/月）
   - 执行列表

2. **ExecutionDetailModal**：
   - 基本信息
   - Token 细分
   - 执行日志
   - 重试操作

### Phase 6: 测试和验收（1 天）

1. **单元测试**：
   - Store 层测试
   - Service 层测试
   - 并发安全测试

2. **集成测试**：
   - API 接口测试
   - 预算控制测试
   - 数据一致性验证

## 8. 关键实现代码

### 8.1 预算预留服务（BudgetService）

```go
package services

import (
    "context"
    "fmt"
    "time"

    "github.com/go-redis/redis/v8"
    "gorm.io/gorm"
)

// BudgetService 预算控制服务
type BudgetService struct {
    db    *gorm.DB
    redis *redis.Client
}

// ReserveBudget 原子预留预算（使用 Redis Lua 脚本）
func (s *BudgetService) ReserveBudget(ctx context.Context, userID string, estimatedCost float64) (string, error) {
    // 生成预留 ID
    reservationID := generateReservationID()
    
    // Redis Lua 脚本：原子预留
    script := `
        local user_id = KEYS[1]
        local estimated_cost = tonumber(ARGV[1])
        local daily_limit = tonumber(ARGV[2])
        local reservation_id = ARGV[3]
        
        local today = os.date("%Y-%m-%d")
        local used_key = "budget:used:" .. user_id .. ":" .. today
        local reserved_key = "budget:reserved:" .. user_id .. ":" .. today
        
        local used = tonumber(redis.call("GET", used_key) or 0)
        local reserved = tonumber(redis.call("GET", reserved_key) or 0)
        
        if used + reserved + estimated_cost > daily_limit then
            return 0  -- 预算不足，拒绝
        end
        
        -- 预留成功
        redis.call("INCRBY", reserved_key, estimated_cost)
        redis.call("EXPIRE", reserved_key, 86400)
        redis.call("SETEX", "budget:reservation:" .. reservation_id, 3600, estimated_cost)
        
        return 1
    `
    
    dailyLimit := 1000.0 // 从配置读取
    result, err := s.redis.Eval(ctx, script, []string{userID}, estimatedCost, dailyLimit, reservationID).Result()
    if err != nil {
        return "", fmt.Errorf("预留预算失败: %w", err)
    }
    
    if result.(int64) == 0 {
        return "", fmt.Errorf("预算不足")
    }
    
    // 记录预留到数据库（异步）
    go s.recordReservation(userID, reservationID, estimatedCost)
    
    return reservationID, nil
}

// SettleBudget 结算预算（执行完成后）
func (s *BudgetService) SettleBudget(ctx context.Context, reservationID string, actualCost float64) error {
    // 获取预留信息
    reservation, err := s.getReservation(ctx, reservationID)
    if err != nil {
        return err
    }
    
    // Redis Lua 脚本：原子结算
    script := `
        local user_id = KEYS[1]
        local reservation_id = ARGV[1]
        local estimated_cost = tonumber(ARGV[2])
        local actual_cost = tonumber(ARGV[3])
        
        local today = os.date("%Y-%m-%d")
        local used_key = "budget:used:" .. user_id .. ":" .. today
        local reserved_key = "budget:reserved:" .. user_id .. ":" .. today
        
        -- 释放预留
        redis.call("DECRBY", reserved_key, estimated_cost)
        
        -- 增加实际使用
        redis.call("INCRBY", used_key, actual_cost)
        redis.call("EXPIRE", used_key, 86400)
        
        -- 删除预留记录
        redis.call("DEL", "budget:reservation:" .. reservation_id)
        
        return 1
    `
    
    _, err = s.redis.Eval(ctx, script, 
        []string{reservation.UserID}, 
        reservationID, 
        reservation.EstimatedCost, 
        actualCost,
    ).Result()
    
    if err != nil {
        return fmt.Errorf("结算预算失败: %w", err)
    }
    
    // 更新数据库记录
    return s.updateReservationSettled(ctx, reservationID, actualCost)
}

// RefundBudget 退还预算（执行失败时）
func (s *BudgetService) RefundBudget(ctx context.Context, reservationID string) error {
    reservation, err := s.getReservation(ctx, reservationID)
    if err != nil {
        return err
    }
    
    script := `
        local user_id = KEYS[1]
        local estimated_cost = tonumber(ARGV[1])
        local reservation_id = ARGV[2]
        
        local today = os.date("%Y-%m-%d")
        local reserved_key = "budget:reserved:" .. user_id .. ":" .. today
        
        -- 释放预留
        redis.call("DECRBY", reserved_key, estimated_cost)
        redis.call("DEL", "budget:reservation:" .. reservation_id)
        
        return 1
    `
    
    _, err = s.redis.Eval(ctx, script, 
        []string{reservation.UserID}, 
        reservation.EstimatedCost, 
        reservationID,
    ).Result()
    
    if err != nil {
        return fmt.Errorf("退还预算失败: %w", err)
    }
    
    return s.updateReservationRefunded(ctx, reservationID)
}
```

### 8.2 原子任务领取（TaskService）

```go
package services

import (
    "context"
    "fmt"
    "time"

    "github.com/OWLGIANT/assistant/internal/models"
    "gorm.io/gorm"
)

// TaskService 任务执行服务
type TaskService struct {
    db *gorm.DB
}

// ClaimTask 原子领取任务（使用 SELECT FOR UPDATE SKIP LOCKED）
func (s *TaskService) ClaimTask(ctx context.Context, workerID string, taskTypes []models.TaskType) (*models.BackgroundTask, error) {
    var task models.BackgroundTask
    
    err := s.db.Transaction(func(tx *gorm.DB) error {
        // 原子领取
        query := tx.Where("status = ?", models.TaskStatusPending).
            Where("type IN ?", taskTypes).
            Order("priority DESC, created_at ASC").
            Limit(1).
            Clauses(clause.Locking{
                Strength: "UPDATE",
                Options:  "SKIP LOCKED",
            })
        
        if err := query.First(&task).Error; err != nil {
            return err
        }
        
        // 更新为已领取
        now := time.Now()
        updates := map[string]interface{}{
            "status":     models.TaskStatusClaimed,
            "worker_id":  workerID,
            "started_at": now,
        }
        
        return tx.Model(&task).Updates(updates).Error
    })
    
    if err != nil {
        if err == gorm.ErrRecordNotFound {
            return nil, fmt.Errorf("没有可用任务")
        }
        return nil, err
    }
    
    return &task, nil
}
```

### 8.3 执行记录跟踪（ExecutionService）

```go
package services

// CreateExecution 创建执行记录（带预算预留）
func (s *ExecutionService) CreateExecution(ctx context.Context, req *CreateExecutionRequest) (*models.ExecutionRecord, error) {
    // 1. 估算成本
    estimatedCost := s.estimateCost(req.Model, req.EstimatedTokens)
    
    // 2. 预留预算
    reservationID, err := s.budgetService.ReserveBudget(ctx, req.UserID, estimatedCost)
    if err != nil {
        return nil, fmt.Errorf("预留预算失败: %w", err)
    }
    
    // 3. 创建执行记录
    exec := &models.ExecutionRecord{
        ExecutionID:      generateExecutionID(),
        UserID:           req.UserID,
        ExecutionType:    req.Type,
        Status:           models.ExecutionStatusPending,
        ReservationID:    &reservationID,
        EstimatedCostUSD: estimatedCost,
        CreatedAt:        time.Now(),
    }
    
    if err := s.store.CreateExecution(ctx, exec); err != nil {
        // 创建失败，退还预算
        _ = s.budgetService.RefundBudget(ctx, reservationID)
        return nil, err
    }
    
    return exec, nil
}

// CompleteExecution 完成执行（结算预算）
func (s *ExecutionService) CompleteExecution(ctx context.Context, executionID string, result *ExecutionResult) error {
    exec, err := s.store.GetExecutionByID(ctx, executionID)
    if err != nil {
        return err
    }
    
    // 计算实际成本
    actualCost := s.calculateActualCost(result.TokensIn, result.TokensOut, result.Model)
    
    // 结算预算
    if exec.ReservationID != nil {
        if err := s.budgetService.SettleBudget(ctx, *exec.ReservationID, actualCost); err != nil {
            return fmt.Errorf("结算预算失败: %w", err)
        }
    }
    
    // 更新执行记录
    now := time.Now()
    updates := map[string]interface{}{
        "status":          models.ExecutionStatusCompleted,
        "progress":        100,
        "input_tokens":    result.TokensIn,
        "output_tokens":   result.TokensOut,
        "actual_cost_usd": actualCost,
        "completed_at":    now,
        "duration_ms":     int(now.Sub(exec.CreatedAt).Milliseconds()),
    }
    
    return s.store.UpdateExecution(ctx, executionID, updates)
}
```

## 9. 参考资料

- **LLMKit**: https://github.com/smigolsmigol/llmkit
  - 预留-结算模式（Reservation Pattern）
  - Redis Lua 脚本实现原子操作
  
- **AutoGPT**: https://github.com/Significant-Gravitas/AutoGPT
  - 任务状态机设计
  - `SELECT FOR UPDATE SKIP LOCKED` 原子领取
  
- **calc-session-tokens**: https://github.com/toaruR/calc-session-tokens
  - Token 细分和精确计算
  - 层级会话聚合
  
- **项目编码规范**: `.claude/rules/`
  - Go 风格总纲
  - 数据库设计规范
  - API 设计规范
