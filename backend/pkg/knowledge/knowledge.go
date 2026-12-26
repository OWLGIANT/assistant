/*
Package knowledge 知识库（RAG）的核心工具包

包职责：
提供知识库入库与检索共用的中立函数集，包括：
- 文本分词（tokenize.go）
- 复合词展开（compound.go）
- 查询覆盖率计算（coverage.go）
- BM25 相关性打分（bm25.go）
- 多通道排名融合（rrf.go）

设计原则：
1. 中立性：不依赖具体业务，可被多个模块调用（rag、store、services）
2. 纯函数：无副作用，输入确定则输出确定
3. 语言一致性：与 Python 侧的分词规则对齐（app/rag/keywords.py）

分词策略：
- 中文：二元词组（bigram）切分，平衡覆盖率与精度
- 英文/型号：保留整词，避免破坏语义
- 复合词：统一连接符为下划线，可选展开为子词

架构图：
┌─────────────────────────────────────────────────────────────┐
│                      knowledge 包结构                        │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  核心模块（本目录）:                                          │
│    tokenize.go      - 文本分词与标准化                       │
│    compound.go      - 复合词展开                             │
│    coverage.go      - 查询覆盖率计算                         │
│    bm25.go          - BM25 相关性打分                        │
│    rrf.go           - 多通道排名融合                         │
│                                                              │
│  子包 ingest/（入库）:                                       │
│    parse.go         - 文档解析（Markdown 清洗）             │
│    split_markdown.go - 文档切分（按章节和长度）              │
│    chunk_tokens.go  - 检索词生成（入库契约）                │
│    persist.go       - 数据转换（RAG → Store）               │
│                                                              │
│  子包 retrieve/（检索）:                                     │
│    retriever.go     - 检索主流程                             │
│    vector.go        - 向量检索通道                           │
│    context.go       - 上下文构建                             │
│    types.go         - 类型定义                               │
│    settings.go      - 配置管理                               │
│                                                              │
│  调用关系:                                                    │
│    services/       →  knowledge (分词、BM25、覆盖率)         │
│    store/          →  knowledge (分词契约)                   │
│    rag/            →  knowledge.ingest (入库流程)            │
│    handlers/       →  knowledge.retrieve (检索流程)          │
│                                                              │
└─────────────────────────────────────────────────────────────┘

与 Python 侧的对齐：
Go 侧（本包）                Python 侧
─────────────────────────────────────────────────────────────
TokenizeKeywordText()     ←→ app/rag/keywords.py::tokenize()
NormalizeEntity()         ←→ graph.normalize_entity()
BuildSearchTokenString()  ←→ 入库时的词法契约
*/
// Package knowledge 是知识库（RAG）入库与检索共用的中立根包：
// 词法切分、覆盖率、BM25、RRF 等纯函数集中在此，供 rag、store、services 调用。
// 中文按二元词组，英文和型号保留整词。对齐 Python app/rag/keywords.py 与 graph.normalize_entity。
package knowledge
