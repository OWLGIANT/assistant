/*
文件职责：persist.go - 数据转换辅助工具（胶水代码）
用途：对齐片段和向量，转换为 Store 层可写入的格式

⚠️ 重要说明：这不是核心处理步骤！

核心处理步骤：
  1. parse.go - 文档解析
  2. split_markdown.go - 文档切分
  3. 【外部向量服务】- 向量化
  4. chunk_tokens.go - 检索词生成

本文件作用：
  - 把上述步骤的输出对齐、组装、转换
  - 类比：厨师做好菜（核心步骤），服务员装盘送菜（本文件）

流程图：
┌─────────────────────────────────────────────────────────────┐
│                  persist.go 数据转换流程                     │
├─────────────────────────────────────────────────────────────┤
│                                                              │
│  输入（来自核心处理步骤）:                                    │
│    docTitle  = "X100 Pro"                                   │
│    sections  = [                                            │
│      {Section: "规格", Content: "专业相机"},                │
│      {Section: "功能", Content: "4K录像"},                  │
│    ]  ← 来自 split_markdown.go                             │
│                                                              │
│    vectors   = [                                            │
│      [0.1, 0.2, ...],  // 第 0 个片段的向量               │
│      [0.3, 0.4, ...],  // 第 1 个片段的向量               │
│    ]  ← 来自外部向量服务                                    │
│                                                              │
│  ┌────────────────────────────────────────────────────┐    │
│  │ BuildChunkInputs 做的事情                          │
│  │                                                     │    │
│  │ 任务 1: 对齐索引                                    │    │
│  │   - 确保 sections[i] 对应 vectors[i]              │    │
│  │   - 跳过向量缺失的片段                              │    │
│  │                                                     │    │
│  │ 任务 2: 调用分词                                    │    │
│  │   - 调用 chunk_tokens.go::BuildSearchTokens        │    │
│  │   - 生成 search_tokens 字段                        │    │
│  │                                                     │    │
│  │ 任务 3: 组装 Store 层格式                          │    │
│  │   - 转换为 store.NewKnowledgeChunk                 │    │
│  │   - 转换为 rag.ChunkForGraph                       │    │
│  └────────────────────────────────────────────────────┘    │
│                        ↓                                     │
│  输出（给 Store 层）:                                        │
│    chunks = [                                               │
│      store.NewKnowledgeChunk{                              │
│        ChunkIndex: 0,                                       │
│        Content: "专业相机",                                │
│        Embedding: pgvector(...),                           │
│        SearchTokens: "x100_pro 专业 相机",                 │
│      },                                                     │
│      ...                                                    │
│    ]                                                        │
│                                                              │
│    graphChunks = [...]                                     │
│                                                              │
└─────────────────────────────────────────────────────────────┘

为什么需要这个文件？

问题：
  - split_markdown.go 生成片段列表（ingest 层类型）
  - 外部服务生成向量列表（[][]float32）
  - Store 层需要 store.NewKnowledgeChunk 类型
  - 三者需要对齐、组装、类型转换

解决：
  - persist.go 就是做这个转换的
  - 它是"胶水代码"，连接不同层的数据结构

类比：
  - parse/split/chunk_tokens = 厨师（做菜）
  - persist = 服务员（装盘、送菜）
  - 厨师是核心，服务员是辅助

设计原则：
1. 层隔离：Ingest 层和 Store 层使用各自的类型定义
2. 数据完整性：只处理有完整向量的片段（避免部分失败）
3. 索引对齐：chunk 和 graphChunk 使用相同的原始片段索引
*/
package ingest

import (
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/rag"
	"github.com/pgvector/pgvector-go"
)

// ========== 核心函数 ==========

