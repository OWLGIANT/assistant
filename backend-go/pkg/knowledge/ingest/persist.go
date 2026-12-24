package ingest

import (
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/rag"
	"github.com/pgvector/pgvector-go"
)

// BuildChunkInputs 把切分片段与批量向量按下标对齐，组装成同事务替换所需的 chunk 行，
// 以及图谱抽取所需的最小片段。向量缺失或下标越位的片段整体跳过，
// 从而保证写入 chunk 与 graphChunk 使用同一个原始片段下标。
func BuildChunkInputs(docTitle string, sections []MarkdownSection, vectors [][]float32) ([]store.NewKnowledgeChunk, []rag.ChunkForGraph) {
	chunks := make([]store.NewKnowledgeChunk, 0, len(sections))
	var graphChunks []rag.ChunkForGraph
	for i, sec := range sections {
		if i >= len(vectors) || vectors[i] == nil {
			continue
		}
		chunks = append(chunks, store.NewKnowledgeChunk{
			ChunkIndex: i, Content: sec.Content, Section: sec.Section,
			Embedding: pgvector.NewVector(vectors[i]), SearchTokens: BuildSearchTokens(docTitle, sec.Section, sec.Content),
		})
		graphChunks = append(graphChunks, rag.ChunkForGraph{ChunkIndex: i, Section: sec.Section, Content: sec.Content})
	}
	return chunks, graphChunks
}

// ToStoreGraphRelations 把 rag 层图谱边逐字段转成 store 层待写入的边记录。
func ToStoreGraphRelations(relations []rag.GraphRelation) []store.GraphRelation {
	storeRelations := make([]store.GraphRelation, 0, len(relations))
	for _, rel := range relations {
		storeRelations = append(storeRelations, store.GraphRelation{
			ChunkIndex: rel.ChunkIndex, Source: rel.Source, Target: rel.Target, Relation: rel.Relation,
		})
	}
	return storeRelations
}
