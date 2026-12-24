package retrieve

import (
	"context"
	"log"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/llm"
)

// Retriever 检索器。
type Retriever struct {
	store     *store.Store
	embClient *llm.EmbeddingClient
	cfg       *config.Settings
}

// NewRetriever 创建检索器。
func NewRetriever(st *store.Store, cfg *config.Settings) *Retriever {
	return &Retriever{store: st, embClient: llm.NewEmbeddingClient(cfg), cfg: cfg}
}

// GetRetrievalSettings 读取用户级检索配置（未保存字段用环境默认值兜底）。
func (r *Retriever) GetRetrievalSettings(userID string) UserRAGSettings {
	values := EnvRAGSettings(r.cfg)
	row, err := r.store.GetUserIngestDefaults(userID)
	if err == nil && row != nil {
		if row.KnowledgeEnabled != nil {
			values.KnowledgeEnabled = *row.KnowledgeEnabled
		}
		if row.TopK != nil {
			values.TopK = *row.TopK
		}
		if row.CandidateK != nil {
			values.CandidateK = *row.CandidateK
		}
		if row.HybridEnabled != nil {
			values.HybridEnabled = *row.HybridEnabled
		}
		if row.KeywordCandidateK != nil {
			values.KeywordCandidateK = *row.KeywordCandidateK
		}
		if row.KeywordMinCoverage != nil {
			values.KeywordMinCoverage = *row.KeywordMinCoverage
		}
		if row.GraphEnabled != nil {
			values.GraphEnabled = *row.GraphEnabled
		}
		if row.GraphCandidateK != nil {
			values.GraphCandidateK = *row.GraphCandidateK
		}
		if row.GraphMinCoverage != nil {
			values.GraphMinCoverage = *row.GraphMinCoverage
		}
		if row.RerankEnabled != nil {
			values.RerankEnabled = *row.RerankEnabled
		}
		if row.RerankCandidateK != nil {
			values.RerankCandidateK = *row.RerankCandidateK
		}
		if row.RerankBaseURL != nil {
			values.RerankBaseURL = *row.RerankBaseURL
		}
		if row.RerankModel != nil {
			values.RerankModel = *row.RerankModel
		}
		if row.MinSimilarity != nil {
			values.MinSimilarity = *row.MinSimilarity
		}
	}
	return values
}