// BuildChunkInputs 构建写入数据库的片段数据和图谱抽取数据
//
// 用途：将切分后的片段与其向量对齐，组装成可写入数据库的格式
//
// 处理规则：
//  1. 按索引对齐片段和向量（下标必须一致）
//  2. 跳过向量缺失或无效的片段（保证数据完整性）
//  3. 为有效片段生成检索词（调用 BuildSearchTokens）
//  4. 同时准备图谱抽取所需的最小数据
//
// 参数：
//   docTitle - 文档标题
//              示例: "X100 Pro 用户手册"
//   sections - 切分后的文档片段（由 SplitMarkdown 生成）
//              示例: [{Section: "规格", Content: "专业相机"}]
//   vectors  - 批量生成的向量（索引对应 sections）
//              示例: [[0.1, 0.2, ...], nil, [0.3, 0.4, ...]]
//              注意: nil 表示向量生成失败
//
// 返回：
//   chunks      - Store 层的片段数据（可直接写入 knowledge_chunks 表）
//   graphChunks - RAG 层的图谱抽取数据（传给图谱抽取服务）
//
// 示例：
//   输入:
//     docTitle = "X100 Pro"
//     sections = [
//       {Section: "规格", Content: "专业相机"},
//       {Section: "功能", Content: "4K录像"},
//     ]
//     vectors = [[0.1, 0.2], nil]  // 第 1 个向量生成失败
//
//   输出:
//     chunks = [
//       {ChunkIndex: 0, Content: "专业相机", Section: "规格", ...},
//       // 第 1 个片段被跳过（向量为 nil）
//     ]
//     graphChunks = [
//       {ChunkIndex: 0, Section: "规格", Content: "专业相机"},
//     ]
//
// 注意：
//   - chunks 和 graphChunks 的索引必须对齐
//   - 向量缺失的片段会被整体跳过（不会出现在任何输出中）
//   - 这保证了图谱关系和向量检索使用相同的片段集合
func BuildChunkInputs(docTitle string, sections []MarkdownSection, vectors [][]float32) ([]store.NewKnowledgeChunk, []rag.ChunkForGraph) {
	// ===== 步骤 1: 预分配空间 =====
	// 假设大部分片段都有向量，预分配避免频繁扩容
	chunks := make([]store.NewKnowledgeChunk, 0, len(sections))
	var graphChunks []rag.ChunkForGraph

	// ===== 步骤 2: 遍历所有片段 =====
	for i, sec := range sections {
		// 步骤 2.1: 检查向量是否存在
		// 条件 1: 索引越界（向量数量少于片段数量）
		if i >= len(vectors) {
			continue // 跳过此片段
		}

		// 条件 2: 向量为 nil（生成失败或被过滤）
		if vectors[i] == nil {
			continue // 跳过此片段
		}

		// ===== 步骤 3: 构建 Store 层数据 =====
		// 组装完整的片段数据，准备写入 knowledge_chunks 表
		chunks = append(chunks, store.NewKnowledgeChunk{
			ChunkIndex: i,                 // 原始片段索引（用于关联）
			Content:    sec.Content,       // 片段内容
			Section:    sec.Section,       // 章节路径
			Embedding:  pgvector.NewVector(vectors[i]), // 转换为 pgvector 格式
			SearchTokens: BuildSearchTokens(docTitle, sec.Section, sec.Content), // 生成检索词
		})

		// ===== 步骤 4: 构建图谱抽取数据 =====
		// 只需要最小信息（不需要向量和检索词）
		graphChunks = append(graphChunks, rag.ChunkForGraph{
			ChunkIndex: i,           // 原始片段索引（用于关联图谱关系）
			Section:    sec.Section, // 章节路径（上下文信息）
			Content:    sec.Content, // 片段内容（用于实体抽取）
		})
	}

	// ===== 步骤 5: 返回两份数据 =====
	// chunks: 写入向量数据库和全文检索索引
	// graphChunks: 传给图谱抽取服务
	return chunks, graphChunks
}

// ToStoreGraphRelations 将 RAG 层的图谱关系转换为 Store 层格式
//
// 用途：类型转换，适配不同层的数据结构定义
//
// 为什么需要转换？
//   - RAG 层定义业务逻辑（图谱抽取、关系推理）
//   - Store 层定义数据持久化（数据库表结构）
//   - 两者的类型定义独立，通过此函数桥接
//
// 参数：
//   relations - RAG 层的图谱关系列表
//               示例: [rag.GraphRelation{Source: "X100", Target: "相机", ...}]
//
// 返回：
//   Store 层的图谱关系列表，可直接写入 knowledge_graph_relations 表
//
// 示例：
//   输入:
//     relations = [
//       rag.GraphRelation{
//         ChunkIndex: 0,
//         Source:     "X100 Pro",
//         Target:     "相机",
//         Relation:   "是一种",
//       },
//     ]
//
//   输出:
//     storeRelations = [
//       store.GraphRelation{
//         ChunkIndex: 0,
//         Source:     "X100 Pro",
//         Target:     "相机",
//         Relation:   "是一种",
//       },
//     ]
//
// 注意：
//   - 只是类型转换，字段名和含义完全一致
//   - 未来如果两层结构分化，可在此处添加转换逻辑
func ToStoreGraphRelations(relations []rag.GraphRelation) []store.GraphRelation {
	// ===== 预分配空间 =====
	storeRelations := make([]store.GraphRelation, 0, len(relations))

	// ===== 逐个转换 =====
	for _, rel := range relations {
		// 逐字段复制（结构体字段名完全一致）
		storeRelations = append(storeRelations, store.GraphRelation{
			ChunkIndex: rel.ChunkIndex, // 片段索引
			Source:     rel.Source,     // 源实体
			Target:     rel.Target,     // 目标实体
			Relation:   rel.Relation,   // 关系类型
		})
	}

	// ===== 返回转换结果 =====
	return storeRelations
}
