-- 执行记录表（统一的执行记录，整合 LLM 调用和后台任务）
CREATE TABLE execution_records (
    -- 主键
    id BIGSERIAL PRIMARY KEY,

    -- 执行标识（全局唯一）
    execution_id VARCHAR(64) UNIQUE NOT NULL,

    -- 用户关联
    user_id VARCHAR(64) NOT NULL,

    -- 执行类型
    execution_type VARCHAR(32) NOT NULL CHECK (execution_type IN (
        'llm_call',         -- LLM 调用
        'background_task',  -- 后台任务
        'workflow',         -- 工作流
        'tool_call'         -- 工具调用
    )),

    -- 关联信息（可选）
    session_id VARCHAR(36),              -- 关联会话
    parent_execution_id VARCHAR(64),     -- 父执行（嵌套场景）
    task_id VARCHAR(36),                 -- 关联后台任务
    run_id VARCHAR(64),                  -- 关联 runner

    -- 执行状态（扩展 AutoGPT 的状态机）
    status VARCHAR(24) NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending',      -- 等待执行
        'claimed',      -- 已被 worker 领取（新增）
        'running',      -- 执行中
        'completed',    -- 已完成
        'failed',       -- 失败
        'timeout',      -- 超时
        'cancelled'     -- 已取消
    )),

    -- 进度
    progress INT DEFAULT 0 CHECK (progress >= 0 AND progress <= 100),

    -- 输入输出（JSON）
    input JSONB,
    output JSONB,
    metadata JSONB,

    -- Token 细分（参考 calc-session-tokens）
    input_tokens INTEGER DEFAULT 0,
    output_tokens INTEGER DEFAULT 0,
    cache_read_tokens INTEGER DEFAULT 0,      -- 缓存读取
    cache_creation_tokens INTEGER DEFAULT 0,  -- 缓存创建
    reasoning_tokens INTEGER DEFAULT 0,       -- 思维链

    -- 成本（估算和实际）
    estimated_cost_usd DECIMAL(10,6) DEFAULT 0,
    actual_cost_usd DECIMAL(10,6) DEFAULT 0,

    -- 执行耗时（毫秒）
    duration_ms INTEGER,

    -- 执行信息
    model VARCHAR(64),          -- LLM 模型
    agent VARCHAR(32),          -- 代理类型
    worker_id VARCHAR(64),      -- 执行 worker
    steps INTEGER DEFAULT 0,    -- 执行步骤数

    -- 预算预留
    reservation_id VARCHAR(64),

    -- 日志和错误
    logs TEXT,
    error TEXT,
    error_type VARCHAR(64),

    -- 时间戳
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    deleted_at TIMESTAMP
);

-- 索引设计（优化查询性能）
-- 1. 用户查询（最常用）
CREATE INDEX idx_execution_records_user_created
    ON execution_records(user_id, created_at DESC)
    WHERE deleted_at IS NULL;

-- 2. 执行 ID 查询
CREATE INDEX idx_execution_records_execution_id
    ON execution_records(execution_id)
    WHERE deleted_at IS NULL;

-- 3. 会话查询
CREATE INDEX idx_execution_records_session
    ON execution_records(session_id, created_at DESC)
    WHERE session_id IS NOT NULL AND deleted_at IS NULL;

-- 4. 类型和状态筛选
CREATE INDEX idx_execution_records_type_status
    ON execution_records(execution_type, status, created_at DESC)
    WHERE deleted_at IS NULL;

-- 5. 待执行任务（原子领取）
CREATE INDEX idx_execution_records_pending
    ON execution_records(created_at ASC)
    WHERE status = 'pending' AND deleted_at IS NULL;

-- 6. 父执行查询（层级追踪）
CREATE INDEX idx_execution_records_parent
    ON execution_records(parent_execution_id, created_at DESC)
    WHERE parent_execution_id IS NOT NULL AND deleted_at IS NULL;

-- 7. 预算预留关联
CREATE INDEX idx_execution_records_reservation
    ON execution_records(reservation_id)
    WHERE reservation_id IS NOT NULL;

-- 8. 时间范围查询（统计用）
CREATE INDEX idx_execution_records_created_at
    ON execution_records(created_at DESC)
    WHERE deleted_at IS NULL;

-- 表注释
COMMENT ON TABLE execution_records IS '统一的执行记录表，整合 LLM 调用和后台任务';
COMMENT ON COLUMN execution_records.execution_id IS '全局唯一执行标识';
COMMENT ON COLUMN execution_records.execution_type IS '执行类型：llm_call, background_task, workflow, tool_call';
COMMENT ON COLUMN execution_records.status IS '执行状态：pending, claimed, running, completed, failed, timeout, cancelled';
COMMENT ON COLUMN execution_records.parent_execution_id IS '父执行ID，支持嵌套执行（子代理）';
COMMENT ON COLUMN execution_records.input_tokens IS '输入 token 数';
COMMENT ON COLUMN execution_records.output_tokens IS '输出 token 数';
COMMENT ON COLUMN execution_records.cache_read_tokens IS '从缓存读取的 token 数';
COMMENT ON COLUMN execution_records.cache_creation_tokens IS '写入缓存的 token 数';
COMMENT ON COLUMN execution_records.reasoning_tokens IS '思维链 token 数';
COMMENT ON COLUMN execution_records.estimated_cost_usd IS '估算成本（USD）';
COMMENT ON COLUMN execution_records.actual_cost_usd IS '实际成本（USD）';
COMMENT ON COLUMN execution_records.reservation_id IS '预算预留ID';
COMMENT ON COLUMN execution_records.progress IS '进度 0-100';


