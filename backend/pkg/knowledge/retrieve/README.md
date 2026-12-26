# Retrieve 包 - 知识库检索

## 📦 包职责

`retrieve` 包负责**用户查询的检索**：向量化查询、多通道召回、融合、重排、构建上下文。

**重要**：这个包**只处理用户查询**，不处理文档内容！

---

## 🔄 检索流程图

```
用户查询: "X100 Pro 相机怎么样"
    ↓
┌─────────────────────────────────────────┐
│  1. retriever.go - 检索主流程（核心）    │
│     - 读取用户配置                       │
│     - 查询向量化                         │
│     - 多通道召回                         │
│     - RRF 融合                          │
│     - Rerank 重排                       │
└─────────────────────────────────────────┘
    ↓
┌─────────────────────────────────────────┐
│  召回结果: []RetrievedChunk             │
│    [                                    │
│      {Content: "...", Score: 0.95},    │
│      {Content: "...", Score: 0.87},    │
│    ]                                    │
└─────────────────────────────────────────┘
    ↓
┌─────────────────────────────────────────┐
│  2. context.go - 构建 LLM 上下文         │
│     - 格式化片段                         │
│     - 添加领域约束                       │
│     - 生成系统提示词                     │
└─────────────────────────────────────────┘
    ↓
┌─────────────────────────────────────────┐
│  系统上下文                              │
│    【已绑定知识库检索结果】             │
│    [1] 来源：【知识库】《X100 Pro》     │
│    专业相机...                          │
└─────────────────────────────────────────┘
    ↓
返回给 LLM
```

---

## 📂 文件说明

### 核心文件（2个）

#### 1. `retriever.go` - 检索主流程（354 行）⭐
**职责**：协调整个检索流程

**核心函数**：
- `RetrieveKnowledge(ctx, query, userID, knowledgeBaseIDs)`

**处理流程**：
```
1. 读取用户配置（settings）
2. 向量化查询（embedding）
3. 多通道召回（Store 层）
   - 向量检索
   - 关键词检索（BM25 + Coverage）
   - 图谱检索
4. RRF 融合
5. Rerank 重排（可选）
6. 返回 KnowledgeRetrieval
```

**状态处理**：
- `disabled` - 检索功能关闭
- `empty` - 用户没有文档
- `error` - 检索失败（降级）
- `no_match` - 执行了但无匹配
- `hits` - 成功检索到片段 ✓

---

#### 2. `context.go` - LLM 上下文构建（114 行）⭐
**职责**：将检索结果格式化为 LLM 系统提示词

**核心函数**：
- `ToSystemContext(retrieval) string`

**处理逻辑**：
- **命中时**：格式化片段 + 领域规则
- **未命中时**：领域约束（不得编造）
- **失败时**：降级为空（不影响对话）

**输出示例**：
```
【已绑定知识库检索结果】
以下资料是回答其所属领域事实问题的依据。
[1] 来源：【产品库】《X100 Pro》> 技术规格
专业相机，支持 4K 录像...
```

---

### 类型定义（1个）

#### 3. `types.go` - 类型定义（338 行）
**职责**：定义所有数据结构

**核心类型**：
- `RetrievalStatus` - 检索状态枚举
- `RetrievedChunk` - 召回的片段
- `PipelineStats` - 检索统计
- `KnowledgeRetrieval` - 完整检索结果
- `UserRAGSettings` - 用户配置

**作用**：
- 类型定义和注释
- 不包含业务逻辑

---

### 辅助工具（3个）

#### 4. `settings.go` - 配置读取（30 行）
**职责**：从环境变量读取默认配置

**核心函数**：
- `EnvRAGSettings(cfg) UserRAGSettings`

**作用**：
- 简单的字段映射
- 配置兜底（用户未设置时的默认值）

---

#### 5. `record.go` - 记录转换（62 行）
**职责**：Store 层记录 → Retrieve 层片段

**核心函数**：
- `toChunk(row, domainType) RetrievedChunk`
- `kbIDsFromRows(rows) []int64`

**作用**：
- 格式化来源字符串（【知识库】《文档》> 章节）
- 类型转换
- 数据提取

---

#### 6. `vector.go` - 向量转换（8 行）
**职责**：float32 切片 → pgvector 向量

**核心函数**：
- `toVector(v []float32) pgvector.Vector`

**作用**：
- 简单的类型转换工具
- 1 行代码的封装

---

## 🎯 文件分类

### 核心业务逻辑（2个）
```
retriever.go  - 检索主流程（354 行）
context.go    - 上下文构建（114 行）
```
这两个文件包含核心业务逻辑，是检索的"大脑"。

### 类型定义（1个）
```
types.go      - 数据结构定义（338 行）
```
只定义类型，不包含逻辑。

### 辅助工具（3个）
```
settings.go   - 配置映射（30 行）
record.go     - 记录转换（62 行）
vector.go     - 向量转换（8 行）
```
简单的工具函数，服务于核心逻辑。

---

## 📊 对比：核心 vs 辅助

| 文件 | 类型 | 行数 | 职责 | 复杂度 |
|------|------|------|------|--------|
| `retriever.go` | **核心** | 354 | 检索主流程 | ⭐⭐⭐⭐⭐ |
| `context.go` | **核心** | 114 | 上下文构建 | ⭐⭐⭐⭐ |
| `types.go` | 定义 | 338 | 类型定义 | ⭐ |
| `settings.go` | 辅助 | 30 | 配置映射 | ⭐ |
| `record.go` | 辅助 | 62 | 记录转换 | ⭐⭐ |
| `vector.go` | 辅助 | 8 | 向量转换 | ⭐ |

