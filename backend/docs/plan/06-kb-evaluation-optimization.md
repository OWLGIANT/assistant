# 知识库测评模块优化方案

> 基于现状分析和GitHub主流项目调研
> 创建时间：2026-12-27
> 目标：解决"无法快速测评"的核心痛点

---

## 📊 现状诊断

### 已有资产 ✅
1. **完整的指标引擎**：`pkg/knowledge/retrieve/evaluation.go`
   - Recall@5/10/30, Precision@5, MRR@10, nDCG@10
   - 文档级指标、no-answer准确率、意图准确率
   - 符合BEIR/MTEB标准

2. **CLI工具**：`cmd/eval-knowledge/main.go`
   - 可以从JSONL加载测试集
   - 可以运行批量测评

3. **设计文档**：`06-kb-retrieval-evaluation.md`
   - 四阶段流程设计完善
   - 数据模型设计合理
   - API设计完整

### 核心瓶颈 ❌

| 瓶颈 | 影响 | 阻塞的场景 |
|------|------|-----------|
| **无Web界面** | 必须用CLI，门槛高 | PM/QA无法自己测评 |
| **无测试集管理** | 每次从文件加载，无版本 | 无法追踪测试集演进 |
| **无任务管理** | 无进度、无历史、无对比 | 不知道哪次配置更好 |
| **无配置快照** | 不知道测评时用的什么参数 | 结果无法复现 |
| **无失败下钻** | 只看平均分，定位慢 | 改进没有方向 |
| **无CI集成** | 手动跑，易遗漏 | 配置改坏了不知道 |

**结论**：设计完善，但90%功能未实现 → "无法快速测评"的根因是**缺少可视化和自动化**。

---

## 🌍 主流项目调研总结

