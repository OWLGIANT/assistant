package queryplan

import (
	"fmt"
	"strings"

	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
)

// MergeChunks 多路结果交错合并（round-robin）：每路查询的第 1 条依次入选，
// 再轮到第 2 条，以此类推；同一文档同一片段只保留首次出现，超出 limit 即停止。
func MergeChunks(queries []QueryResult, limit int) []retrieve.RetrievedChunk {
	maxLength := 0
	for _, query := range queries {
		if query.retrieval != nil && len(query.retrieval.Chunks) > maxLength {
			maxLength = len(query.retrieval.Chunks)
		}
	}
	merged := make([]retrieve.RetrievedChunk, 0)
	seen := make(map[string]struct{})
	for position := 0; position < maxLength; position++ {
		for _, query := range queries {
			if query.retrieval == nil || position >= len(query.retrieval.Chunks) {
				continue
			}
			chunk := query.retrieval.Chunks[position]
			key := chunkKey(chunk)
			if _, exists := seen[key]; exists {
				continue
			}
			seen[key] = struct{}{}
			merged = append(merged, chunk)
			if limit > 0 && len(merged) >= limit {
				return merged
			}
		}
	}
	return merged
}

// AggregatePipeline 聚合多路查询的管线统计：候选数累加，重排状态取并集，错误去重合并。
func AggregatePipeline(queries []QueryResult) retrieve.PipelineStats {
	aggregate := retrieve.PipelineStats{}
	rerankErrors := make([]string, 0)
	seenErrors := make(map[string]struct{})
	adaptiveQueries := make([]string, 0)
	seenAdaptive := make(map[string]struct{})
	for _, query := range queries {
		stats := query.Pipeline
		for _, adaptiveQuery := range stats.AdaptiveQueries {
			if adaptiveQuery == "" {
				continue
			}
			if _, exists := seenAdaptive[adaptiveQuery]; exists {
				continue
			}
			seenAdaptive[adaptiveQuery] = struct{}{}
			adaptiveQueries = append(adaptiveQueries, adaptiveQuery)
		}
		aggregate.VectorCandidates += stats.VectorCandidates
		aggregate.KeywordCandidates += stats.KeywordCandidates
		aggregate.GraphCandidates += stats.GraphCandidates
		aggregate.FusedCandidates += stats.FusedCandidates
		aggregate.RerankCandidates += stats.RerankCandidates
		aggregate.RerankEnabled = aggregate.RerankEnabled || stats.RerankEnabled
		aggregate.RerankApplied = aggregate.RerankApplied || stats.RerankApplied
		if aggregate.RerankModel == "" {
			aggregate.RerankModel = stats.RerankModel
		}
		if stats.RerankError != "" {
			if _, exists := seenErrors[stats.RerankError]; !exists {
				seenErrors[stats.RerankError] = struct{}{}
				rerankErrors = append(rerankErrors, stats.RerankError)
			}
		}
	}
	aggregate.RerankError = strings.Join(rerankErrors, "；")
	aggregate.AdaptiveQueries = adaptiveQueries
	return aggregate
}

// chunkKey 片段唯一键：同一文档的同一片段视为重复。
func chunkKey(chunk retrieve.RetrievedChunk) string {
	return fmt.Sprintf("%d:%d", chunk.DocumentID, chunk.ChunkIndex)
}
