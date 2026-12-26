# Knowledge 包 - 知识库核心工具集

## 📦 包概述

`knowledge` 包是知识库（RAG）系统的核心工具包，提供入库与检索共用的中立函数集。

### 设计原则

1. **中立性**：不依赖具体业务，可被多个模块调用
2. **纯函数**：无副作用，输入确定则输出确定
3. **语言一致性**：与 Python 侧的分词规则对齐

---

## 📂 包结构

```
pkg/knowledge/
├── knowledge.go           # 包文档和说明
├── tokenize.go           # 文本分词与标准化
├── compound.go           # 复合词展开
├── coverage.go           # 查询覆盖率计算
├── bm25.go              # BM25 相关性打分
├── rrf.go               # 多通道排名融合
│
├── ingest/              # 入库子包（处理文档内容）
│   ├── README.md        # 入库流程详细说明 ⭐
│   ├── parse.go         # 【核心】文档解析
│   ├── split_markdown.go # 【核心】文档切分
│   ├── chunk_tokens.go  # 【核心】检索词生成（入库契约）
│   └── persist.go       # 【辅助】数据转换（胶水代码）
│
└── retrieve/            # 检索子包（处理用户查询）
    ├── README.md        # 检索流程详细说明 ⭐
    ├── retriever.go     # 【核心】检索主流程（354行）
    ├── context.go       # 【核心】上下文构建（114行）
    ├── types.go         # 【定义】类型定义（338行）
    ├── settings.go      # 【辅助】配置读取（30行）
    ├── record.go        # 【辅助】记录转换（62行）
    └── vector.go        # 【辅助】向量转换（8行）
```

---

## 🔄 数据流程图

### 入库流程（Ingest）

```
用户上传文档
    ↓
【1. parse.go】文档解析（核心）
    - 清洗 Markdown
    - 提取标题
    ↓
【2. split_markdown.go】文档切分（核心）
    - 按标题分节
    - 按长度切分
    - 添加重叠
    ↓
【外部向量服务】向量化（不在 ingest 包）
    - 调用 pkg/llm/embedding.go
    - 或外部 OpenAI/本地模型
    ↓
【3. chunk_tokens.go】检索词生成（核心）
    - 调用 tokenize.go::TokenizeKeywordText
    - 调用 compound.go::ExpandCompoundTokens
    - 生成 search_tokens 字符串
    ↓
【4. persist.go】数据转换（辅助工具）
    - 对齐片段和向量
    - 组装 Store 层数据
    ↓
写入数据库
    - knowledge_chunks（向量 + 检索词）
    - knowledge_graph_relations（图谱关系）
```

**关键点**：
- ✅ 处理的是**文档内容**（不是用户查询）
- ✅ 核心处理：`parse` → `split` → `chunk_tokens`
- ✅ `persist.go` 是胶水代码，不是核心步骤
- ⚠️ 向量化在外部服务，不在 ingest 包

### 检索流程（Retrieve）

```
用户查询："X100 Pro 相机怎么样"
    ↓
【1. retriever.go】检索主流程（核心）
    - 读取用户配置（settings）
    - 查询向量化（外部服务）
    ↓
【2. 多通道召回】（Store 层）
    - 向量检索：embedding 相似度
    - 关键词检索：BM25 + Coverage
    - 图谱检索：实体关系扩展
    ↓
【3. rrf.go】融合排名
    - 合并三个通道的结果
    ↓
【4. Rerank】精排（可选）
    - 外部模型重新排序
    ↓
【5. context.go】构建上下文（核心）
    - 格式化片段
    - 添加领域约束
    - 生成系统提示词
    ↓
返回给 LLM
```

**关键点**：
- ✅ 处理的是**用户查询**（不是文档内容）
- ✅ 核心处理：`retriever.go` → `context.go`
- ✅ 辅助工具：`settings/record/vector.go`（简单工具函数）
- ✅ 类型定义：`types.go`（数据结构）

---

## 📄 核心文件说明

### 1. tokenize.go - 文本分词

**职责**：将文本转换为可检索的词元（token）

**核心函数**：
- `TokenizeKeywordText(text string) []string`
  - 用途：生成全文检索关键词
  - 策略：Latin/数字词保留整词，中文按双字切分
  - 示例：`"X100-PRO 专业相机"` → `["x100_pro", "专业", "业相", "相机"]`

- `NormalizeEntity(value string) string`
  - 用途：标准化实体字符串（型号、标签等）
  - 示例：`" X100-PRO!! "` → `"x100_pro"`

**设计特点**：
- ✅ 保留重复词（BM25 需要词频）
- ✅ 统一连接符为下划线
- ✅ 中文双字分词（bigram）
- ⚠️ 机械规则，无语义理解

---

### 2. compound.go - 复合词展开

**职责**：将带下划线的复合词拆分为子词

**核心函数**：
- `ExpandCompoundTokens(tokens []string) []string`
  - 用途：解决部分匹配问题
  - 策略：保留原词，追加子词
  - 示例：`["x100_pro"]` → `["x100_pro", "x100", "pro"]`

- `BuildSearchTokenString(title, section, content string) string`
  - 用途：**入库契约函数**，所有入库数据的统一分词入口
  - 流程：合并文本 → 分词 → 展开 → 空格连接

**解决的问题**：
- 问题：用户搜 `"X100"` 无法匹配 `"x100_pro"`
- 方案：拆分后 `"x100"` 也存在，可以匹配

