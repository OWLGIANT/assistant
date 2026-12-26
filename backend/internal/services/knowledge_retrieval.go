// 检索测试（TestRetrieval）编排：参数解析、查询计划执行、结果合并与响应组装。
// 纯逻辑（解析/清洗/去重/合并）在 pkg/knowledge/queryplan，本文件只做编排。
package services

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/pkg/knowledge/queryplan"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/prompt"
)

// ---------- 请求参数解析 ----------

// maxRetrieveTestTopK 限制检索测试单次可扩大的最终片段数，避免测试请求放大数据库和重排开销。
const maxRetrieveTestTopK = 50

// testRetrievalParams 检索测试请求的解析结果。
type testRetrievalParams struct {
	query              string
	actor              string
	knowledgeBaseIDs   []int64
	useLLMQueryPlan    bool
	effectiveTopK      int
	retrievalOverrides retrieve.RetrievalOverrides
}

// parseTestRetrievalParams 解析检索测试请求。
// 阈值类字段只作为本次请求覆盖，不会写入用户的正式 RAG 配置。
func (s *KnowledgeService) parseTestRetrievalParams(userID string, req map[string]interface{}) (*testRetrievalParams, error) {
	query, _ := req["query"].(string)
	if query == "" {
		return nil, errUnprocessable("query 不能为空")
	}
	topKOverride, hasTopKOverride, err := testTopKOverride(req)
	if err != nil {
		return nil, err
	}
	useLLMQueryPlan, err := testOptionalBool(req, "use_llm_query_plan")
	if err != nil {
		return nil, err
	}
	var knowledgeBaseIDs []int64
	if v, ok := req["knowledge_base_id"].(float64); ok {
		knowledgeBaseIDs = []int64{int64(v)}
	}
	minSimilarity, hasMinSimilarity, err := testFloatOverride(req, "min_similarity", 0, 1)
	if err != nil {
		return nil, err
	}
	rerankMinScore, hasRerankMinScore, err := testFloatOverride(req, "rerank_min_score", 0, 1)
	if err != nil {
		return nil, err
	}
	params := &testRetrievalParams{
		query:              query,
		actor:              ActorUserID(userID),
		knowledgeBaseIDs:   knowledgeBaseIDs,
		useLLMQueryPlan:    useLLMQueryPlan,
		effectiveTopK:      s.retriever.GetRetrievalSettings(ActorUserID(userID)).TopK,
		retrievalOverrides: retrieve.RetrievalOverrides{IncludeTrace: true},
	}
	if hasTopKOverride {
		params.effectiveTopK = topKOverride
		params.retrievalOverrides.TopK = topKOverride
	}
	if hasMinSimilarity {
		params.retrievalOverrides.MinSimilarity = &minSimilarity
	}
	if hasRerankMinScore {
		params.retrievalOverrides.RerankMinScore = &rerankMinScore
	}
	return params, nil
}

func intFromParams(params map[string]interface{}, key string, def int) int {
	if v, ok := params[key].(float64); ok {
		return int(v)
	}
	return def
}

// testTopKOverride 解析检索测试的临时 TopK；字段缺省或为 null 时沿用用户保存配置。
func testTopKOverride(req map[string]interface{}) (int, bool, error) {
	raw, exists := req["top_k"]
	if !exists || raw == nil {
		return 0, false, nil
	}
	value, ok := raw.(float64)
	if !ok || value < 1 || value > maxRetrieveTestTopK || value != float64(int(value)) {
		return 0, false, errUnprocessable("top_k 需为 1 到 50 的整数")
	}
	return int(value), true, nil
}

func testFloatOverride(req map[string]interface{}, key string, min, max float64) (float64, bool, error) {
	raw, exists := req[key]
	if !exists || raw == nil {
		return 0, false, nil
	}
	value, ok := raw.(float64)
	if !ok || value < min || value > max {
		return 0, false, errUnprocessable(fmt.Sprintf("%s 需为 %.2f 到 %.2f 之间的数值", key, min, max))
	}
	return value, true, nil
}

func testOptionalBool(req map[string]interface{}, key string) (bool, error) {
	raw, exists := req[key]
	if !exists || raw == nil {
		return false, nil
	}
	value, ok := raw.(bool)
	if !ok {
		return false, errUnprocessable(key + " 需为布尔值")
	}
	return value, nil
}

// ---------- 查询计划执行 ----------