-- 预算预留表（参考 LLMKit 的 Reservation Pattern）
CREATE TABLE budget_reservations (
    -- 主键
    id BIGSERIAL PRIMARY KEY,

    -- 预留标识（全局唯一）
    reservation_id VARCHAR(64) UNIQUE NOT NULL,

    -- 用户关联
    user_id VARCHAR(64) NOT NULL,

    -- 执行关联
    execution_id VARCHAR(64) NOT NULL,

    -- 估算值
    estimated_tokens INTEGER NOT NULL,
    estimated_cost DECIMAL(10,6) NOT NULL,

    -- 实际值（结算后填入）
    actual_tokens INTEGER,
    actual_cost DECIMAL(10,6),

    -- 退还金额（失败或差额）
    refunded_cost DECIMAL(10,6),

    -- 预留状态
    status VARCHAR(20) NOT NULL DEFAULT 'reserved' CHECK (status IN (
        'reserved',  -- 已预留
        'settled',   -- 已结算
        'refunded',  -- 已退还
        'expired'    -- 已过期
    )),

    -- 时间戳
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    settled_at TIMESTAMP,
    expired_at TIMESTAMP
);

-- 索引设计
-- 1. 用户查询
CREATE INDEX idx_budget_reservations_user_created
    ON budget_reservations(user_id, created_at DESC);

-- 2. 预留 ID 查询
CREATE INDEX idx_budget_reservations_reservation_id
    ON budget_reservations(reservation_id);

-- 3. 执行关联查询
CREATE INDEX idx_budget_reservations_execution
    ON budget_reservations(execution_id);

-- 4. 状态查询（清理过期预留）
CREATE INDEX idx_budget_reservations_status_created
    ON budget_reservations(status, created_at DESC);

-- 5. 活跃预留（统计当日预算）
CREATE INDEX idx_budget_reservations_active
    ON budget_reservations(user_id, created_at DESC)
    WHERE status = 'reserved';

-- 表注释
COMMENT ON TABLE budget_reservations IS '预算预留记录表（Reservation Pattern）';
COMMENT ON COLUMN budget_reservations.reservation_id IS '全局唯一预留标识';
COMMENT ON COLUMN budget_reservations.estimated_tokens IS '估算 token 数';
COMMENT ON COLUMN budget_reservations.estimated_cost IS '估算成本（USD）';
COMMENT ON COLUMN budget_reservations.actual_tokens IS '实际 token 数（结算后）';
COMMENT ON COLUMN budget_reservations.actual_cost IS '实际成本（USD，结算后）';
COMMENT ON COLUMN budget_reservations.refunded_cost IS '退还金额（USD）';
COMMENT ON COLUMN budget_reservations.status IS '预留状态：reserved, settled, refunded, expired';


-- 执行尝试历史表（可选，记录每次重试）
CREATE TABLE execution_attempts (
    -- 主键
    id BIGSERIAL PRIMARY KEY,

    -- 执行关联
    execution_id VARCHAR(64) NOT NULL,

    -- 尝试信息
    attempt_number INTEGER NOT NULL,
    worker_id VARCHAR(64),

    -- 状态
    status VARCHAR(24) NOT NULL CHECK (status IN (
        'started',
        'completed',
        'failed',
        'timeout',
        'cancelled'
    )),

    -- 错误信息
    error TEXT,
    error_type VARCHAR(64),

    -- 时间戳
    started_at TIMESTAMP NOT NULL DEFAULT NOW(),
    completed_at TIMESTAMP,

    -- 唯一约束（一个执行的每次尝试编号唯一）
    UNIQUE (execution_id, attempt_number)
);

-- 索引设计
CREATE INDEX idx_execution_attempts_execution
    ON execution_attempts(execution_id, attempt_number DESC);

CREATE INDEX idx_execution_attempts_started
    ON execution_attempts(started_at DESC);

-- 表注释
COMMENT ON TABLE execution_attempts IS '执行尝试历史表（记录重试）';
COMMENT ON COLUMN execution_attempts.attempt_number IS '尝试次数（1, 2, 3...）';
COMMENT ON COLUMN execution_attempts.status IS '尝试状态：started, completed, failed, timeout, cancelled';


-- 数据迁移辅助视图（整合新旧表数据）
CREATE VIEW v_all_executions AS
SELECT
    -- 新表数据
    id,
    execution_id,
    user_id,
    execution_type,
    session_id,
    status,
    progress,
    input_tokens + output_tokens + cache_read_tokens + cache_creation_tokens + reasoning_tokens AS total_tokens,
    input_tokens,
    output_tokens,
    actual_cost_usd AS cost_usd,
    model,
    agent,
    steps,
    created_at,
    'execution_records' AS source_table
FROM execution_records
WHERE deleted_at IS NULL

UNION ALL

SELECT
    -- 旧表数据（assistant_usage）
    id,
    run_id AS execution_id,
    user_id,
    'llm_call' AS execution_type,
    NULL AS session_id,
    'completed' AS status,
    100 AS progress,
    tokens_in + tokens_out AS total_tokens,
    tokens_in AS input_tokens,
    tokens_out AS output_tokens,
    cost_usd,
    model,
    agent,
    steps,
    created_at,
    'assistant_usage' AS source_table
FROM assistant_usage;

COMMENT ON VIEW v_all_executions IS '整合新旧执行记录的视图（用于过渡期）';