### 调研来源
- **RAGAS**: RAG评测框架，17.9k stars ([explodinggradients/ragas](https://github.com/explodinggradients/ragas))
- **LangSmith**: LangChain官方评测平台
- **promptfoo**: LLM测试工具，4.5k stars ([promptfoo/promptfoo](https://github.com/promptfoo/promptfoo))
- **DeepEval**: 50+ metrics，4.2k stars ([confident-ai/deepeval](https://github.com/confident-ai/deepeval))
- **TruLens**: RAG observability，2.1k stars

### 核心共识（所有项目都有的特性）

#### 1. 自动化优先
```
✅ 所有框架都支持CI/CD集成
✅ promptfoo: `promptfoo eval --config eval.yaml`
✅ RAGAS: `@experiment()` 装饰器
✅ DeepEval: `pytest` 插件
```
**对我们的启示**：CLI工具应该能输出机器可读格式（JSON），方便CI使用。

#### 2. 测试集是一等公民
```
✅ LangSmith: Dataset独立于Experiment
✅ RAGAS: Dataset可以跨pipeline复用
✅ promptfoo: tests定义在YAML，可版本化
```
**对我们的启示**：`06-kb-retrieval-evaluation.md`的设计正确（Dataset不绑定知识库）。

#### 3. Experiment = 配置快照 + 结果
```
✅ LangSmith: 每次run保存完整配置
✅ promptfoo: providers矩阵（多个配置并行测）
✅ DeepEval: test_cases + metrics配置快照
```
**对我们的启示**：`ConfigSnapshot`是核心，必须落地。

#### 4. 失败case优先展示
```
✅ 所有框架都有only_failed过滤
✅ DeepEval: 失败case自动分类（hallucination/relevance/toxicity）
✅ TruLens: 失败case的完整trace
```
**对我们的启示**：前端要能过滤失败case，并展示检索trace。

#### 5. 对比视图是刚需
```
✅ LangSmith: Pairwise comparison
✅ promptfoo: 矩阵视图（providers × tests）
✅ DeepEval: Confidence score + delta
```
**对我们的启示**：`06`文档有对比设计，需实现。

### 我们未考虑的最佳实践

#### 🔥 优先级1：阈值和告警

**所有生产级框架都有这个特性**：

| 框架 | 实现 | 示例 |
|------|------|------|
| **promptfoo** | `assert` + `threshold` | `assert: recall >= 0.8` |
| **DeepEval** | 每个metric有默认阈值 | `AnswerRelevancy(threshold=0.7)` |
| **RAGAS** | `run.scores['recall'] >= 0.8` | CI中判断pass/fail |

**价值**：
- 在CI中自动判断测评是否通过
- 配置改动后自动检测退化
- 团队对齐质量标准

**实现建议**：
```go
// EvalRun 添加字段
type EvalRun struct {
    // ...
    Thresholds       datatypes.JSON `json:"thresholds"` // {"recall_at_10": 0.8, "ndcg_at_10": 0.7}
    ThresholdsPassed bool           `json:"thresholds_passed"`
}
```

#### 🔥 优先级2：合成数据生成

**RAGAS核心特性**（2024论文成果）：

```python
# 自动生成测试问题
from ragas.testset.generator import TestsetGenerator
generator = TestsetGenerator.from_llm(llm)
testset = generator.generate_with_documents(
    documents=docs,
    test_size=50,
    distributions={
        "simple": 0.3,      # 简单事实查询
        "reasoning": 0.4,   # 需要推理
        "multi_context": 0.3 # 跨文档
    }
)
```

**价值**：
- 解决标注成本高的问题
- 自动生成edge cases
- 新增文档自动生成测试

**实现建议**（二期）：
- 调用LLM，输入文档，输出测试问题
- 类型：事实查询、推理、多跳、反事实
- 自动标注relevant chunks

#### 🔥 优先级3：增量测评

**promptfoo特性**：只测改动影响的部分

```yaml
# 只测评top 10%最相关的用例
filter: similarity > 0.9
```

**价值**：
- 快速验证改动影响
- 大测试集也能快速跑

**实现建议**：
```go
// API添加
POST /v1/knowledge/evaluation/runs
{
    "dataset_id": 1,
    "config_snapshot": {...},
    "filters": {
        "category": ["difficult", "edge_case"],  // 只跑特定分类
        "sample_rate": 0.1  // 或随机采样10%
    }
}
```

#### 🔥 优先级4：生产监控

**Confident AI强调的场景**：在生产中发现退化

```
1. 收集生产query
2. 人工标注一批（10-50条）
3. 定期回放这批query
4. 监控指标变化
```

**价值**：
- 发现真实用户痛点
- 监控embedding模型/索引变化的影响

**实现建议**（三期）：
- 从生产日志采样query
- 一键标注为测试case
- Cron定期跑测评
- 指标下降自动告警

---

## 🎯 优化方案（分层推进）

### Phase 1：核心功能（2周，P0）
**目标**：实现Web端可视化测评，解决"无法快速测评"

#### 后端（1周）
1. **数据库表**（P1设计已有，直接实现）
   ```bash
   # 4张表
   - eval_datasets
   - eval_cases  
   - eval_runs
   - eval_case_results
   ```

2. **API实现**（按06文档）
   ```
   POST   /v1/knowledge/evaluation/datasets          # 创建测评集
   POST   /v1/knowledge/evaluation/datasets/:id/import  # 导入JSONL
   GET    /v1/knowledge/evaluation/datasets          # 列表
   POST   /v1/knowledge/evaluation/runs              # 创建并执行
   GET    /v1/knowledge/evaluation/runs/:id          # 进度查询
   GET    /v1/knowledge/evaluation/runs/:id/results  # 逐条结果
   ```

3. **异步执行**
   - 创建run后`go func()`执行
   - 每10条更新一次Progress
   - 完成后写入Report

#### 前端（1周）
1. **测评集管理**
   - 列表卡片
   - 导入JSONL弹窗
   - 用例编辑抽屉

2. **测评任务**
   - 创建表单
   - 任务列表（含进度条）
   - 轮询更新状态

3. **单次报告**
   - 指标卡片
   - 配置快照展示
   - 逐条结果表（支持only_failed）

**交付标准**：
- PM可以在Web上导入测试集、运行测评、查看结果
- 不需要碰CLI
- 5分钟完成一次完整测评

### Phase 2：对比和闭环（1周，P1）
**目标**：支持配置调优迭代

1. **对比视图**
   ```
   GET /v1/knowledge/evaluation/runs/compare?ids=1,2,3
   ```
   - 指标delta（改善=蓝、退化=橙）
   - 回归定位（哪些case变差了）

2. **失败下钻**
   - 点击失败case展开
   - 显示期望 vs 实际命中
   - 高亮缺失文档

3. **诊断页闭环**
   ```
   POST /v1/knowledge/evaluation/datasets/:id/cases/from-hit
   ```
   - 诊断页新增"保存为测评用例"按钮
   - 把当前查询+命中结果写入测评集

**交付标准**：
- 改配置 → 跑测评 → 对比结果 → 发现退化 → 下钻定位 → 形成闭环

### Phase 3：自动化（1周，P2）
**目标**：CI/CD集成

1. **阈值配置**
   ```json
   {
       "thresholds": {
           "recall_at_10": 0.8,
           "ndcg_at_10": 0.7,
           "no_answer_accuracy": 0.9
       }
   }
   ```
   - run完成后判断是否通过阈值
   - API返回`thresholds_passed: false`时HTTP 422

2. **CLI增强**
   ```bash
   # CLI跑测评，写入Web
   ./eval-knowledge \
     --dataset-id 1 \
     --config config.json \
     --web-report  # 写入eval_runs表
   ```

3. **CI脚本**
   ```yaml
   # .github/workflows/eval.yml
   - name: Run KB Evaluation
     run: |
       ./eval-knowledge --dataset-id 1 --web-report
       # 失败时自动fail CI
   ```

**交付标准**：
- 配置改动触发CI
- 测评自动运行
- 低于阈值自动fail
- 结果可在Web查看

### Phase 4：高级特性（按需，P3）

1. **合成数据生成**
   ```
   POST /v1/knowledge/evaluation/datasets/:id/generate
   {
       "document_ids": [1, 2, 3],
       "count": 50,
       "types": ["simple", "reasoning", "multi_hop"]
   }
   ```

2. **LLM-as-judge指标**
   - Context Precision/Recall（RAGAS）
   - Faithfulness（需要reference answer）
   - 可开关（成本高）

3. **生产监控**
   - 从生产日志采样query
   - 定期回放测评
   - 指标下降告警

---

## 📝 实施清单

### 立即可做（无需改代码）

✅ **1. 准备第一个测评集**
```bash
# 收集20-50条真实badcase
# 手动标注relevant chunks
# 保存为JSONL
```

✅ **2. 跑一次baseline**
```bash
cd backend
go run cmd/eval-knowledge/main.go \
  --dataset docs/knowledge_eval.jsonl \
  --config config/default.yaml
```

✅ **3. 确定指标阈值**
```
基于baseline结果，设定最低标准：
- Recall@10 >= 0.75
- nDCG@10 >= 0.70
- no-answer准确率 >= 0.85
```

### 本周可完成（快速原型）

📋 **1. 临时Web界面**
```bash
# 用Artifact快速做一个单页面
# 功能：上传JSONL → 显示测评进度 → 展示结果
# 不需要完整后端，调用现有CLI即可
```

📋 **2. CI集成脚本**
```bash
# .github/workflows/kb-eval.yml
# 配置文件改动时自动跑测评
# 结果输出到GitHub Actions Summary
```

### 2周内完成（核心功能）

🚀 **Phase 1全部内容**（见上文）

---

## 🎨 技术选型建议

### 后端
- **数据库迁移**：用GORM AutoMigrate（已有先例）
- **异步执行**：goroutine + channel（不引入消息队列，YAGNI）
- **进度上报**：每10条更新一次Progress字段
- **取消机制**：context.WithCancel

### 前端
- **状态管理**：React hooks（已有模式）
- **轮询**：每3秒查询running状态
- **图表**：复用现有kb-*样式，不引入组件库
- **数据格式**：与后端JSON一一对应

### CI/CD
- **触发条件**：配置文件改动 + 手动触发
- **运行环境**：GitHub Actions + 本地Docker
- **失败策略**：低于阈值自动fail，但不阻塞合并（先告警）

---

## 📊 对比：我们 vs 主流框架

| 维度 | RAGAS | LangSmith | promptfoo | 我们（P1后） | 我们（P2后） | 我们（P3后） |
|------|-------|-----------|-----------|------------|------------|------------|
| 检索指标 | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| 生成指标 | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ |
| Web界面 | ❌ | ✅ | ✅ | ✅ | ✅ | ✅ |
| 测试集管理 | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| 配置快照 | ✅ | ✅ | ✅ | ✅ | ✅ | ✅ |
| 对比视图 | ✅ | ✅ | ✅ | ❌ | ✅ | ✅ |
| 阈值告警 | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ |
| CI集成 | ✅ | ✅ | ✅ | ❌ | ❌ | ✅ |
| 合成数据 | ✅ | ❌ | ❌ | ❌ | ❌ | ✅ |
| 生产监控 | ❌ | ✅ | ❌ | ❌ | ❌ | ✅ |
| 自托管 | ✅ | ❌ | ✅ | ✅ | ✅ | ✅ |

**结论**：P3完成后，我们的能力与主流框架持平，且**支持自托管**（LangSmith不支持）。

---

## 🚀 快速启动建议

### 方案A：立即可用（无需开发）
```bash
# 1. 准备测试集
cat > eval_dataset.jsonl <<EOF
{"query":"用户如何退款","relevant_chunk_keys":["12:3"],"notes":"核心流程"}
{"query":"最新优惠活动","expected_no_answer":true,"notes":"库外问题"}
EOF

# 2. 跑一次
go run cmd/eval-knowledge/main.go --dataset eval_dataset.jsonl

# 3. 分析结果
# Recall@10 < 0.8 → embedding模型问题
# MRR@10 < 0.5 → rerank问题
# no-answer准确率 < 0.9 → 阈值设置问题
```

### 方案B：临时Web原型（1天）
用Artifact做一个单页面：
- 上传JSONL
- 调用CLI（通过后端proxy）
- 实时显示进度
- 展示结果卡片

### 方案C：完整实施（2-3周）
按Phase 1-3推进。

---

## 💡 额外发现

### 1. RAGAS的Experiment装饰器很优雅
```python
@experiment
def eval_my_rag(query: str):
    return my_rag_pipeline(query)

# 自动记录输入输出、耗时、版本
```

**对Go的启示**：可以用Context携带experiment metadata
```go
ctx = context.WithValue(ctx, "experiment_id", runID)
// Retriever内自动记录trace
```

### 2. promptfoo的矩阵测评很实用
```yaml
providers:
  - bge-m3
  - openai-embedding-3
tests:
  - query: "用户退款"
    assert: recall >= 0.8
```
一次跑完所有配置组合，快速找最优。

**对我们的启示**：API支持batch run
```json
POST /v1/knowledge/evaluation/runs/batch
{
    "dataset_id": 1,
    "configs": [
        {"embedding": "bge-m3", "top_k": 5},
        {"embedding": "bge-m3", "top_k": 10},
        {"embedding": "openai", "top_k": 5}
    ]
}
```

### 3. TruLens的Triad指标很有启发
```
Context Relevance: 检索的文档是否相关
Groundedness: 答案是否基于检索的文档
Answer Relevance: 答案是否回答了问题
```
三个指标构成完整的RAG质量评估。

---

## 🎯 总结和建议

### 现状
- ✅ 指标引擎完善（符合BEIR/MTEB标准）
- ✅ 设计文档完备（06-kb-retrieval-evaluation.md）
- ❌ 90%功能未实现（无Web、无管理、无自动化）

### 核心问题
"无法快速测评"的根因是**缺少可视化和自动化**，不是指标或流程设计问题。

### 优化方向
1. **优先级1（本周）**：准备测试集 + 跑baseline + 临时原型
2. **优先级2（2周）**：完整Web界面 + 对比视图
3. **优先级3（1周）**：CI集成 + 阈值告警
4. **优先级4（按需）**：合成数据 + LLM-as-judge + 生产监控

### 相比主流框架的优势
- ✅ 检索指标更全面（nDCG@10, 文档级指标）
- ✅ 支持自托管（vs LangSmith）
- ✅ 多粒度标注（chunk/document/no-answer）
- ✅ 中文场景适配

### 建议的下一步
1. **今天**：准备第一个测试集（20条即可）
2. **本周**：用Artifact做临时Web原型
3. **下周**：实施Phase 1（核心功能）
4. **下下周**：实施Phase 2（对比闭环）

---

**参考资料**：
- [RAGAS官方文档](https://docs.ragas.io/)
- [LangSmith Evaluation Guide](https://docs.smith.langchain.com/evaluation)
- [promptfoo文档](https://www.promptfoo.dev/docs/)
- [DeepEval文档](https://docs.confident-ai.com/)
- [RAG Evaluation Best Practices 2024](https://www.confident-ai.com/blog/how-to-evaluate-rag-applications-in-ci-cd-pipelines-with-deepeval)
