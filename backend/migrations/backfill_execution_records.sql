-- 将历史 assistant_usage 数据回填到统一执行记录表 execution_records。
-- 幂等：ON CONFLICT (execution_id) DO NOTHING，可重复执行。
-- execution_id 采用 "usage_" + usage 行主键，避免与 run_id 冲突。

INSERT INTO execution_records (
    execution_id, user_id, execution_type, status, progress,
    run_id, input, output,
    input_tokens, output_tokens,
    model, agent, steps,
    created_at, started_at, completed_at
)
SELECT
    'usage_' || u.id,
    u.user_id,
    'llm_call',
    'completed',
    100,
    u.run_id,
    CASE WHEN u.question IS NOT NULL AND u.question <> ''
         THEN json_build_object('question', u.question)
         ELSE NULL END,
    NULL,
    COALESCE(u.tokens_in, 0),
    COALESCE(u.tokens_out, 0),
    COALESCE(u.model, ''),
    COALESCE(u.agent, 'assistant'),
    COALESCE(u.steps, 0),
    u.created_at,
    u.created_at,
    u.created_at
FROM assistant_usage u
ON CONFLICT (execution_id) DO NOTHING;

-- 校验：两边数量应对齐
SELECT
    (SELECT COUNT(*) FROM assistant_usage)  AS usage_rows,
    (SELECT COUNT(*) FROM execution_records WHERE execution_id LIKE 'usage_%') AS backfilled_rows;
