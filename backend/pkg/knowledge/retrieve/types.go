// Package retrieve 知识库检索主流程：问题向量化、多通道召回、RRF 融合、rerank 与回答约束。
// 由 pkg/rag/retrieval.go 按概念拆分搬迁；对齐 Python app/rag/__init__.py。
package retrieve

import "github.com/OWLGIANT/assistant/internal/store"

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
	// ContextMode 该命中片段所属上下文单元的扩展级别：document、section、window、chunk。
	ContextMode string `json:"context_mode,omitempty"`
}

// PipelineStats 一次查询实际经过的召回、融合和精排阶段。
type PipelineStats struct {
	VectorCandidates  int      `json:"vector_candidates"`
	KeywordCandidates int      `json:"keyword_candidates"`
	GraphCandidates   int      `json:"graph_candidates"`
	FusedCandidates   int      `json:"fused_candidates"`
	RerankCandidates  int      `json:"rerank_candidates"`
	RerankEnabled     bool     `json:"rerank_enabled"`
	RerankApplied     bool     `json:"rerank_applied"`
	RerankModel       string   `json:"rerank_model"`
	RerankError       string   `json:"rerank_error"`
	AdaptiveQueries   []string `json:"adaptive_queries,omitempty"`
}

// KnowledgeRetrieval 完整检索结果。
type KnowledgeRetrieval struct {
	Status            RetrievalStatus
	ErrorMessage      string
	Chunks            []RetrievedChunk
	Pipeline          PipelineStats
	HasKnowledgeScope bool
	Trace             *RetrievalTrace
	// ContextUnits 父子检索扩展后、真正送给模型的上下文；为空时直接使用 Chunks。
	ContextUnits []ContextUnit `json:"context_units,omitempty"`
}

// UserRAGSettings 用户级检索策略（来自 knowledge_user_ingest_defaults 或环境默认值）。
type UserRAGSettings struct {
	KnowledgeEnabled             bool    `json:"knowledge_enabled"`
	TopK                         int     `json:"top_k"`
	CandidateK                   int     `json:"candidate_k"`
	HybridEnabled                bool    `json:"hybrid_enabled"`
	KeywordCandidateK            int     `json:"keyword_candidate_k"`
	KeywordMinCoverage           float64 `json:"keyword_min_coverage"`
	GraphEnabled                 bool    `json:"graph_enabled"`
	GraphCandidateK              int     `json:"graph_candidate_k"`
	GraphMinCoverage             float64 `json:"graph_min_coverage"`
	GraphLLMEnabled              bool    `json:"graph_llm_enabled"`
	GraphBatchChars              int     `json:"graph_batch_chars"`
	RRFK                         int     `json:"rrf_k"`
	RerankEnabled                bool    `json:"rerank_enabled"`
	RerankCandidateK             int     `json:"rerank_candidate_k"`
	RerankBaseURL                string  `json:"rerank_base_url"`
	RerankModel                  string  `json:"rerank_model"`
	RerankTimeout                float64 `json:"rerank_timeout"`
	MinSimilarity                float64 `json:"min_similarity"`
	VectorRecallMinSimilarity    float64 `json:"vector_recall_min_similarity"`
	VectorRecallThresholdEnabled bool    `json:"vector_recall_threshold_enabled"`
	RerankMinScore               float64 `json:"rerank_min_score"`
	FinalTokenBudget             int     `json:"final_token_budget"`
	PerDocumentChunkCap          int     `json:"per_document_chunk_cap"`
	AdaptiveRetrievalEnabled     bool    `json:"adaptive_retrieval_enabled"`
	MaxUploadMB                  int     `json:"max_upload_mb"`
	// 父子检索（命中后扩展上下文）。
	ParentChildEnabled    bool    `json:"parent_child_enabled"`
	ParentFullDocChars    int     `json:"parent_full_doc_chars"`
	ParentSectionChars    int     `json:"parent_section_chars"`
	ParentWindowNeighbors int     `json:"parent_window_neighbors"`
	ParentMergeRatio      float64 `json:"parent_merge_ratio"`
	ContextTokenBudget    int     `json:"context_token_budget"`
}

// QueryProfile 查询分析结果，用于检索策略选择和上下文覆盖优化。
type QueryProfile struct {
	Intent          string   // 查询意图：comparison、factual、list、how-to 等
	Compare         bool     // 是否为对比型查询
	ExactTerms      []string // 需要精确覆盖的关键词（如型号、实体名）
	Entities        []string // 识别出的实体（产品、品牌、版本等）
	Identifiers     []string // 实体标识符（用于自适应检索）
	AdaptiveQueries []string // 为每个实体生成的自适应查询
}

