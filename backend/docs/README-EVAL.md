# 知识库检索测评使用指南

> 覆盖 CLI 工具、评测集格式与当前基线状态。评测引擎：`pkg/knowledge/retrieve/evaluation.go`。

## 快速开始

```bash
cd backend

make eval            # 完整测评（194条）
make eval-compare    # 与上次结果对比
make eval-sample     # 示例集（20条）
make eval-help       # 帮助
```

前提：数据库可连通（`.env` 中 `DATABASE_URL`），且已导入 `docs/kb_corpus/` 语料并完成向量化。

## 评测集格式（JSONL，每行一条）

| 字段 | 说明 | 示例 |
|------|------|------|
| `query` | 查询语句（必填） | `"X100 Pro 电池能用几天"` |
| `expected` | 期望命中的文档 slug 数组（不带 `.md`）；**空数组 = 无答案用例** | `["x100-pro-manual"]` / `[]` |
| `expected_intent` | 可选意图标注，取值 `factual / comparison / list / how-to / identifier` | `"comparison"` |
| `relevant_chunk_keys` | 可选 chunk 级标注，格式 `"documentID:chunkIndex"`（需查库获取） | `["42:3"]` |
| `relevant_document_keys` | 新 schema 的文档级标注（与 `expected` 等价） | |
| `hops` | 可选多跳用例：`[{"query":"...","keys":["docID:chunk"]}]`，逐跳回放，前跳未命中即停止 | |
| `challenge` / `notes` | 标注说明 | |

意图识别由规则分析器 `AnalyzeQueryProfile` 完成，优先级：**对比 > 列举 > how-to > identifier（含型号实体且非对比时）> factual**。标注 `expected_intent` 时注意：
- 含 `区别/对比/和/跟/与/哪个好` 等词 → `comparison`
- 含 `有哪些/都有什么/列举` → `list`
- 含 `怎么/如何/怎样` → `how-to`
- 含型号（如 `X200-LITE`）且非对比 → `identifier`（会覆盖 how-to）

## 当前评测集状态（2027-01-01 扩充后）

- 总用例：**194 条**（文档级标注 180 条 + 无答案 14 条）
- 意图标注：**20 条**（comparison 8 / how-to 6 / list 3 / identifier 3）
- 语料覆盖：`docs/kb_corpus/general` 全部 **51 篇文档零缺口**（20 篇 RAG 技术语料 + 31 篇领域语料）
- 多跳 `hops` 用例暂无：需要数据库中真实 chunk key，待有库访问时补

## 基线结果（2027-01-01，详见 `eval_results/report_20270101_analysis.md`）

- 文档命中率 0.983、Recall@10 0.978、MRR@10 0.924、意图准确率 1.000
- 新增的 69 条用例命中率 100%，语料覆盖无盲区
- **无答案拒绝正确率 0%（14/14 全失败）**——检索总能返回分块，缺少最终相关性兜底门槛，是当前首要优化点
- 测评需使用知识库「通用知识库」所有者的用户 ID 运行（`local` 无可访问知识库，全 0 是假象）

## 指标与阈值

| 指标 | 含义 | 建议阈值 |
|------|------|---------|
| 文档命中率 | top10 内命中任一期望文档的比例 | ≥ 0.80 |
| Document Recall@10 | 期望文档全部被召回的比例 | ≥ 0.75 |
| Chunk Recall@5/10/30 | chunk 级召回（需 chunk 标注） | ≥ 0.70 |
| nDCG@10 | 排序质量 | ≥ 0.70 |
| 无答案拒绝正确率 | 无答案用例正确返回空的比例 | ≥ 0.80 |
| 意图识别准确率 | `expected_intent` 命中比例 | ≥ 0.90 |

阈值可通过环境变量覆盖：`THRESHOLD_RECALL=0.80 make eval`。阈值未达标时脚本退出码为 1，可直接用于 CI。

## 常用排查

```bash
# 查看失败 case（Recall@10 < 0.5）
jq '.results[] | select(.recall_at_10 < 0.5)' eval_results/latest.json

# 查看意图未命中的 case
jq '.results[] | select(.expected_intent_hit == false)' eval_results/latest.json

# 历史报告对比
jq '.avg_recall_at_10' eval_results/report_*.json
```

## 已知限制

1. 无答案用例判定严格（必须零召回且状态为 NoMatch/Empty），当前 14 条仅覆盖部分知识库外场景。
2. `hops` 与 chunk 级标注需要数据库访问，离线环境无法维护。
3. 评测依赖 embedding 服务可用性；远程库不可达时 `make eval` 会在连接阶段失败。
