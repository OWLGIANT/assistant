// Package retrieve 知识库检索主流程：问题向量化、多通道召回、RRF 融合、rerank 与回答约束。
// 由 pkg/rag/retrieval.go 按概念拆分搬迁；对齐 Python app/rag/__init__.py。
package retrieve

// RetrievalStatus 检索状态；只有 HITS 和 NO_MATCH 会改变主模型提示词。
type RetrievalStatus string

const (
	StatusDisabled RetrievalStatus = "disabled"
	StatusEmpty    RetrievalStatus = "empty"
	StatusError    RetrievalStatus = "error"
	StatusNoMatch  RetrievalStatus = "no_match"
	StatusHits     RetrievalStatus = "hits"
)

// RetrievedChunk 一条召回的知识片段。
type RetrievedChunk struct {
	Content           string   `json:"content"`
	Score             float64  `json:"score"`
	Source            string   `json:"source"`
	DocumentPath      string   `json:"document_path"`
	Section           string   `json:"section"`
	ChunkIndex        int      `json:"chunk_index"`
	DocumentID        int64    `json:"document_id"`
	DocumentTitle     string   `json:"document_title"`
	KnowledgeBaseID   int64    `json:"knowledge_base_id"`
	KnowledgeBaseName string   `json:"knowledge_base_name"`
	DomainType        string   `json:"domain_type"`
	GameVersion       string   `json:"game_version"`
	GamePlatform      string   `json:"game_platform"`
	PublishedAt       *string  `json:"published_at"`
	MedicalSource     string   `json:"medical_source"`
	MedicalReviewer   string   `json:"medical_reviewer"`
	MedicalReviewedAt *string  `json:"medical_reviewed_at"`
	RRFScore          float64  `json:"rrf_score"`
	RerankScore       *float64 `json:"rerank_score"`
	MatchType         string   `json:"match_type"`
	GraphScore        float64  `json:"graph_score"`
	RecallChannels    []string `json:"recall_channels"`
}

// PipelineStats 一次查询实际经过的召回、融合和精排阶段。
type PipelineStats struct {
	VectorCandidates  int    `json:"vector_candidates"`
	KeywordCandidates int    `json:"keyword_candidates"`
	GraphCandidates   int    `json:"graph_candidates"`
	FusedCandidates   int    `json:"fused_candidates"`
	RerankCandidates  int    `json:"rerank_candidates"`
	RerankEnabled     bool   `json:"rerank_enabled"`
	RerankApplied     bool   `json:"rerank_applied"`
	RerankModel       string `json:"rerank_model"`
	RerankError       string `json:"rerank_error"`
}

// KnowledgeRetrieval 完整检索结果。
type KnowledgeRetrieval struct {
	Status       RetrievalStatus
	Chunks       []RetrievedChunk
	Pipeline     PipelineStats
	BoundDomains []string
}

// UserRAGSettings 用户级检索策略（来自 knowledge_user_ingest_defaults 或环境默认值）。
type UserRAGSettings struct {
	KnowledgeEnabled   bool
	TopK               int
	CandidateK         int
	HybridEnabled      bool
	KeywordCandidateK  int
	KeywordMinCoverage float64
	GraphEnabled       bool
	GraphCandidateK    int
	GraphMinCoverage   float64
	GraphLLMEnabled    bool
	GraphBatchChars    int
	RRFK               int
	RerankEnabled      bool
	RerankCandidateK   int
	RerankBaseURL      string
	RerankModel        string
	RerankTimeout      float64
	MinSimilarity      float64
	MaxUploadMB        int
}