// buildLLMQueryPlan 调用 LLM 生成查询计划；解析与清洗逻辑在 queryplan 包。
func (s *KnowledgeService) buildLLMQueryPlan(ctx context.Context, query string) *queryplan.Result {
	started := time.Now()
	result := queryplan.NewResult()
	defer func() {
		result.LatencyMS = time.Since(started).Milliseconds()
	}()

	client, err := llm.NewClient(s.cfg)
	if err != nil {
		result.Fallback("LLM 客户端不可用，已回退原查询：" + queryplan.TruncateError(err))
		return result
	}

	// 使用规范化的 Prompt 系统
	req := prompt.QueryPlanRequest{
		Query: query,
	}
	promptText := prompt.BuildQueryPlanPrompt(req)

	resp, err := client.Invoke(ctx, llm.Request{
		Messages:    []llm.Message{{Role: llm.RoleUser, Content: promptText}},
		Temperature: 0.0,
		MaxTokens:   900,
	})
	if err != nil {
		result.Fallback("LLM 查询计划调用失败，已回退原查询：" + queryplan.TruncateError(err))
		return result
	}
	result.Model = resp.Model

	// 解析和验证响应
	plan, parseErr := prompt.ParseQueryPlanResponse(resp.Content)
	if parseErr != nil {
		result.Fallback("LLM 查询计划解析失败，已回退原查询：" + queryplan.TruncateError(parseErr))
		return result
	}

	// 验证字段
	if validateErr := plan.Validate(); validateErr != nil {
		result.Fallback("LLM 查询计划验证失败，已回退原查询：" + queryplan.TruncateError(validateErr))
		return result
	}

	// 转换为 queryplan.Result 并应用计划
	sanitized := queryplan.Sanitize(queryplan.RawPlan{
		Intent:             plan.Intent,
		Analysis:           plan.Analysis,
		RewrittenQuery:     plan.RewrittenQuery,
		HypotheticalAnswer: plan.HypotheticalAnswer,
		Entities:           plan.Entities,
		Aliases:            plan.Aliases,
		Subqueries:         plan.Subqueries,
	})
	result.ApplyPlan(plan.Intent, strings.TrimSpace(plan.Analysis), sanitized)
	if !result.Applied {
		result.Fallback("LLM 未返回有效子查询，已回退原查询")
	}
	return result
}

// runQueryPlanExpansion 执行 LLM 查询计划：original 之外再按重写、HyDE、子查询逐路检索。
func (s *KnowledgeService) runQueryPlanExpansion(params *testRetrievalParams, baseline *retrieve.KnowledgeRetrieval) *queryplan.Result {
	planCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	plan := s.buildLLMQueryPlan(planCtx, params.query)
	cancel()
	plan.Queries = append(plan.Queries, queryplan.NewQueryResult(queryplan.RoleOriginal, params.query, baseline))
	queryplan.Expand(plan, params.query, func(query string) *retrieve.KnowledgeRetrieval {
		return s.retrieveForTest(params, query)
	})
	return plan
}

// retrieveForTest 按测试参数执行一次检索。
func (s *KnowledgeService) retrieveForTest(params *testRetrievalParams, query string) *retrieve.KnowledgeRetrieval {
	return s.retriever.RetrieveKnowledgeWithOverrides(context.Background(), query, params.actor, params.knowledgeBaseIDs, params.retrievalOverrides)
}

// ---------- 结果合并与响应组装 ----------

// testRetrievalOutcome 检索测试最终展示的结果。
type testRetrievalOutcome struct {
	status        string
	chunks        []retrieve.RetrievedChunk
	pipeline      retrieve.PipelineStats
	responseError string
}

// mergeTestOutcome 合并基线检索与查询计划结果。
// 计划生效时以多路交错合并为准；合并为空则回退展示第一条扩展查询的错误。
func mergeTestOutcome(baseline *retrieve.KnowledgeRetrieval, plan *queryplan.Result, topK int) testRetrievalOutcome {
	outcome := testRetrievalOutcome{
		status:        string(baseline.Status),
		chunks:        baseline.Chunks,
		pipeline:      baseline.Pipeline,
		responseError: baseline.ErrorMessage,
	}
	if plan == nil || !plan.Applied {
		return outcome
	}
	outcome.chunks = queryplan.MergeChunks(plan.Queries, topK)
	outcome.pipeline = queryplan.AggregatePipeline(plan.Queries)
	if len(outcome.chunks) > 0 {
		// 合并结果已有证据时，部分扩展查询的错误在每条查询轨迹中展示，避免顶部误报整体失败。
		outcome.status = string(retrieve.StatusHits)
		outcome.responseError = ""
		return outcome
	}
	if outcome.responseError == "" {
		for _, item := range plan.Queries {
			if item.Error != "" {
				outcome.responseError = item.Error
				break
			}
		}
	}
	return outcome
}

