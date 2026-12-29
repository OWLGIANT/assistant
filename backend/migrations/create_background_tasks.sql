-- 后台任务表
CREATE TABLE background_tasks (
    -- 主键
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),

    -- 用户关联
    user_id UUID NOT NULL,

    -- 任务类型（枚举所有类型）
    type VARCHAR(50) NOT NULL CHECK (type IN (
        'sandbox_run',          -- Docker 沙箱执行
        'k3s_run',              -- K8s 集群执行
        'strategy_optimize',    -- 策略参数优化（暂不实现）
        'factor_analysis',      -- 因子分析（暂不实现）
        'portfolio_optimize',   -- 投资组合优化（暂不实现）
        'data_analysis',        -- 数据分析报告
        'data_import',          -- 数据导入
        'data_export',          -- 数据导出
        'document_process',     -- 文档批量处理
        'knowledge_index',      -- 知识库重建索引
        'scheduled_report',     -- 定时报告生成
        'data_sync',            -- 数据同步
        'load_test',            -- 负载测试
        'api_test'              -- API 测试
    )),

    -- 任务名称（用户可见的友好名称）
    name VARCHAR(200),

    -- 任务状态
    status VARCHAR(20) NOT NULL DEFAULT 'pending' CHECK (status IN (
        'pending',      -- 等待执行
        'running',      -- 执行中
        'completed',    -- 已完成
        'failed',       -- 失败
        'timeout',      -- 超时
        'cancelled'     -- 已取消
    )),

    -- 输入参数（JSON，每种任务类型不同）
    input JSONB NOT NULL,

    -- 输出结果（JSON）
    output JSONB,

    -- 执行信息
    worker_id VARCHAR(100),     -- 执行的 Worker ID
    run_id VARCHAR(200),        -- sandbox/k3s 返回的 run_id
    exit_code INT,              -- 退出码
    duration_ms INT,            -- 执行耗时（毫秒）

    -- 进度追踪
    progress INT DEFAULT 0 CHECK (progress >= 0 AND progress <= 100),  -- 0-100
    progress_message TEXT,      -- 进度描述

    -- 日志
    logs TEXT,                  -- 执行日志

    -- 错误信息
    error TEXT,
    error_type VARCHAR(50),     -- 错误类型（timeout, execution_error, validation_error）

    -- 重试机制
    retry_count INT DEFAULT 0,
    max_retries INT DEFAULT 3,

    -- 优先级
    priority INT DEFAULT 5 CHECK (priority >= 1 AND priority <= 10),  -- 1=最高，10=最低

    -- 定时任务字段
    is_recurring BOOLEAN DEFAULT FALSE,  -- 是否为定时任务
    schedule VARCHAR(100),               -- Cron 表达式（如 "0 9 * * *"）
    enabled BOOLEAN DEFAULT TRUE,        -- 是否启用（仅定时任务）
    next_run_at TIMESTAMP,              -- 下次执行时间（仅定时任务）
    last_run_at TIMESTAMP,              -- 上次执行时间（仅定时任务）
    parent_task_id UUID,                -- 父任务ID（定时任务的执行记录指向父任务）

    -- 时间戳
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    started_at TIMESTAMP,
    completed_at TIMESTAMP,

    -- 软删除
    deleted_at TIMESTAMP,

    -- 索引
    CONSTRAINT fk_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
);

-- 索引设计
CREATE INDEX idx_tasks_user_status
    ON background_tasks(user_id, status, created_at DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_tasks_pending
    ON background_tasks(priority DESC, created_at ASC)
    WHERE status = 'pending' AND deleted_at IS NULL;

CREATE INDEX idx_tasks_type_status
    ON background_tasks(type, status)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_tasks_created_at
    ON background_tasks(created_at DESC)
    WHERE deleted_at IS NULL;

CREATE INDEX idx_tasks_scheduled
    ON background_tasks(next_run_at ASC)
    WHERE is_recurring = TRUE AND enabled = TRUE AND deleted_at IS NULL;

CREATE INDEX idx_tasks_parent
    ON background_tasks(parent_task_id)
    WHERE parent_task_id IS NOT NULL AND deleted_at IS NULL;

-- 注释
COMMENT ON TABLE background_tasks IS '后台任务表';
COMMENT ON COLUMN background_tasks.type IS '任务类型：sandbox_run, k3s_run, strategy_optimize 等';
COMMENT ON COLUMN background_tasks.status IS '任务状态：pending, running, completed, failed, timeout, cancelled';
COMMENT ON COLUMN background_tasks.input IS '任务输入参数（JSON），每种类型不同';
COMMENT ON COLUMN background_tasks.output IS '任务输出结果（JSON）';
COMMENT ON COLUMN background_tasks.priority IS '优先级：1=最高，10=最低，默认 5';
COMMENT ON COLUMN background_tasks.progress IS '进度：0-100';
COMMENT ON COLUMN background_tasks.is_recurring IS '是否为定时任务';
COMMENT ON COLUMN background_tasks.schedule IS 'Cron 表达式，如 "0 9 * * *" 表示每天 9:00';
COMMENT ON COLUMN background_tasks.parent_task_id IS '定时任务的执行记录指向父任务ID';