// RetrieveKnowledge 检索当前用户可见且已绑定的启用知识库；故障降级不阻断聊天。
func (r *Retriever) RetrieveKnowledge(ctx context.Context, query, userID string, knowledgeBaseIDs []int64) *KnowledgeRetrieval {
	if knowledgeBaseIDs != nil && len(knowledgeBaseIDs) == 0 {
		return &KnowledgeRetrieval{Status: StatusDisabled}
	}
	if strings.TrimSpace(query) == "" {
		return &KnowledgeRetrieval{Status: StatusDisabled}
	}
	if !r.embClient.IsConfigured() {
		return &KnowledgeRetrieval{Status: StatusDisabled}
	}
	if r.cfg == nil || !r.cfg.KnowledgeEnabled {
		return &KnowledgeRetrieval{Status: StatusDisabled}
	}
	userID = actorID(userID)

	var boundDomains []string
	scopeIDs := knowledgeBaseIDs
	if scopeIDs == nil {
		if bases, err := r.store.ListVisibleKnowledgeBases(userID); err == nil {
			scopeIDs = make([]int64, 0, len(bases))
			for _, b := range bases {
				scopeIDs = append(scopeIDs, b.ID)
			}
		}
	}
	if len(scopeIDs) > 0 {
		domainMap := r.store.MapKnowledgeBaseDomains(scopeIDs)
		seen := make(map[string]struct{})
		for _, id := range scopeIDs {
			d := domainMap[id]
			if d == "" {
				d = "general"
			}
			if _, dup := seen[d]; !dup {
				seen[d] = struct{}{}
				boundDomains = append(boundDomains, d)
			}
		}
	}

	settings := r.GetRetrievalSettings(userID)
	if !settings.KnowledgeEnabled {
		return &KnowledgeRetrieval{Status: StatusDisabled, BoundDomains: boundDomains}
	}

	embeddingModel := r.cfg.EmbeddingModel
	hasChunks, err := r.store.HasKnowledgeChunks(embeddingModel, userID, knowledgeBaseIDs)
	if err != nil || !hasChunks {
		return &KnowledgeRetrieval{Status: StatusEmpty, BoundDomains: boundDomains}
	}

	queryVector, err := r.embClient.Embed(ctx, query)
	if err != nil {
		log.Printf("知识库检索向量化失败，降级为普通聊天: %v", err)
		return &KnowledgeRetrieval{Status: StatusError, BoundDomains: boundDomains}
	}

	resultLimit := settings.TopK
	rerankCandidateK := settings.RerankCandidateK
	if resultLimit > rerankCandidateK {
		rerankCandidateK = resultLimit
	}
	result := r.store.HybridSearchKnowledgeChunks(
		toVector(queryVector), query, embeddingModel, userID, knowledgeBaseIDs,
		store.HybridOptions{
			TopK: rerankCandidateK, CandidateK: settings.CandidateK,
			MinSimilarity: settings.MinSimilarity,
			HybridEnabled: settings.HybridEnabled, KeywordCandidateK: settings.KeywordCandidateK,
			KeywordMinCoverage: settings.KeywordMinCoverage,
			GraphEnabled:       settings.GraphEnabled, GraphCandidateK: settings.GraphCandidateK,
			GraphMinCoverage: settings.GraphMinCoverage, RRFK: settings.RRFK,
		},
	)
	pipeline := PipelineStats{
		VectorCandidates:  result.ChannelCounts.Vector,
		KeywordCandidates: result.ChannelCounts.Keyword,
		GraphCandidates:   result.ChannelCounts.Graph,
		FusedCandidates:   result.FusedCount,
		RerankEnabled:     settings.RerankEnabled && settings.RerankModel != "",
		RerankModel:       settings.RerankModel,
	}
	rows := result.Rows
	if pipeline.RerankEnabled && len(rows) > 1 {
		rerankClient := llm.NewRerankClient(r.cfg)
		docs := make([]string, len(rows))
		for i, row := range rows {
			docs[i] = row.Section + "\n" + row.Content
		}
		ctxTimeout, cancel := context.WithTimeout(ctx, time.Duration(settings.RerankTimeout*float64(time.Second)))
		ranked, err := rerankClient.Rerank(ctxTimeout, query, docs, minInt(resultLimit, len(rows)))
		cancel()
		if err == nil {
			reranked := make([]store.KnowledgeChunkRecord, 0, len(ranked))
			for _, item := range ranked {
				if item.Index < len(rows) {
					row := rows[item.Index]
					score := item.Score
					row.RerankScore = &score
					reranked = append(reranked, row)
				}
			}
			rows = reranked
			pipeline.RerankCandidates = len(docs)
			pipeline.RerankApplied = true
		} else {
			pipeline.RerankCandidates = len(docs)
			pipeline.RerankError = truncateStr(err.Error(), 300)
		}
	} else if pipeline.RerankEnabled {
		pipeline.RerankCandidates = len(rows)
		pipeline.RerankError = "候选不足两条，无需重排"
	}
	if len(rows) > resultLimit {
		rows = rows[:resultLimit]
	}
	domainMap := r.store.MapKnowledgeBaseDomains(kbIDsFromRows(rows))
	chunks := make([]RetrievedChunk, 0, len(rows))
	for _, row := range rows {
		d := domainMap[row.KnowledgeBaseID]
		if d == "" {
			d = "general"
		}
		chunks = append(chunks, toChunk(row, d))
	}
	if len(chunks) > 0 {
		return &KnowledgeRetrieval{Status: StatusHits, Chunks: chunks, Pipeline: pipeline, BoundDomains: boundDomains}
	}
	return &KnowledgeRetrieval{Status: StatusNoMatch, Pipeline: pipeline, BoundDomains: boundDomains}
}

func actorID(userID string) string {
	if userID == "" {
		return "local"
	}
	return userID
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func truncateStr(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}
