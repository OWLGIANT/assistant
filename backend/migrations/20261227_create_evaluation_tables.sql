-- 知识库测评模块表结构
-- 创建时间：2026-12-27
-- 说明：包含测评集、测评任务、测评报告、测评结果四张表

-- 1. evaluation_datasets（测评集）
-- 存储用户上传的JSONL测评数据集
CREATE TABLE IF NOT EXISTS evaluation_datasets (
    id BIGSERIAL PRIMARY KEY,
    user_id VARCHAR(255) NOT NULL,
    knowledge_base_id BIGINT REFERENCES knowledge_bases(id) ON DELETE SET NULL,
    name VARCHAR(255) NOT NULL,
    description TEXT,
    file_name VARCHAR(500) NOT NULL,
    file_path VARCHAR(1000) NOT NULL,  -- 存储路径（如：uploads/eval/xxx.jsonl）
    case_count INT NOT NULL DEFAULT 0,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- 索引
CREATE INDEX IF NOT EXISTS idx_eval_datasets_user ON evaluation_datasets(user_id);
CREATE INDEX IF NOT EXISTS idx_eval_datasets_kb ON evaluation_datasets(knowledge_base_id);
CREATE INDEX IF NOT EXISTS idx_eval_datasets_created ON evaluation_datasets(created_at DESC);

COMMENT ON TABLE evaluation_datasets IS '测评数据集：用户上传的JSONL测试样本集合';
COMMENT ON COLUMN evaluation_datasets.knowledge_base_id IS '关联知识库ID，null表示通用测评集';
COMMENT ON COLUMN evaluation_datasets.file_path IS 'JSONL文件存储路径，用于读取和下载';
COMMENT ON COLUMN evaluation_datasets.case_count IS '测试样本数量，上传时解析JSONL得出';

-- 2. evaluation_runs（测评任务）
-- 存储测评任务的元信息和执行状态
CREATE TABLE IF NOT EXISTS evaluation_runs (
    id BIGSERIAL PRIMARY KEY,
    user_id VARCHAR(255) NOT NULL,
    dataset_id BIGINT NOT NULL REFERENCES evaluation_datasets(id) ON DELETE CASCADE,
    knowledge_base_id BIGINT REFERENCES knowledge_bases(id) ON DELETE SET NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'pending',  -- pending/running/completed/failed
    config_snapshot JSONB NOT NULL,  -- 保存RAG配置快照
    progress INT NOT NULL DEFAULT 0,  -- 0-100
    current_case INT NOT NULL DEFAULT 0,
    total_cases INT NOT NULL DEFAULT 0,
    started_at TIMESTAMP,
    completed_at TIMESTAMP,
    error_message TEXT,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP NOT NULL DEFAULT NOW(),

    CONSTRAINT check_status CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    CONSTRAINT check_progress CHECK (progress >= 0 AND progress <= 100)
);

-- 索引
CREATE INDEX IF NOT EXISTS idx_eval_runs_user ON evaluation_runs(user_id);
CREATE INDEX IF NOT EXISTS idx_eval_runs_dataset ON evaluation_runs(dataset_id);
CREATE INDEX IF NOT EXISTS idx_eval_runs_kb ON evaluation_runs(knowledge_base_id);
CREATE INDEX IF NOT EXISTS idx_eval_runs_status ON evaluation_runs(status);
CREATE INDEX IF NOT EXISTS idx_eval_runs_created ON evaluation_runs(created_at DESC);

COMMENT ON TABLE evaluation_runs IS '测评任务：每次执行的测评任务记录';
COMMENT ON COLUMN evaluation_runs.config_snapshot IS 'JSON格式，保存测评时的RAG配置（top_k、rerank等）';
COMMENT ON COLUMN evaluation_runs.progress IS '实时进度0-100，供前端轮询显示';
COMMENT ON COLUMN evaluation_runs.knowledge_base_id IS '被测评的知识库ID';

-- 3. evaluation_reports（测评报告）
-- 存储测评完成后的统计指标
CREATE TABLE IF NOT EXISTS evaluation_reports (
    id BIGSERIAL PRIMARY KEY,
    run_id BIGINT NOT NULL UNIQUE REFERENCES evaluation_runs(id) ON DELETE CASCADE,

    -- 统计数据
    cases INT NOT NULL DEFAULT 0,
    successful_cases INT NOT NULL DEFAULT 0,
    chunk_labeled_cases INT NOT NULL DEFAULT 0,
    document_labeled_cases INT NOT NULL DEFAULT 0,
    no_answer_cases INT NOT NULL DEFAULT 0,

    -- 核心指标
    avg_recall_at_5 NUMERIC(10, 4),
    avg_recall_at_10 NUMERIC(10, 4),
    avg_recall_at_30 NUMERIC(10, 4),
    avg_precision_at_5 NUMERIC(10, 4),
    avg_mrr_at_10 NUMERIC(10, 4),
    avg_ndcg_at_10 NUMERIC(10, 4),
    document_hit_rate NUMERIC(10, 4),
    avg_document_recall_at_10 NUMERIC(10, 4),
    avg_document_mrr_at_10 NUMERIC(10, 4),
    no_answer_accuracy NUMERIC(10, 4),
    intent_accuracy NUMERIC(10, 4),

    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- 索引
CREATE INDEX IF NOT EXISTS idx_eval_reports_run ON evaluation_reports(run_id);

COMMENT ON TABLE evaluation_reports IS '测评报告：每个任务的汇总统计指标';
COMMENT ON COLUMN evaluation_reports.run_id IS '关联的测评任务ID，一对一关系';

-- 4. evaluation_results（详细结果）
-- 存储每条查询的详细检索结果和指标
CREATE TABLE IF NOT EXISTS evaluation_results (
    id BIGSERIAL PRIMARY KEY,
    report_id BIGINT NOT NULL REFERENCES evaluation_reports(id) ON DELETE CASCADE,

    -- 查询信息
    query TEXT NOT NULL,
    intent VARCHAR(100),

    -- 检索结果
    retrieved_keys TEXT[],  -- ["12:3", "12:4", ...]
    retrieved_doc_ids INT[],

    -- 指标
    recall_at_5 NUMERIC(10, 4),
    recall_at_10 NUMERIC(10, 4),
    recall_at_30 NUMERIC(10, 4),
    precision_at_5 NUMERIC(10, 4),
    mrr_at_10 NUMERIC(10, 4),
    ndcg_at_10 NUMERIC(10, 4),

    -- 文档级指标
    document_hit BOOLEAN DEFAULT FALSE,
    document_recall_at_10 NUMERIC(10, 4),
    document_mrr_at_10 NUMERIC(10, 4),

    -- 特殊情况
    expected_no_answer BOOLEAN DEFAULT FALSE,
    no_answer_correct BOOLEAN DEFAULT FALSE,
    expected_intent_hit BOOLEAN DEFAULT FALSE,

    -- 错误
    error TEXT,

    created_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- 索引
CREATE INDEX IF NOT EXISTS idx_eval_results_report ON evaluation_results(report_id);
CREATE INDEX IF NOT EXISTS idx_eval_results_recall ON evaluation_results(recall_at_10);

COMMENT ON TABLE evaluation_results IS '测评详细结果：每条查询的检索结果和评分，支持失败case下钻';
COMMENT ON COLUMN evaluation_results.retrieved_keys IS '检索到的chunk键，格式为"文档ID:chunk索引"';
COMMENT ON COLUMN evaluation_results.retrieved_doc_ids IS '检索到的文档ID列表';
