# 查询增强：Query Rewrite + HyDE

## 概述

在知识库检索测试（`TestRetrieval`）中，当启用 `use_llm_query_plan=true` 时，系统会通过**一次 LLM 请求**同时生成多种查询策略，提高检索召回率和准确性。

## 核心概念

### 1. Query Rewrite（查询重写）
**目的**：将口语化、模糊的用户问题转换为更精确的检索词

**示例**：
```
用户问："为什么我的网站这么慢？"
重写为："网站加载速度慢的原因"
```

**优势**：
- 消除口语化表达
- 补全省略的上下文
- 提取关键实体
- 擅长关键词匹配（BM25）

### 2. HyDE（Hypothetical Document Embeddings，假设答案检索）
**目的**：生成假设的答案段落，用答案风格的文本进行检索

**示例**：
```
用户问："为什么我的网站这么慢？"
假设答案："网站加载慢可能由以下原因造成：
1. 服务器响应时间过长
2. 图片和资源文件过大未压缩
3. 未启用浏览器缓存
4. JavaScript 阻塞渲染..."
```

**优势**：
- 生成文档风格的文本
- 语义相似度更高
- 擅长向量检索（Embedding）
- 匹配描述性段落

### 3. Multi-Query（多查询分解）
**目的**：将复杂问题分解为多个独立子查询

**示例**：
```
用户问："React vs Vue 哪个更好？"
子查询：
- "React 优势和特点"
- "Vue 优势和特点"
```

**优势**：
- 避免单一实体被淹没
- 多角度覆盖
- 提高对比型问题的召回

## 为什么互补？

| 策略 | 擅长场景 | 长度 | 风格 | 检索方式 |
|------|---------|------|------|---------|
| **原始查询** | 基线 | 短 | 问句 | BM25 + Vector |
| **Query Rewrite** | 标题、关键词 | 短（10-30字） | 查询词 | BM25 优势 |
| **HyDE** | 段落、描述 | 长（50-200字） | 答案段落 | Vector 优势 |
| **Multi-Query** | 多实体、对比 | 中等 | 子查询 | 多路召回 |

**实际效果**：
- 文档标题："Python asyncio 入门" → **Query Rewrite** ✅
- 文档段落："协程是一种并发编程模式..." → **HyDE** ✅
- 对比问题："A vs B" → **Multi-Query** ✅

## 技术实现

### 一次 LLM 请求同时获取

```json
{
  "intent": "fact",
  "analysis": "用户想了解Python异步编程",
  "rewritten_query": "Python asyncio 异步编程实现方法",
  "hypothetical_answer": "Python 通过 asyncio 库实现异步编程。使用 async def 定义协程函数，使用 await 等待异步操作完成，事件循环负责调度协程执行...",
  "entities": ["Python", "asyncio"],
  "aliases": ["async/await", "协程"],
  "subqueries": [
    "Python asyncio 使用方法",
    "Python 协程语法"
  ]
}
```

### 检索执行顺序

```
用户提问
  ↓
1. 原始查询检索（baseline）
  ↓
2. 重写查询检索（精确关键词）
  ↓
3. HyDE 假设答案检索（语义相似）
  ↓
4. 子查询检索（多角度）
  ↓
5. 交错合并（Interleaving Fusion）
  ↓
返回 Top-K 结果
```

### 去重机制

通过 `queryplan.NormalizeQuery()` 对所有查询进行归一化（小写 + 压缩空白），避免重复检索：

```go
seen := map[string]struct{}{queryplan.NormalizeQuery(originalQuery): {}}
if _, exists := seen[key]; !exists {
    // 执行检索
}
```

## API 使用

### 请求

```bash
POST /api/v1/knowledge/test-retrieval
{
  "query": "Python 如何实现异步？",
  "use_llm_query_plan": true,
  "top_k": 10
}
```

### 响应

