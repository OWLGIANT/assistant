# 知识库检索测评模块设计方案

> 状态：设计稿（待评审）
> 本方案取代 `05-evaluation-and-scheduler.md` 中「评估模块」一节；调度模块部分仍然有效。
> 设计依据来自对主流开源测评框架的调研，非拍脑袋决定，依据见第 1 节，均附官方链接。

## 0. 目录

1. [设计依据（主流框架调研结论）](#1-设计依据主流框架调研结论)
2. [现状与差距](#2-现状与差距)
3. [模块定位：诊断 vs 测评](#3-模块定位诊断-vs-测评)
4. [规范流程（四阶段）](#4-规范流程四阶段)
5. [后端设计](#5-后端设计)
6. [前端设计](#6-前端设计)
7. [二期扩展（暂不实施）](#7-二期扩展暂不实施)
8. [实施步骤](#8-实施步骤)

---

## 1. 设计依据（主流框架调研结论）

### 1.1 标准测评流程：所有主流框架都是同一条四阶段链路

| 阶段 | LangSmith | RAGAS (0.5+) | promptfoo | DeepEval |
|---|---|---|---|---|
| ① 定义测试集 | Dataset + Example（inputs / outputs / metadata，schema 自由） | `Dataset`（query / expected_output / metadata） | YAML `tests:`（vars + assert） | `EvaluationDataset` + `Golden` |
| ② 批量执行 | `evaluate()` 产生一次 **Experiment** | `@experiment()` + `run.arun(dataset, name=...)` | `promptfoo eval`（providers × tests 矩阵） | `evaluate(test_cases, metrics)` |
| ③ 指标计算 | evaluator（规则 / LLM-as-judge） | metrics（规则 + LLM） | assert + threshold | 50+ metrics，带阈值 pass/fail |
| ④ 报告与对比 | 对比两次 Experiment（含 pairwise） | `to_pandas()` + run 对比 | `promptfoo view` 矩阵视图、pass rate | Confident AI 仪表盘 |

- LangSmith 评估文档：https://docs.smith.langchain.com/evaluation
- RAGAS：https://github.com/explodinggradients/ragas 、https://docs.ragas.io/
- promptfoo：https://github.com/promptfoo/promptfoo 、https://www.promptfoo.dev/docs/
- DeepEval：https://github.com/confident-ai/deepeval 、https://docs.confident-ai.com/

**结论**：本模块按「测评集 → 测评任务（Experiment）→ 指标 → 报告对比」四阶段设计，这是四个框架的共识结构。

### 1.2 指标体系：以确定性 IR 指标为主，LLM-as-judge 为辅（二期）

**主流检索评测定量指标**（BEIR / MTEB / trec_eval 口径，BEIR：https://github.com/beir-cellar/beir ，MTEB：https://github.com/embeddings-benchmark/mteb ，MTEB 检索主指标即 nDCG@10）：

| 指标 | 定义 | 说明 |
|---|---|---|
| Recall@k | `|Relevant ∩ Retrieved@k| / |Relevant|` | 相关文档被找回来的比例 |
| Precision@k | `|Relevant ∩ Retrieved@k| / k` | 前 k 条里有多少是相关的 |
| MRR@10 | 每查询取首个相关结果排名倒数，再取平均 | 衡量第一条命中是否靠前 |
| nDCG@10 | DCG 按位置 log₂ 折损，除以理想排序 IDCG | 排序质量主指标，[0,1] |
| Hit Rate@k | 至少命中一条相关的查询占比 | 单相关文档时 Recall@k 退化为 Hit Rate |
| no-answer 准确率 | 期望"答不了"的查询，系统是否正确返回空 | 本项目特有场景（库外问题不乱答） |

**为什么一期不引入 LLM-as-judge（RAGAS Context Precision/Recall 等）**：
1. 确定性指标可复现、零额外成本；LLM-as-judge 存在 prompt 敏感与自洽性偏差，LangChain 官方明确提醒不要盲目信任单一自动指标。
2. 项目原则是"查询阶段优先用规则、不新增模型调用"（见项目检索备忘），RAGAS 类指标每次评测要为每个 chunk 附加一次 LLM 判定，成本与延迟随用例数线性放大。
3. BEIR/MTEB 公开榜单全部采用 qrels + 确定性指标，与业界可比。

**结论**：一期完全复用 `pkg/knowledge/retrieve/evaluation.go` 现有指标引擎（其 Recall@k / Precision@k / MRR@10 / nDCG@10 实现已符合 trec_eval 口径），二期再评估是否引入 RAGAS 式 LLM 指标。

### 1.3 测试集格式：业界共识四段式

LangSmith Example = `inputs + outputs + metadata`；BEIR = `queries + qrels`；RAGAS = `query + expected_output + metadata`。没有 ISO 标准，但共识字段是：

```
输入（query）
  + 期望出处（relevant chunk/document，即 qrels，检索指标的基础）
  + 可选参考答案（reference answer，供生成侧指标用，一期不采）
  + 可选元数据（分类、难度，供切片分析用）
```

社区实践建议起步规模 80–200 条、困难样本占比 ≥30%。本项目 `EvaluationCase` 的 JSONL schema（query / relevant_chunk_keys / relevant_document_ids / relevant_document_keys / expected_no_answer / expected_intent / notes）已经落在这个共识内，**一期沿用，不另造格式**。

---

## 2. 现状与差距

**已具备（后端）**：
- `pkg/knowledge/retrieve/evaluation.go`：完整指标引擎 + JSONL 加载（新旧 schema 兼容）
- `cmd/eval-knowledge/`：CLI 批量评测，能出 `EvaluationReport`
- `POST /v1/knowledge/retrieve-test`：单条查询临时调参诊断

**缺失（本方案要补的）**：
1. 测评集的持久化管理（现在评测集只存在于文件系统，Web 端不可见）
2. 测评任务的 Web 端创建、异步执行、进度查询
3. 每次执行的**配置快照**（生效的 top_k / 阈值 / rerank / 查询计划开关），没有快照就无法回答"哪次配置更好"
4. 报告持久化与多次结果的对比视图
5. 检索测试 → 测评集的反向闭环（诊断时顺手把命中结果标注为用例）

---

## 3. 模块定位：诊断 vs 测评

参照 LangSmith 的概念划分（playground/在线诊断 vs offline evaluation），两个功能明确定位、不再混在一个面板里：

| | 检索诊断（现有，改名） | 检索测评（新建） |
|---|---|---|
| 输入 | 单条临时问题 | 固定测评集（几十到几百条） |
| 参数 | 临时覆盖，不落盘 | 任务级配置，随任务快照落盘 |
| 产出 | 当次结果 + 轨迹（看完即弃） | 指标报告（持久化，可对比） |
| 用途 | 调试单条 badcase | 调参前后回归验证、量化收益 |
| 对应概念 | LangSmith playground | LangSmith Experiment / promptfoo eval |

---

## 4. 规范流程（四阶段）

```
① 测评集管理                ② 创建测评任务              ③ 执行与打分                ④ 报告与对比
┌─────────────────┐   ┌──────────────────┐   ┌───────────────────┐   ┌──────────────────┐
│ JSONL 导入 /     │   │ 选测评集 +        │   │ 逐条调用正式       │   │ 汇总指标卡片      │
│ 在线建用例 /     │──▶│ 知识库范围 +      │──▶│ Retriever，复用    │──▶│ 逐条用例指标表    │
│ 诊断页一键标注   │   │ 检索配置快照      │   │ evaluation.go 打分 │   │ 失败用例下钻      │
└─────────────────┘   └──────────────────┘   └───────────────────┘   │ 多次 run 对比 Δ   │
                                                                      └──────────────────┘
```

关键约束：
- 测评任务执行时**只读**生效配置并快照，不允许"边测边改"。
- 逐条执行复用正式 Retriever（与聊天链路同一条路径，含 trace），保证测出来的就是线上行为。
- 任一用例失败不中断整批（与现有 `RunRetrievalEvaluation` 行为一致），错误记入该用例结果。

---

## 5. 后端设计

### 5.1 数据模型（4 张表，GORM，随 store 自动迁移）

```go
// 测评集：LangSmith Dataset 的对应物。不绑定单一知识库（同一测评集可跨配置/跨库跑），
// 旧方案 dataset 绑死 knowledge_base_id 的设计废弃。
type EvalDataset struct {
    ID          int64     `gorm:"primaryKey;autoIncrement"`
    UserID      string    `gorm:"type:varchar(64);index;not null"`
    Name        string    `gorm:"type:varchar(128);not null"`
    Description string    `gorm:"type:text"`
    CaseCount   int       `gorm:"not null;default:0"`
    CreatedAt   time.Time `gorm:"not null"`
    UpdatedAt   time.Time `gorm:"not null"`
}

// 测评用例：BEIR qrels 的对应物。三种标注粒度沿用现有 EvaluationCase。
type EvalCase struct {
    ID                   int64          `gorm:"primaryKey;autoIncrement"`
    DatasetID            int64          `gorm:"index;not null"`
    Query                string         `gorm:"type:text;not null"`
    RelevantChunkKeys    datatypes.JSON `gorm:"type:json"` // ["12:3", ...]，片段级 qrels
    RelevantDocumentKeys datatypes.JSON `gorm:"type:json"` // ["refund-policy", ...]，文档级 qrels
    ExpectedNoAnswer     bool           `gorm:"not null;default:false"`
    ExpectedIntent       string         `gorm:"type:varchar(32)"`
    Category             string         `gorm:"type:varchar(64)"` // 元数据：分类，供切片对比
    Difficulty           string         `gorm:"type:varchar(16)"` // 元数据：easy/medium/hard
    Notes                string         `gorm:"type:text"`
    CreatedAt            time.Time      `gorm:"not null"`
}

// 测评任务：LangSmith Experiment 的对应物。核心是 ConfigSnapshot 配置快照。
type EvalRun struct {
    ID             int64          `gorm:"primaryKey;autoIncrement"`
    UserID         string         `gorm:"type:varchar(64);index;not null"`
    DatasetID      int64          `gorm:"index;not null"`
    Name           string         `gorm:"type:varchar(128);not null"`
    ConfigSnapshot datatypes.JSON `gorm:"type:json;not null"` // 本次生效的完整检索配置
    Status         string         `gorm:"type:varchar(16);not null"` // pending/running/completed/failed
    Progress       int            `gorm:"not null;default:0"`        // 已完成用例数
    Report         datatypes.JSON `gorm:"type:json"`                 // EvaluationReport 汇总（不含逐条）
    ErrorMessage   string         `gorm:"type:text"`
    DurationMS     int64
    StartedAt      *time.Time
    CompletedAt    *time.Time
    CreatedAt      time.Time      `gorm:"not null"`
}

// 逐条用例结果：下钻与回归定位用。
type EvalCaseResult struct {
    ID             int64          `gorm:"primaryKey;autoIncrement"`
    RunID          int64          `gorm:"index;not null"`
    CaseID         int64          `gorm:"index;not null"`
    Result         datatypes.JSON `gorm:"type:json;not null"` // QueryEvaluationResult 全量
    CreatedAt      time.Time      `gorm:"not null"`
}
```

`Report` 存 `EvaluationReport`（去掉 `Results` 数组，逐条结果在 `EvalCaseResult`），避免行内塞大 JSON。

### 5.2 指标引擎：复用，不重写

- `RunRetrievalEvaluation(ctx, cases, searchFunc)` 原样复用；Service 层把 `SearchFunc` 绑定为 `retriever.RetrieveKnowledgeWithOverrides(ctx, query, actor, kbIDs, overrides)`，overrides 来自任务的配置快照。
- 逐条结果 `QueryEvaluationResult` 直接序列化进 `EvalCaseResult.Result`。
- 唯一新增逻辑：进度上报（每完成 N 条更新 `Progress`）、取消（context 取消传播）。

### 5.3 API 设计（挂在现有 `/v1/knowledge` 路由组下）

```
# 测评集
POST   /v1/knowledge/evaluation/datasets                     创建测评集（name/description）
POST   /v1/knowledge/evaluation/datasets/:id/import          导入 JSONL（现有 LoadEvaluationCasesJSONL 解析，逐行校验返回行号错误）
GET    /v1/knowledge/evaluation/datasets                     列表（含 case_count）
GET    /v1/knowledge/evaluation/datasets/:id                 详情
GET    /v1/knowledge/evaluation/datasets/:id/cases           用例列表（分页）
POST   /v1/knowledge/evaluation/datasets/:id/cases           新增单条用例
PUT    /v1/knowledge/evaluation/cases/:caseId                修改用例
DELETE /v1/knowledge/evaluation/cases/:caseId                删除用例
DELETE /v1/knowledge/evaluation/datasets/:id                 删除测评集

# 测评任务（Experiment）
POST   /v1/knowledge/evaluation/runs                         创建并启动（异步）
GET    /v1/knowledge/evaluation/runs                         任务列表
GET    /v1/knowledge/evaluation/runs/:id                     任务详情（含进度与 report 汇总）
GET    /v1/knowledge/evaluation/runs/:id/results             逐条结果（支持 only_failed=true 过滤）
DELETE /v1/knowledge/evaluation/runs/:id                     删除任务

# 对比
GET    /v1/knowledge/evaluation/runs/compare?ids=1,2,3       多次 run 的指标对比表（逐指标返回 delta）

# 从诊断页一键收藏
POST   /v1/knowledge/evaluation/datasets/:id/cases/from-hit  以一次 retrieve-test 的查询+命中结果为底稿创建用例
```

**ConfigSnapshot 结构**（对比的根基，字段与 retrieve-test 回显一致）：

```jsonc
{
  "knowledge_base_ids": [1, 2],
  "top_k": 8,
  "min_similarity": null,        // null = 走系统策略
  "rerank_min_score": null,
  "use_llm_query_plan": false,
  "embedding_model": "bge-m3",   // 快照时回显，换模型后旧报告仍然可解释
  "created_from": "web"          // web | cli
}
```

**异步执行**：与 `ReloadDocumentSource` 同模式——handler 创建 `EvalRun` 记录（status=pending）后 `go func()` 执行，逐条更新 Progress；Web 端轮询 `GET /runs/:id`。不引入消息队列（当前部署形态是单机，YAGNI）。

### 5.4 权限与规模约束

- 所有接口按 `CurrentUserID` 隔离，只能看到自己的测评集与任务。
- 单测评集用例上限 500 条（社区实践 80–200 条已够调参回归，500 防误传超大文件）；JSONL 单行上限沿用现有 4MB scanner buffer。
- 并发：同一用户同时只允许 1 个 running 任务（防重复点击放大检索开销）。

---

## 6. 前端设计

### 6.1 信息架构

知识库页现有两个面板改为三个 Tab（沿用 `kb-panel` 样式体系，不引入组件库）：

```
知识库页
├── Tab 1: 文档管理（现有，不动）
├── Tab 2: 检索诊断（现有"检索测试"面板改名，功能不动 + 新增一个按钮）
└── Tab 3: 检索测评（新页面，三个子区）
```

改名理由：现有面板做的事是单条查询临时调参诊断（playground 性质），"测试"与"测评"在 Tab 上并列会让人误解两者等价，按第 3 节的定位区分命名。

### 6.2 检索测评 Tab（新页面 `frontend/src/pages/knowledge/` 下新增 `EvaluationPanel.tsx`）

三个子区，对应四阶段流程：

**① 测评集管理**
- 测评集列表卡片：名称、用例数、更新时间；操作：导入 JSONL / 编辑用例 / 删除
- 导入弹窗：粘贴或选择 .jsonl 文件 → 后端逐行校验 → 展示「成功 N 条，失败行号 + 原因」
- 用例编辑抽屉：表格列出 query / 标注粒度（chunk 级 / 文档级 / no-answer）/ 分类 / 难度 / 备注，行内编辑，符合"验收标准可量化"的习惯——每条用例的标注就是它的期望值

**② 测评任务（创建 + 执行监控）**
- 创建表单：测评集选择、知识库范围（多选，默认全部可见）、本次覆盖参数（top_k / 向量阈值 / rerank 分 / LLM 查询计划开关，均留空走系统策略——与诊断页同一套控件语义）
- 任务列表：名称、测评集、状态（pending/running/completed/failed）、进度条（completed/total）、耗时
- running 状态 3 秒轮询 `GET /runs/:id`，完成后自动刷新

**③ 报告与对比**
- 单次报告视图（`GET /runs/:id`）：
  - 顶部指标卡片行：Recall@5 / Recall@10 / Recall@30 / Precision@5 / MRR@10 / nDCG@10 / 文档命中率 / no-answer 准确率 / 意图准确率——只显示该 run 有标注用例的指标，卡片下标显示分母（"基于 42 条 chunk 级标注"），不显示无标注的空指标
  - 配置快照展示：生效 top_k、阈值、embedding 模型等，与诊断页回显同款样式
  - 逐条结果表：query、各指标、是否失败；支持 `only_failed` 过滤；点击行展开下钻——期望出处 vs 实际命中列表（复用诊断页 `kb-hit` 呈现），diff 高亮缺失的相关文档
- 对比视图（`GET /runs/compare?ids=`）：
  - 勾选 2–4 个 run → 指标对比表，每个指标一行，各 run 一列，单元格内用箭头+颜色标 Δ（涨绿跌红？不——按本项目约定：指标**涨=红(好) 跌=绿(差)** 的中国股市色仅在行情场景适用；此处按通用语义涨绿跌红会与项目其他地方冲突，定为 **改善=蓝、退化=橙**，色盲安全且不与行情语义混淆）
  - 对比表下方提示哪些用例在新 run 中从命中变未命中（回归定位）

### 6.3 诊断页唯一的改动：一键收藏为测评用例

诊断页结果区新增按钮「保存为测评用例」：把当前 query + 用户勾选的命中条目（chunk key / 文档 key）写入选定测评集（`cases/from-hit` 接口）。这是打通"诊断发现 badcase → 沉淀进测评集 → 下次测评回归验证"闭环的最小改动，也是 LangSmith "把生产 trace 回收进 dataset" 实践的本地化落地。

### 6.4 前端契约与文件

- `frontend/src/types/knowledge.ts`：新增 `EvalDataset` / `EvalCase` / `EvalRun` / `EvalCaseResult` / `EvalReport` 类型（字段与后端 JSON tag 一一对应，snake_case）
- `frontend/src/services/knowledge.ts`：新增 `evaluation` 系列函数（与现有 `testKnowledgeRetrieval` 并列，同一个 BASE 下）
- 新组件：`EvaluationPanel.tsx`（Tab 3 容器）+ `DatasetList` / `RunList` / `RunReportView` / `RunCompareView` 子组件；样式全部复用 `kb-*` 类，新增少量 `kb-eval-*` 类
- 量化验收沿用 `.claude/skills/frontend-qa` 标准（对齐、间距容差 ≤1px），是否执行验收由用户决定

---

## 7. 二期扩展（暂不实施）

1. **LLM-as-judge 指标**（RAGAS Context Precision/Recall、TruLens RAG Triad 的 Context Relevance）：仅当用户确认接受额外 LLM 成本后引入；做成可开关的 metric，不与确定性指标混算。参考：https://docs.ragas.io/en/stable/concepts/metrics/available_metrics/
2. **参考答案字段与生成侧指标**（faithfulness / answer relevancy）：需要测评集增加 `reference_answer`，属于答案质量范畴，一期只测检索。
3. **CLI 复用**：`cmd/eval-knowledge` 增加 `--web-report` 把 CLI 跑的结果写入 `EvalRun`（created_from=cli），统一进对比视图。
4. **CI 回归**：测评集固定后，配置改动跑一遍 run 并与基线 run 自动 diff（promptfoo 的 `assert + threshold` 思路）。

---

## 8. 实施步骤

| 阶段 | 内容 | 产出 |
|---|---|---|
| P1 | 4 张表 + store 层 + JSONL 导入校验 | 数据基础 |
| P2 | Service 层：测评集 CRUD、run 编排（复用 evaluation.go + 进度上报） | 后端核心 |
| P3 | Handler + 路由 + swagger 注释 | API 可用 |
| P4 | 前端 EvaluationPanel 三子区 + 诊断页收藏按钮 | Web 端可用 |
| P5 | 对比视图 + 失败下钻 | 闭环 |
| 二期 | LLM-as-judge、CLI 回写、CI 回归 | 按需 |

依赖关系：P1→P2→P3→(P4,P5 可并行)。调度模块（05 文档后半部分）与本模块无依赖，可并行实施。

---

## 附：本方案与旧方案（05 文档评估模块）的差异

| 点 | 旧方案 | 本方案 | 理由 |
|---|---|---|---|
| 指标 | 自定义 Recall/P/MRR/NDCG | 复用 evaluation.go（口径一致，零新代码） | 已存在且符合 trec_eval |
| 测评集与知识库 | dataset 绑死 knowledge_base_id | 解耦，run 时再选范围 | LangSmith/RAGAS 数据集均为独立实体；同一测评集才能跨配置对比 |
| 指标选择 | 一次性算全部 | 按标注粒度分母化展示，无标注不显示 | 指标混着平均会产生不可解释的数字 |
| 前端 | AntD 组件 | 沿用项目 kb-* 自有样式体系 | 项目前端未引入 AntD，旧方案代码无法落地 |
| Experiment 概念 | 无配置快照 | ConfigSnapshot 强制落盘 | 无快照的对比没有意义（promptfoo providers / LangSmith experiment 的核心） |
| LLM 指标 | 未提 | 明确二期、可开关 | 与项目"规则优先、控 LLM 成本"原则一致 |
