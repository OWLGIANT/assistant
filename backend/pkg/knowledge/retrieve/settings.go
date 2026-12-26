package retrieve

import (
	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
)

// EnvRAGSettings 把 KNOWLEDGE_*/RERANK_* 环境变量映射为统一配置。
func EnvRAGSettings(cfg *config.Settings) UserRAGSettings {
	return UserRAGSettings{
		KnowledgeEnabled:             cfg.KnowledgeEnabled,
		TopK:                         cfg.KnowledgeTopK,
		CandidateK:                   cfg.KnowledgeCandidateK,
		HybridEnabled:                cfg.KnowledgeHybridEnabled,
		KeywordCandidateK:            cfg.KnowledgeKeywordCandidateK,
		KeywordMinCoverage:           cfg.KnowledgeKeywordMinCoverage,
		GraphEnabled:                 cfg.KnowledgeGraphEnabled,
		GraphCandidateK:              cfg.KnowledgeGraphCandidateK,
		GraphMinCoverage:             cfg.KnowledgeGraphMinCoverage,
		GraphLLMEnabled:              cfg.KnowledgeGraphLLMEnabled,
		GraphBatchChars:              cfg.KnowledgeGraphBatchChars,
		RRFK:                         cfg.KnowledgeRRFK,
		RerankEnabled:                cfg.KnowledgeRerankEnabled,
		RerankCandidateK:             cfg.KnowledgeRerankCandidateK,
		RerankBaseURL:                cfg.RerankBaseURL,
		RerankModel:                  cfg.RerankModel,
		RerankTimeout:                cfg.RerankTimeout,
		MinSimilarity:                cfg.KnowledgeMinSimilarity,
		VectorRecallMinSimilarity:    cfg.KnowledgeVectorRecallMinSim,
		VectorRecallThresholdEnabled: cfg.KnowledgeVectorRecallThresholdOn,
		RerankMinScore:               cfg.KnowledgeRerankMinScore,
		FinalTokenBudget:             cfg.KnowledgeFinalTokenBudget,
		PerDocumentChunkCap:          cfg.KnowledgePerDocumentChunkCap,
		AdaptiveRetrievalEnabled:     cfg.KnowledgeAdaptiveRetrievalEnabled,
		MaxUploadMB:                  cfg.KnowledgeMaxUploadMB,
		ParentChildEnabled:           cfg.KnowledgeParentChildEnabled,
		ParentFullDocChars:           cfg.KnowledgeParentFullDocChars,
		ParentSectionChars:           cfg.KnowledgeParentSectionChars,
		ParentWindowNeighbors:        cfg.KnowledgeParentWindowNeighbors,
		ParentMergeRatio:             cfg.KnowledgeParentMergeRatio,
		ContextTokenBudget:           cfg.KnowledgeContextTokenBudget,
	}
}

// ---------- 检索设置项单一来源 ----------
//
// 下面这张表是「JSON 键 ↔ 环境默认值 ↔ 用户已保存覆盖值」的唯一对应关系。
// 读取（GetRetrievalSettings / GetRAGSettings）与保存（允许键白名单）都由它派生，
// 新增设置项时只需改模型、配置映射和这张表，不要在任何调用点复制字段清单。

type ragField interface {
	key() string
	// envSnapshot 返回环境默认值。
	envSnapshot(s *UserRAGSettings) interface{}
	// userValue 返回用户已保存值；未设置（nil 指针）返回 (nil, false)。
	userValue(d *models.KnowledgeUserIngestDefaults) (interface{}, bool)
	// apply 把用户已保存值写回设置。
	apply(s *UserRAGSettings, v interface{})
}

type typedRAGField[T any] struct {
	name string
	env  func(*UserRAGSettings) T
	row  func(*models.KnowledgeUserIngestDefaults) *T
	set  func(*UserRAGSettings, T)
}

func (f typedRAGField[T]) key() string { return f.name }

func (f typedRAGField[T]) envSnapshot(s *UserRAGSettings) interface{} { return f.env(s) }

func (f typedRAGField[T]) userValue(d *models.KnowledgeUserIngestDefaults) (interface{}, bool) {
	if d == nil || f.row(d) == nil {
		return nil, false
	}
	return *f.row(d), true
}

func (f typedRAGField[T]) apply(s *UserRAGSettings, v interface{}) {
	if val, ok := v.(T); ok {
		f.set(s, val)
	}
}

func boolField(key string, env func(*UserRAGSettings) bool, row func(*models.KnowledgeUserIngestDefaults) *bool, set func(*UserRAGSettings, bool)) ragField {
	return typedRAGField[bool]{name: key, env: env, row: row, set: set}
}

func intField(key string, env func(*UserRAGSettings) int, row func(*models.KnowledgeUserIngestDefaults) *int, set func(*UserRAGSettings, int)) ragField {
	return typedRAGField[int]{name: key, env: env, row: row, set: set}
}

func floatField(key string, env func(*UserRAGSettings) float64, row func(*models.KnowledgeUserIngestDefaults) *float64, set func(*UserRAGSettings, float64)) ragField {
	return typedRAGField[float64]{name: key, env: env, row: row, set: set}
}