// RetrievalTrace 检索过程的诊断追踪信息，JSON 结构与前端诊断面板对齐。
type RetrievalTrace struct {
	Query             string                  `json:"query"`
	QueryTokens       []string                `json:"query_tokens"`
	UniqueQueryTokens []string                `json:"unique_query_tokens"`
	EffectiveSettings UserRAGSettings         `json:"effective_settings"`
	Adaptive          *AdaptiveRetrievalTrace `json:"adaptive,omitempty"`
	Search            *store.SearchTrace      `json:"search,omitempty"`
	Rerank            *RerankTrace            `json:"rerank,omitempty"`
	Final             *FinalSelectionTrace    `json:"final,omitempty"`
	Parent            *ParentContextTrace     `json:"parent,omitempty"`
}

// ParentContextTrace 记录命中片段如何扩展为整篇、章节或窗口。
type ParentContextTrace struct {
	Enabled         bool                     `json:"enabled"`
	TokenBudget     int                      `json:"token_budget"`
	EstimatedTokens int                      `json:"estimated_tokens"`
	DocumentCount   int                      `json:"document_count"`
	Units           []ParentContextUnitTrace `json:"units"`
}

// ParentContextUnitTrace 单个上下文单元的扩展级别与来源分块。
type ParentContextUnitTrace struct {
	DocumentID      int64  `json:"document_id"`
	DocumentTitle   string `json:"document_title"`
	Mode            string `json:"mode"`
	Section         string `json:"section,omitempty"`
	Tokens          int    `json:"tokens"`
	ChunkCount      int    `json:"chunk_count"`
	HitChunkIndexes []int  `json:"hit_chunk_indexes"`
	ChunkIndexes    []int  `json:"chunk_indexes"`
}

// AdaptiveRetrievalTrace 记录对比型查询的确定性实体召回。
type AdaptiveRetrievalTrace struct {
	Enabled       bool     `json:"enabled"`
	Intent        string   `json:"intent"`
	Identifiers   []string `json:"identifiers"`
	Entities      []string `json:"entities"`
	ExactTerms    []string `json:"exact_terms"`
	Queries       []string `json:"queries"`
	ExtraSearches int      `json:"extra_searches"`
}

// RerankTrace 记录精排输入、返回顺序和上游错误。
type RerankTrace struct {
	Enabled        bool                `json:"enabled"`
	Applied        bool                `json:"applied"`
	Model          string              `json:"model"`
	CandidateCount int                 `json:"candidate_count"`
	TopN           int                 `json:"top_n"`
	Error          string              `json:"error,omitempty"`
	Results        []RerankTraceResult `json:"results"`
}

// RerankTraceResult 是精排结果中的候选快照。
type RerankTraceResult struct {
	Index         int     `json:"index"`
	Score         float64 `json:"score"`
	ChunkID       int64   `json:"chunk_id"`
	DocumentID    int64   `json:"document_id"`
	DocumentTitle string  `json:"document_title"`
	DocumentPath  string  `json:"document_path"`
	ChunkIndex    int     `json:"chunk_index"`
}

// FinalSelectionTrace 记录分数门、去重、Token 和文档配额后的最终选择。
type FinalSelectionTrace struct {
	Limit             int     `json:"limit"`
	CandidateCount    int     `json:"candidate_count"`
	ReturnedCount     int     `json:"returned_count"`
	ChunkIDs          []int64 `json:"chunk_ids"`
	TokenBudget       int     `json:"token_budget,omitempty"`
	EstimatedTokens   int     `json:"estimated_tokens,omitempty"`
	RerankMinScore    float64 `json:"rerank_min_score,omitempty"`
	PerDocumentCap    int     `json:"per_document_chunk_cap,omitempty"`
	FilteredByScore   int     `json:"filtered_by_score,omitempty"`
	DeduplicatedCount int     `json:"deduplicated_count,omitempty"`
	Strategy          string  `json:"strategy,omitempty"`
}

// RetrievalOverrides 临时覆盖检索参数，用于测试和调试。
type RetrievalOverrides struct {
	Settings       *UserRAGSettings `json:"-"`
	Subqueries     []string         `json:"-"`
	QueryVector    []float32        `json:"-"`
	TopK           int
	MinSimilarity  *float64
	RerankMinScore *float64
	IncludeTrace   bool
	MetadataFilter *MetadataFilter // 元数据预过滤条件
}
