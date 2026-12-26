# Ingest 包 - 文档入库处理

## 📦 包职责

`ingest` 包负责**文档入库**的核心处理流程：解析、切分、分词。

**重要**：这个包**只处理文档内容**，不处理用户查询！

---

## 🔄 入库流程图

```
用户上传文档
    ↓
┌─────────────────────────────────────────┐
│  1. parse.go - 文档解析                  │
│     输入: 原始 Markdown 文件             │
│     处理: 清洗格式、提取标题              │
│     输出: 规范化文本                      │
└─────────────────────────────────────────┘
    ↓
┌─────────────────────────────────────────┐
│  2. split_markdown.go - 文档切分         │
│     输入: 规范化文本                      │
│     处理: 按标题分节、按长度聚合          │
│     输出: []MarkdownSection（片段列表）  │
└─────────────────────────────────────────┘
    ↓
┌─────────────────────────────────────────┐
│  【外部向量服务】- 向量化                │
│     输入: 片段列表                        │
│     处理: 调用 OpenAI/本地模型            │
│     输出: [][]float32（向量列表）        │
│     位置: pkg/llm/embedding.go           │
└─────────────────────────────────────────┘
    ↓
┌─────────────────────────────────────────┐
│  3. chunk_tokens.go - 检索词生成         │
│     输入: 片段列表                        │
│     处理: 调用 tokenize + compound       │
│     输出: search_tokens 字符串           │
└─────────────────────────────────────────┘
    ↓
┌─────────────────────────────────────────┐
│  4. persist.go - 数据转换（辅助工具）    │
│     输入: 片段 + 向量                     │
│     处理: 对齐、组装 Store 层格式         │
│     输出: []store.NewKnowledgeChunk      │
└─────────────────────────────────────────┘
    ↓
写入数据库三个索引
  - embedding（向量检索）
  - search_tokens（BM25 检索）
  - graph_relations（图谱检索）
```

---

## 📂 文件说明

### 核心处理文件（3个）

#### 1. `parse.go` - 文档解析
**职责**：解析原始 Markdown 文件，输出规范化文本

**核心函数**：
- `ParseDocument(title, content) (docTitle, raw, cleaned)`

**处理内容**：
- 统一换行符（`\r\n` → `\n`）
- 清洗多余空行
- 提取一级标题

**输入示例**：
```markdown
# X100 Pro


专业相机
```

**输出示例**：
```
docTitle = "X100 Pro"
cleaned  = "# X100 Pro\n\n专业相机"
```

---

#### 2. `split_markdown.go` - 文档切分
**职责**：将长文档切分为适合向量化的片段

**核心函数**：
- `SplitMarkdown(text, headingLevel, chunkSize, chunkOverlap, minChunkChars) []MarkdownSection`

**切分策略**：
1. 按标题层级分节（保持语义完整）
2. 按段落聚合到目标长度（700 字符）
3. 长段落按句子切分
4. 相邻片段添加重叠（100 字符）

**输入示例**：
```markdown
# 产品
## 规格
专业相机，支持 4K 录像...

## 功能
智能对焦...
```

**输出示例**：
```go
[
  {Section: "产品 > 规格", Content: "专业相机，支持 4K 录像..."},
  {Section: "产品 > 功能", Content: "智能对焦..."},
]
```

---

#### 3. `chunk_tokens.go` - 检索词生成
**职责**：为每个片段生成用于 BM25 检索的关键词

**核心函数**：
- `BuildSearchTokens(title, section, content) string`

**处理流程**：
1. 合并标题 + 章节 + 内容
2. 调用 `knowledge.TokenizeKeywordText()` 分词
3. 调用 `knowledge.ExpandCompoundTokens()` 展开复合词
4. 空格连接成字符串

**输入示例**：
```
title   = "X100 Pro"
section = "产品规格"
content = "专业相机"
```

**输出示例**：
```
"x100_pro x100 pro 产品 品规 规格 专业 业相 相机"
```