```json
{
  "query_plan": {
    "enabled": true,
    "applied": true,
    "model": "gpt-4",
    "intent": "fact",
    "analysis": "用户想了解Python异步编程方法",
    "rewritten_query": "Python asyncio 异步编程实现方法",
    "hypothetical_answer": "Python 通过 asyncio 库实现异步编程...",
    "entities": ["Python", "asyncio"],
    "subqueries": ["Python asyncio 使用", "协程语法"],
    "latency_ms": 1200,
    "queries": [
      {
        "role": "original",
        "query": "Python 如何实现异步？",
        "status": "hits",
        "chunk_count": 8
      },
      {
        "role": "rewritten",
        "query": "Python asyncio 异步编程实现方法",
        "status": "hits",
        "chunk_count": 12
      },
      {
        "role": "hyde",
        "query": "Python 通过 asyncio 库实现异步编程...",
        "status": "hits",
        "chunk_count": 10
      },
      {
        "role": "subquery",
        "query": "Python asyncio 使用",
        "status": "hits",
        "chunk_count": 9
      }
    ]
  },
  "chunks": [...],
  "pipeline": {...}
}
```

## 性能考虑

### 延迟
- LLM 查询计划：~1-2 秒（一次请求）
- 检索执行：每个查询 ~100-300ms
- 总延迟：~2-3 秒（4-5 个查询并行）

### 成本
- 输入 Token：~200（prompt + 用户问题）
- 输出 Token：~300-500（JSON 响应）
- 总计：~500-700 tokens/次

### 优化建议
1. 超时设置：15 秒
2. 失败降级：回退到原始查询
3. 缓存：相同问题缓存 LLM 结果
4. 并行检索：所有查询并发执行

## 适用场景

| 场景 | 是否推荐 | 原因 |
|------|---------|------|
| 对比型问题 | ✅ 强烈推荐 | Multi-Query 避免实体被淹没 |
| 复杂多实体 | ✅ 推荐 | 多角度召回 |
| 口语化问题 | ✅ 推荐 | Query Rewrite 效果显著 |
| 简单精确查询 | ⚠️ 可选 | 增益不大，增加延迟 |
| 实时聊天 | ⚠️ 谨慎 | 2-3秒延迟，用户可能不耐烦 |
| 离线评测 | ✅ 强烈推荐 | 追求最高召回率 |

## 配置开关

```bash
# 环境变量（全局）
KNOWLEDGE_LLM_QUERY_PLAN_ENABLED=true

# API 请求（临时）
{
  "use_llm_query_plan": true
}
```

## 相关文件

纯逻辑（不访问数据库、不调用 LLM 客户端）：`pkg/knowledge/queryplan/`

| 文件 | 职责 |
|------|------|
| `types.go` | `RawPlan`（LLM 原始返回）、`Result`（输出）、`QueryResult`（单条查询结果） |
| `parse.go` | `ParseResponse()` 解析 LLM 响应 JSON，容忍代码块包裹 |
| `sanitize.go` | `Sanitize()` 清洗字段、子查询兜底；`NormalizeQuery()` 归一化去重 |
| `expand.go` | `Expand()` 按重写/HyDE/子查询顺序执行扩展检索并跳过重复查询 |
| `merge.go` | `MergeChunks()` 交错合并、`AggregatePipeline()` 管线统计聚合 |

Service 编排：`internal/services/knowledge_retrieval.go`

- `TestRetrieval()` - 检索测试入口（仅编排，约 13 行）
- `parseTestRetrievalParams()` - 请求参数解析
- `buildLLMQueryPlan()` - LLM 调用 + 回退处理
- `mergeTestOutcome()` - 基线与计划结果合并
- `buildTestResponse()` - 响应组装

Prompt：`llmQueryPlanPrompt` 常量（`knowledge_retrieval.go`）

## 参考资料

- [HyDE 论文](https://arxiv.org/abs/2212.10496) - Precise Zero-Shot Dense Retrieval without Relevance Labels
- [Query Rewrite 技术](https://www.pinecone.io/learn/query-rewriting/)
- [LlamaIndex Query Transformations](https://docs.llamaindex.ai/en/stable/module_guides/querying/node_postprocessors/node_postprocessors.html)

## 后续优化

1. **自适应策略**：根据问题类型自动选择策略组合
2. **A/B 测试**：评估各策略的召回率贡献
3. **缓存机制**：缓存 LLM 查询计划结果
4. **并行优化**：所有检索真正并发执行
5. **权重调整**：不同策略的结果给予不同权重

---

**更新日期**：2024-12-23  
**版本**：v1.0