func strField(key string, env func(*UserRAGSettings) string, row func(*models.KnowledgeUserIngestDefaults) *string, set func(*UserRAGSettings, string)) ragField {
	return typedRAGField[string]{name: key, env: env, row: row, set: set}
}

// ragSettingFields 全部检索设置项。顺序即前端展示与快照键的稳定顺序。
func ragSettingFields() []ragField {
	return []ragField{
		boolField("knowledge_enabled",
			func(s *UserRAGSettings) bool { return s.KnowledgeEnabled },
			func(d *models.KnowledgeUserIngestDefaults) *bool { return d.KnowledgeEnabled },
			func(s *UserRAGSettings, v bool) { s.KnowledgeEnabled = v }),
		intField("top_k",
			func(s *UserRAGSettings) int { return s.TopK },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.TopK },
			func(s *UserRAGSettings, v int) { s.TopK = v }),
		intField("candidate_k",
			func(s *UserRAGSettings) int { return s.CandidateK },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.CandidateK },
			func(s *UserRAGSettings, v int) { s.CandidateK = v }),
		boolField("hybrid_enabled",
			func(s *UserRAGSettings) bool { return s.HybridEnabled },
			func(d *models.KnowledgeUserIngestDefaults) *bool { return d.HybridEnabled },
			func(s *UserRAGSettings, v bool) { s.HybridEnabled = v }),
		intField("keyword_candidate_k",
			func(s *UserRAGSettings) int { return s.KeywordCandidateK },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.KeywordCandidateK },
			func(s *UserRAGSettings, v int) { s.KeywordCandidateK = v }),
		floatField("keyword_min_coverage",
			func(s *UserRAGSettings) float64 { return s.KeywordMinCoverage },
			func(d *models.KnowledgeUserIngestDefaults) *float64 { return d.KeywordMinCoverage },
			func(s *UserRAGSettings, v float64) { s.KeywordMinCoverage = v }),
		boolField("graph_enabled",
			func(s *UserRAGSettings) bool { return s.GraphEnabled },
			func(d *models.KnowledgeUserIngestDefaults) *bool { return d.GraphEnabled },
			func(s *UserRAGSettings, v bool) { s.GraphEnabled = v }),
		intField("graph_candidate_k",
			func(s *UserRAGSettings) int { return s.GraphCandidateK },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.GraphCandidateK },
			func(s *UserRAGSettings, v int) { s.GraphCandidateK = v }),
		floatField("graph_min_coverage",
			func(s *UserRAGSettings) float64 { return s.GraphMinCoverage },
			func(d *models.KnowledgeUserIngestDefaults) *float64 { return d.GraphMinCoverage },
			func(s *UserRAGSettings, v float64) { s.GraphMinCoverage = v }),
		boolField("graph_llm_enabled",
			func(s *UserRAGSettings) bool { return s.GraphLLMEnabled },
			func(d *models.KnowledgeUserIngestDefaults) *bool { return d.GraphLLMEnabled },
			func(s *UserRAGSettings, v bool) { s.GraphLLMEnabled = v }),
		intField("graph_batch_chars",
			func(s *UserRAGSettings) int { return s.GraphBatchChars },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.GraphBatchChars },
			func(s *UserRAGSettings, v int) { s.GraphBatchChars = v }),
		intField("rrf_k",
			func(s *UserRAGSettings) int { return s.RRFK },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.RRFK },
			func(s *UserRAGSettings, v int) { s.RRFK = v }),
		boolField("rerank_enabled",
			func(s *UserRAGSettings) bool { return s.RerankEnabled },
			func(d *models.KnowledgeUserIngestDefaults) *bool { return d.RerankEnabled },
			func(s *UserRAGSettings, v bool) { s.RerankEnabled = v }),
		intField("rerank_candidate_k",
			func(s *UserRAGSettings) int { return s.RerankCandidateK },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.RerankCandidateK },
			func(s *UserRAGSettings, v int) { s.RerankCandidateK = v }),
		strField("rerank_base_url",
			func(s *UserRAGSettings) string { return s.RerankBaseURL },
			func(d *models.KnowledgeUserIngestDefaults) *string { return d.RerankBaseURL },
			func(s *UserRAGSettings, v string) { s.RerankBaseURL = v }),
		strField("rerank_model",
			func(s *UserRAGSettings) string { return s.RerankModel },
			func(d *models.KnowledgeUserIngestDefaults) *string { return d.RerankModel },
			func(s *UserRAGSettings, v string) { s.RerankModel = v }),
		floatField("rerank_timeout",
			func(s *UserRAGSettings) float64 { return s.RerankTimeout },
			func(d *models.KnowledgeUserIngestDefaults) *float64 { return d.RerankTimeout },
			func(s *UserRAGSettings, v float64) { s.RerankTimeout = v }),
		floatField("min_similarity",
			func(s *UserRAGSettings) float64 { return s.MinSimilarity },
			func(d *models.KnowledgeUserIngestDefaults) *float64 { return d.MinSimilarity },
			func(s *UserRAGSettings, v float64) { s.MinSimilarity = v }),
		floatField("vector_recall_min_similarity",
			func(s *UserRAGSettings) float64 { return s.VectorRecallMinSimilarity },
			func(d *models.KnowledgeUserIngestDefaults) *float64 { return d.VectorRecallMinSimilarity },
			func(s *UserRAGSettings, v float64) { s.VectorRecallMinSimilarity = v }),
		boolField("vector_recall_threshold_enabled",
			func(s *UserRAGSettings) bool { return s.VectorRecallThresholdEnabled },
			func(d *models.KnowledgeUserIngestDefaults) *bool { return d.VectorRecallThresholdEnabled },
			func(s *UserRAGSettings, v bool) { s.VectorRecallThresholdEnabled = v }),
		floatField("rerank_min_score",
			func(s *UserRAGSettings) float64 { return s.RerankMinScore },
			func(d *models.KnowledgeUserIngestDefaults) *float64 { return d.RerankMinScore },
			func(s *UserRAGSettings, v float64) { s.RerankMinScore = v }),
		intField("final_token_budget",
			func(s *UserRAGSettings) int { return s.FinalTokenBudget },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.FinalTokenBudget },
			func(s *UserRAGSettings, v int) { s.FinalTokenBudget = v }),
		intField("per_document_chunk_cap",
			func(s *UserRAGSettings) int { return s.PerDocumentChunkCap },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.PerDocumentChunkCap },
			func(s *UserRAGSettings, v int) { s.PerDocumentChunkCap = v }),
		boolField("adaptive_retrieval_enabled",
			func(s *UserRAGSettings) bool { return s.AdaptiveRetrievalEnabled },
			func(d *models.KnowledgeUserIngestDefaults) *bool { return d.AdaptiveRetrievalEnabled },
			func(s *UserRAGSettings, v bool) { s.AdaptiveRetrievalEnabled = v }),
		intField("max_upload_mb",
			func(s *UserRAGSettings) int { return s.MaxUploadMB },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.MaxUploadMB },
			func(s *UserRAGSettings, v int) { s.MaxUploadMB = v }),
		boolField("parent_child_enabled",
			func(s *UserRAGSettings) bool { return s.ParentChildEnabled },
			func(d *models.KnowledgeUserIngestDefaults) *bool { return d.ParentChildEnabled },
			func(s *UserRAGSettings, v bool) { s.ParentChildEnabled = v }),
		intField("parent_full_doc_chars",
			func(s *UserRAGSettings) int { return s.ParentFullDocChars },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.ParentFullDocChars },
			func(s *UserRAGSettings, v int) { s.ParentFullDocChars = v }),
		intField("parent_section_chars",
			func(s *UserRAGSettings) int { return s.ParentSectionChars },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.ParentSectionChars },
			func(s *UserRAGSettings, v int) { s.ParentSectionChars = v }),
		intField("parent_window_neighbors",
			func(s *UserRAGSettings) int { return s.ParentWindowNeighbors },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.ParentWindowNeighbors },
			func(s *UserRAGSettings, v int) { s.ParentWindowNeighbors = v }),
		floatField("parent_merge_ratio",
			func(s *UserRAGSettings) float64 { return s.ParentMergeRatio },
			func(d *models.KnowledgeUserIngestDefaults) *float64 { return d.ParentMergeRatio },
			func(s *UserRAGSettings, v float64) { s.ParentMergeRatio = v }),
		intField("context_token_budget",
			func(s *UserRAGSettings) int { return s.ContextTokenBudget },
			func(d *models.KnowledgeUserIngestDefaults) *int { return d.ContextTokenBudget },
			func(s *UserRAGSettings, v int) { s.ContextTokenBudget = v }),
	}
}

// ApplyUserSettings 用用户已保存的覆盖值合并环境默认值，得到生效配置。
func ApplyUserSettings(env UserRAGSettings, row *models.KnowledgeUserIngestDefaults) UserRAGSettings {
	for _, f := range ragSettingFields() {
		if v, ok := f.userValue(row); ok {
			f.apply(&env, v)
		}
	}
	return env
}

// SettingsSnapshot 生成对外（API）的设置快照：环境默认值打底、用户已保存值覆盖。
func SettingsSnapshot(env UserRAGSettings, row *models.KnowledgeUserIngestDefaults) map[string]interface{} {
	out := make(map[string]interface{}, len(ragSettingFields()))
	for _, f := range ragSettingFields() {
		out[f.key()] = f.envSnapshot(&env)
	}
	for _, f := range ragSettingFields() {
		if v, ok := f.userValue(row); ok {
			out[f.key()] = v
		}
	}
	return out
}

// SettingKeys 返回允许保存的全部设置键。
func SettingKeys() []string {
	keys := make([]string, 0, len(ragSettingFields()))
	for _, f := range ragSettingFields() {
		keys = append(keys, f.key())
	}
	return keys
}
