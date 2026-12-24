package retrieve

import (
	"github.com/OWLGIANT/assistant/internal/config"
)

// EnvRAGSettings 把 KNOWLEDGE_*/RERANK_* 环境变量映射为统一配置。
func EnvRAGSettings(cfg *config.Settings) UserRAGSettings {
	return UserRAGSettings{
		KnowledgeEnabled:   cfg.KnowledgeEnabled,
		TopK:               cfg.KnowledgeTopK,
		CandidateK:         cfg.KnowledgeCandidateK,
		HybridEnabled:      cfg.KnowledgeHybridEnabled,
		KeywordCandidateK:  cfg.KnowledgeKeywordCandidateK,
		KeywordMinCoverage: cfg.KnowledgeKeywordMinCoverage,
		GraphEnabled:       cfg.KnowledgeGraphEnabled,
		GraphCandidateK:    cfg.KnowledgeGraphCandidateK,
		GraphMinCoverage:   cfg.KnowledgeGraphMinCoverage,
		GraphLLMEnabled:    cfg.KnowledgeGraphLLMEnabled,
		GraphBatchChars:    cfg.KnowledgeGraphBatchChars,
		RRFK:               cfg.KnowledgeRRFK,
		RerankEnabled:      cfg.KnowledgeRerankEnabled,
		RerankCandidateK:   cfg.KnowledgeRerankCandidateK,
		RerankBaseURL:      cfg.RerankBaseURL,
		RerankModel:        cfg.RerankModel,
		RerankTimeout:      cfg.RerankTimeout,
		MinSimilarity:      cfg.KnowledgeMinSimilarity,
		MaxUploadMB:        cfg.KnowledgeMaxUploadMB,
	}
}