---

## 🔄 完整数据流

```
用户查询
    ↓
retriever.go::RetrieveKnowledge
    ├─ settings.go::EnvRAGSettings          读取配置
    ├─ 【向量化服务】                        查询向量化
    ├─ 【Store 层】                         多通道召回
    │   ├─ 向量检索
    │   ├─ 关键词检索（使用 bm25.go、coverage.go）
    │   └─ 图谱检索
    ├─ 【RRF 融合】（使用 rrf.go）
    ├─ 【Rerank】（可选）
    └─ record.go::toChunk                   转换结果
    ↓
KnowledgeRetrieval
    ├─ Status: hits
    ├─ Chunks: []RetrievedChunk
    ├─ Pipeline: PipelineStats
    └─ BoundDomains: []string
    ↓
context.go::ToSystemContext
    ├─ domainInstructions                   领域规则
    ├─ documentScope                        适用范围
    └─ 格式化片段
    ↓
系统上下文字符串
    ↓
注入 LLM 提示词
```

---

## ⚠️ 文件混乱的原因

### 问题 1：文件职责不清晰
- ❌ `record.go` 名字看不出是做转换的
- ❌ `vector.go` 只有 1 个函数，可以合并
- ❌ `settings.go` 功能简单，可以放在 retriever.go

### 问题 2：没有总览文档
- ❌ 不知道哪些文件是核心
- ❌ 不知道数据流怎么走
- ❌ 不知道从哪里开始看

### 问题 3：注释不足
- ✅ `types.go` 已补充详细注释
- ⚠️ `retriever.go` 需要补充（最复杂）
- ⚠️ `context.go` 需要补充
- ⚠️ 其他文件可选

---

## 💡 优化建议

### 短期优化（不改代码）
✅ **创建 README.md**（本文件）
✅ **补充 retriever.go 注释**
✅ **补充 context.go 注释**

### 长期优化（重构代码）
⚠️ **合并小文件**
  - `vector.go` 合并到 `retriever.go`（只有 1 个函数）
  - `settings.go` 合并到 `retriever.go`（配置读取）

⚠️ **重命名文件**
  - `record.go` → `converter.go`（更清晰）

⚠️ **拆分大文件**
  - `retriever.go` 拆分为：
    - `retriever.go` - 主流程
    - `channels.go` - 多通道召回
    - `rerank.go` - 重排逻辑

---

## 🎓 学习路径

### 推荐阅读顺序

1. **本 README** - 建立全局认知
2. **types.go** - 理解数据结构
3. **retriever.go** - 理解检索流程
4. **context.go** - 理解上下文构建
5. 其他辅助文件（可选）

### 调试路径

```
用户报告：检索结果不准确
    ↓
1. 检查 retriever.go
   - 配置是否正确
   - 向量化是否成功
   - 多通道是否都执行
    ↓
2. 检查 Store 层
   - 数据库是否有数据
   - 索引是否正常
    ↓
3. 检查分词逻辑
   - tokenize.go
   - compound.go
    ↓
4. 检查融合逻辑
   - rrf.go
   - rerank 是否生效
```

---

## 📝 使用示例

```go
// 1. 创建检索器
retriever := retrieve.NewRetriever(store, cfg)

// 2. 执行检索
result := retriever.RetrieveKnowledge(
    ctx,
    "X100 Pro 相机怎么样",  // 用户查询
    "user123",              // 用户 ID
    []int64{1, 2},          // 知识库 ID 列表
)

// 3. 检查状态
if result.Status == retrieve.StatusHits {
    // 4. 构建上下文
    systemContext := retrieve.ToSystemContext(result)
    
    // 5. 注入 LLM
    messages = append(messages, Message{
        Role:    "system",
        Content: systemContext,
    })
}
```

---

## 🔗 相关模块

| 模块 | 职责 | 关系 |
|------|------|------|
| `knowledge` 根包 | 分词、BM25、RRF | 被 retrieve 调用 |
| `knowledge/ingest` | 文档入库 | 为 retrieve 准备数据 |
| `internal/store` | 数据库访问 | 被 retrieve 调用（召回） |
| `pkg/llm` | 向量化服务 | 被 retrieve 调用（向量化） |
| `pkg/rag` | 领域配置 | 被 retrieve 调用（领域规则） |

---

## 📊 性能指标

| 操作 | 耗时 | 瓶颈 |
|------|------|------|
| 查询向量化 | 50-200ms | 外部服务 |
| 向量检索 | 10-50ms | 数据库 |
| 关键词检索 | 5-20ms | 数据库 |
| 图谱检索 | 10-30ms | 数据库 |
| RRF 融合 | < 1ms | CPU |
| Rerank | 100-500ms | 外部服务 |
| **总耗时** | **200-800ms** | 外部服务 |

---

## ✅ 下一步

1. ✅ 阅读本 README
2. ⏳ 补充 `retriever.go` 详细注释
3. ⏳ 补充 `context.go` 详细注释
4. ⏳ 可选：重构文件结构

---

**维护者**：Backend Team  
**最后更新**：2024-12-23  
**文件数量**：2 核心 + 1 定义 + 3 辅助