// buildTestResponse 组装检索测试响应；设置回显本次请求真正生效的配置。
func (s *KnowledgeService) buildTestResponse(params *testRetrievalParams, baseline *retrieve.KnowledgeRetrieval, outcome testRetrievalOutcome, plan *queryplan.Result) map[string]interface{} {
	effectiveSettings := retrieve.EnvRAGSettings(s.cfg)
	if baseline.Trace != nil {
		effectiveSettings = baseline.Trace.EffectiveSettings
	}
	var effectiveMinSimilarity interface{}
	if effectiveSettings.VectorRecallThresholdEnabled {
		effectiveMinSimilarity = effectiveSettings.VectorRecallMinSimilarity
	}
	chunks := s.expandTestContext(baseline, outcome.chunks, effectiveSettings)
	unitItems := make([]map[string]interface{}, 0, len(chunks))
	for _, unit := range chunks {
		unitItems = append(unitItems, map[string]interface{}{
			"document_id": unit.DocumentID, "document_title": unit.DocumentTitle,
			"mode": unit.Mode, "section": unit.Section, "tokens": unit.Tokens,
			"chunk_indexes": unit.ChunkIndexes, "hit_chunk_indexes": unit.HitChunkIndexes,
			"content": unit.Content,
		})
	}
	return map[string]interface{}{
		"status":                          outcome.status,
		"context_units":                   unitItems,
		"error":                           outcome.responseError,
		"query_embedding_model":           s.cfg.EmbeddingModel,
		"min_similarity":                  effectiveMinSimilarity,
		"vector_recall_min_similarity":    effectiveSettings.VectorRecallMinSimilarity,
		"vector_recall_threshold_enabled": effectiveSettings.VectorRecallThresholdEnabled,
		"rerank_min_score":                effectiveSettings.RerankMinScore,
		"final_token_budget":              effectiveSettings.FinalTokenBudget,
		"per_document_chunk_cap":          effectiveSettings.PerDocumentChunkCap,
		"adaptive_retrieval_enabled":      effectiveSettings.AdaptiveRetrievalEnabled,
		"top_k":                           params.effectiveTopK,
		"chunks":                          chunkResponseItems(outcome.chunks),
		"trace":                           baseline.Trace,
		"query_plan":                      plan,
		"pipeline":                        pipelineResponseItems(outcome.pipeline),
	}
}

// expandTestContext 扩展父子上下文；扩展轨迹挂回本次基线检索的 trace。
func (s *KnowledgeService) expandTestContext(baseline *retrieve.KnowledgeRetrieval, hitChunks []retrieve.RetrievedChunk, settings retrieve.UserRAGSettings) []retrieve.ContextUnit {
	units, parentTrace := s.retriever.ExpandParentContext(hitChunks, settings)
	if baseline.Trace != nil && parentTrace.Units != nil {
		baseline.Trace.Parent = parentTrace
	}
	return units
}

// TestRetrieval 在指定或全部可见知识库中测试召回。
func (s *KnowledgeService) TestRetrieval(userID string, req map[string]interface{}) (map[string]interface{}, error) {
	params, err := s.parseTestRetrievalParams(userID, req)
	if err != nil {
		return nil, err
	}
	baseline := s.retrieveForTest(params, params.query)
	var plan *queryplan.Result
	if params.useLLMQueryPlan {
		plan = s.runQueryPlanExpansion(params, baseline)
	}
	outcome := mergeTestOutcome(baseline, plan, params.effectiveTopK)
	return s.buildTestResponse(params, baseline, outcome, plan), nil
}

// ---------- 响应字段映射 ----------

func chunkResponseItems(chunks []retrieve.RetrievedChunk) []map[string]interface{} {
	items := make([]map[string]interface{}, 0, len(chunks))
	for _, chunk := range chunks {
		items = append(items, map[string]interface{}{
			"content": chunk.Content, "score": chunk.Score, "source": chunk.Source,
			"document_path": chunk.DocumentPath, "section": chunk.Section,
			"chunk_index": chunk.ChunkIndex, "document_id": chunk.DocumentID,
			"document_title": chunk.DocumentTitle, "knowledge_base_id": chunk.KnowledgeBaseID,
			"knowledge_base_name": chunk.KnowledgeBaseName, "domain_type": chunk.DomainType,
			"game_version": chunk.GameVersion, "game_platform": chunk.GamePlatform,
			"published_at": chunk.PublishedAt, "medical_source": chunk.MedicalSource,
			"medical_reviewer": chunk.MedicalReviewer, "medical_reviewed_at": chunk.MedicalReviewedAt,
			"rrf_score": chunk.RRFScore, "rerank_score": chunk.RerankScore,
			"match_type": chunk.MatchType, "graph_score": chunk.GraphScore,
			"recall_channels": chunk.RecallChannels, "context_mode": chunk.ContextMode,
		})
	}
	return items
}

func pipelineResponseItems(stats retrieve.PipelineStats) map[string]interface{} {
	return map[string]interface{}{
		"vector_candidates":  stats.VectorCandidates,
		"keyword_candidates": stats.KeywordCandidates,
		"graph_candidates":   stats.GraphCandidates,
		"fused_candidates":   stats.FusedCandidates,
		"rerank_candidates":  stats.RerankCandidates,
		"rerank_enabled":     stats.RerankEnabled,
		"rerank_applied":     stats.RerankApplied,
		"rerank_model":       stats.RerankModel,
		"rerank_error":       stats.RerankError,
		"adaptive_queries":   stats.AdaptiveQueries,
	}
}