---

### 3. coverage.go - 查询覆盖率

**职责**：计算查询词在文档中的覆盖程度

**核心函数**：
- `QueryCoverage(queryTokens []string, documentTokens string) float64`
  - 公式：`覆盖率 = 命中词数 / 总查询词数`
  - 特性：Latin/数字词全部精确匹配时返回 1.0

**应用场景**：
- 粗排：快速过滤低覆盖率文档
- 精排：与 BM25、向量相似度组合

---

### 4. bm25.go - BM25 打分

**职责**：基于词频和逆文档频率计算相关性

**核心函数**：
- `BM25Scores(queryTokens []string, documentsTokens []string) []float64`
  - 算法：经典 BM25
  - 参数：k1=1.5, b=0.75
  - 特点：考虑词频、稀有性、长度归一化

**使用场景**：
- SQLite：内存计算 BM25
- PostgreSQL：使用 `ts_rank`（性能更好）

---

### 5. rrf.go - 排名融合

**职责**：融合多个检索通道的排名结果

**核心函数**：
- `ReciprocalRankFusion(rankings [][]int64, k int) map[int64]float64`
  - 公式：`RRF(d) = Σ 1 / (k + rank_i(d))`
  - 默认 k=60

**优势**：
- ✅ 不依赖原始得分（避免量纲不一致）
- ✅ 对异常值鲁棒
- ✅ 民主融合（每个通道平等投票）

---

### 6. ingest/split_markdown.go - 文档切分

**职责**：将长文档切分为适合向量化的片段

**核心函数**：
- `SplitMarkdown(text, headingLevel, chunkSize, chunkOverlap, minChunkChars) []MarkdownSection`
  - 策略：按标题分节 → 按长度聚合 → 添加重叠
  - 默认：700 字符/片段，100 字符重叠

**切分策略**：
1. 保持语义完整（按标题分节）
2. 控制片段长度（聚合段落）
3. 处理长段落（按句子切分）
4. 相邻重叠（避免边界信息丢失）
5. 过滤短片段（避免碎片化）

---

### 7. retrieve/retriever.go - 检索主流程

**职责**：协调多通道检索和重排

**核心函数**：
- `RetrieveKnowledge(ctx, query, userID, knowledgeBaseIDs)`
  - 流程：配置读取 → 向量化 → 多通道召回 → 融合 → 重排
  - 降级：失败不阻断聊天

**检索通道**：
1. **向量检索**：cosine 相似度
2. **关键词检索**：BM25 + Coverage
3. **图谱检索**：实体关系扩展

---

## 🔧 关键设计决策

### 1. 分词策略

**当前方案（机械规则）**：
- ✅ 性能好（< 1ms）
- ✅ 结果确定
- ❌ 无语义理解
- ❌ 无法应对新场景

**改进方向（大模型）**：
- ✅ 语义理解
- ✅ 动态适应
- ❌ 延迟高（100-500ms）
- ❌ 成本高

**建议**：
- 短期：查询侧用大模型，入库侧保持规则
- 长期：双侧都用大模型，缓存常见查询

---

### 2. 复合词展开

**问题**：
- `"state_of_the_art"` → `["state", "of", "the", "art"]` 破坏语义
- `"non_linear"` → `["non", "linear"]` 产生噪音

**权衡**：
- ✓ 提升召回率（部分匹配）
- ✗ 降低精确度（噪音增加）

**改进**：
- 引入实体识别（NER）
- 识别哪些复合词应该保持整体

---

### 3. 检索通道

**多通道设计**：
- 向量：语义相似（召回宽）
- 关键词：精确匹配（精度高）
- 图谱：关系扩展（深度挖掘）

**融合策略**：
- RRF：民主投票，鲁棒性好
- Rerank：精排，质量提升

---

## 📊 性能指标

| 操作 | 耗时 | 瓶颈 |
|------|------|------|
| 分词（TokenizeKeywordText） | < 1ms | CPU |
| 复合词展开（ExpandCompoundTokens） | < 1ms | CPU |
| BM25 计算（100 文档） | < 10ms | CPU |
| 向量检索（10k 文档） | < 50ms | 数据库 |
| Rerank（前 20 条） | 100-500ms | 外部服务 |

---

## 🧪 测试建议

### 单元测试重点

1. **分词正确性**
   - Latin/数字词保留整词
   - 中文双字切分
   - 停用词移除

2. **覆盖率计算**
   - 精确匹配加成
   - 边界情况（空查询、空文档）

3. **BM25 一致性**
   - 与标准实现对比
   - 长度归一化效果

4. **切分完整性**
   - 章节路径正确
   - 重叠内容准确
   - 边界不丢失信息

---

## 🔗 相关文档

- [后端 Swagger 使用说明](../../backend/docs/SWAGGER.md)
- [Store 层规范](.claude/rules/store.md)
- [Router 规范](.claude/rules/go-router.md)

---

## 🤝 与 Python 侧对齐

| Go 侧 | Python 侧 | 对齐状态 |
|-------|-----------|----------|
| `TokenizeKeywordText` | `app/rag/keywords.py::tokenize()` | ✅ 已对齐 |
| `NormalizeEntity` | `graph.normalize_entity()` | ✅ 已对齐 |
| `BuildSearchTokenString` | 入库词法契约 | ✅ 已对齐 |

---

**维护者**：Backend Team  
**最后更新**：2024-12-23