**重要**：这是入库的**分词契约**，所有文档必须经过这里！

---

### 辅助工具文件（1个）

#### 4. `persist.go` - 数据转换
**职责**：胶水代码，对齐片段和向量，组装数据库写入格式

**核心函数**：
- `BuildChunkInputs(docTitle, sections, vectors) (chunks, graphChunks)`
- `ToStoreGraphRelations(relations) []store.GraphRelation`

**作用**：
- 对齐索引：确保片段和向量一一对应
- 类型转换：RAG 层 → Store 层
- 数据过滤：跳过向量缺失的片段

**为什么需要这个文件？**
- `ingest` 包生成片段列表
- 外部服务生成向量列表
- 两者需要对齐并转换成 Store 层格式
- `persist.go` 就是做这个转换的

**类比**：
- `parse/split/chunk_tokens` = 厨师（做菜）
- `persist` = 服务员（装盘、送菜）

---

## 🎯 核心 vs 辅助

### 核心处理（文档内容处理）
```
parse.go → split_markdown.go → chunk_tokens.go
   ↓              ↓                    ↓
  解析           切分                 分词
```

### 辅助工具（数据转换）
```
persist.go
   ↓
对齐 + 组装 + 类型转换
```

---

## ⚠️ 常见误解

### ❌ 误解 1：这个包处理用户查询
**正确**：这个包处理**文档内容**，用户查询在 `retrieve` 包

### ❌ 误解 2：向量化在这个包
**正确**：向量化在外部服务（`pkg/llm/embedding.go`）

### ❌ 误解 3：persist.go 是核心步骤
**正确**：persist.go 是辅助工具，不是文档处理步骤

---

## 📊 对比：入库 vs 检索

| 维度 | 入库（Ingest） | 检索（Retrieve） |
|------|---------------|-----------------|
| **处理对象** | 文档内容 | 用户查询 |
| **文件数量** | 4 个（3核心+1辅助） | 6 个 |
| **核心步骤** | 解析 → 切分 → 分词 | 向量化 → 召回 → 融合 |
| **频率** | 低频（上传时） | 高频（每次对话） |
| **输出** | 写入数据库 | 返回片段 |

---

## 🔧 文件职责总结

| 文件 | 类型 | 职责 | 是否核心 |
|------|------|------|---------|
| `parse.go` | 核心 | 解析 Markdown | ✅ 是 |
| `split_markdown.go` | 核心 | 切分文档 | ✅ 是 |
| `chunk_tokens.go` | 核心 | 生成检索词 | ✅ 是 |
| `persist.go` | 辅助 | 数据转换 | ❌ 否 |

---

## 📝 使用示例

```go
// 1. 解析文档
docTitle, raw, cleaned := ParseDocument("用户手册", fileContent)

// 2. 切分文档
sections := SplitMarkdown(cleaned, 2, 700, 100, 80)

// 3. 向量化（外部服务，不在这个包）
vectors := embeddingClient.BatchEmbed(sections)

// 4. 生成检索词
for _, sec := range sections {
    searchTokens := BuildSearchTokens(docTitle, sec.Section, sec.Content)
    // searchTokens 存入数据库的 search_tokens 字段
}

// 5. 对齐和转换（辅助工具）
chunks, graphChunks := BuildChunkInputs(docTitle, sections, vectors)

// 6. 写入数据库（不在这个包）
store.ReplaceKnowledgeChunks(docID, chunks)
```

---

## 🎓 学习建议

### 阅读顺序
1. `parse.go` - 最简单，理解文档清洗
2. `chunk_tokens.go` - 理解分词契约
3. `split_markdown.go` - 最复杂，理解切分策略
4. `persist.go` - 最后看，理解数据转换

### 调试技巧
1. 打印每个步骤的输出
2. 对比切分前后的文本
3. 检查向量和片段是否对齐
4. 验证 search_tokens 的正确性

---

**维护者**：Backend Team  
**最后更新**：2024-12-23  
**文件数量**：3 核心 + 1 辅助
