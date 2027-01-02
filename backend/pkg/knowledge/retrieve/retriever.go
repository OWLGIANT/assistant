package retrieve

import (
	"context"
	"log"
	"strings"
	"sync"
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
	env := EnvRAGSettings(r.cfg)
	row, err := r.store.GetUserIngestDefaults(userID)
	if err != nil || row == nil {
		return env
	}
	return ApplyUserSettings(env, row)
}

// RetrieveKnowledge 检索当前用户可见且已绑定的启用知识库；故障降级不阻断聊天。
func (r *Retriever) RetrieveKnowledge(ctx context.Context, query, userID string, knowledgeBaseIDs []int64) *KnowledgeRetrieval {
	return r.retrieveKnowledge(ctx, query, userID, knowledgeBaseIDs, RetrievalOverrides{})
}

// RetrieveKnowledgeWithOverrides 带临时参数覆盖和追踪的检索方法，用于测试和调试。
func (r *Retriever) RetrieveKnowledgeWithOverrides(ctx context.Context, query, userID string, knowledgeBaseIDs []int64, overrides RetrievalOverrides) *KnowledgeRetrieval {
	return r.retrieveKnowledge(ctx, query, userID, knowledgeBaseIDs, overrides)
}

// retrievalPrep 一次检索的预处理产物：生效配置、查询画像、管线统计与追踪。
type retrievalPrep struct {
	userID            string
	settings          UserRAGSettings
	profile           QueryProfile
	pipeline          PipelineStats
	trace             *RetrievalTrace
	hasKnowledgeScope bool
}

// retrieveKnowledge 检索主流程：前置校验 → 向量化 → 混合召回 → 重排 → 组装。
// 每个阶段独立成函数；阶段失败通过 *KnowledgeRetrieval 直接返回。
func (r *Retriever) retrieveKnowledge(ctx context.Context, query, userID string, knowledgeBaseIDs []int64, overrides RetrievalOverrides) *KnowledgeRetrieval {
	prep, failure := r.prepareRetrieval(query, userID, knowledgeBaseIDs, overrides)
	if failure != nil {
		return failure
	}
	if knowledgeBaseIDs == nil {
		ids, err := r.store.ListSearchableKnowledgeBaseIDs(prep.userID)
		if err != nil {
			return &KnowledgeRetrieval{Status: StatusError, ErrorMessage: "读取可检索知识库失败：" + truncateStr(err.Error(), 500)}
		}
		if len(ids) == 0 {
			return &KnowledgeRetrieval{Status: StatusEmpty, Pipeline: prep.pipeline, Trace: prep.trace}
		}
		knowledgeBaseIDs = ids
	}
	prep.hasKnowledgeScope = len(knowledgeBaseIDs) > 0
	queryVector := overrides.QueryVector
	if queryVector == nil {
		queryVector, failure = r.vectorizeQuery(ctx, query, prep, knowledgeBaseIDs)
	}
	if queryVector != nil && len(queryVector) == 0 {
		return &KnowledgeRetrieval{Status: StatusError}
	}
	if failure != nil {
		return failure
	}
	rows := r.searchHybrid(ctx, query, queryVector, knowledgeBaseIDs, overrides, prep)
	rows = r.rerankCandidates(ctx, query, rows, prep)
	return r.assembleResult(rows, prep)
}

// prepareRetrieval 校验前置条件、解析生效配置与追踪骨架。
// 返回非 nil 的 failure 时调用方直接透传。
func (r *Retriever) prepareRetrieval(query, userID string, knowledgeBaseIDs []int64, overrides RetrievalOverrides) (*retrievalPrep, *KnowledgeRetrieval) {
	if knowledgeBaseIDs != nil && len(knowledgeBaseIDs) == 0 {
		return nil, &KnowledgeRetrieval{Status: StatusDisabled}
	}
	if strings.TrimSpace(query) == "" {
		return nil, &KnowledgeRetrieval{Status: StatusDisabled}
	}
	if !r.embClient.IsConfigured() {
		return nil, &KnowledgeRetrieval{
			Status:       StatusDisabled,
			ErrorMessage: "Embedding 客户端未配置：请检查 EMBEDDING_BASE_URL、EMBEDDING_API_KEY 和 EMBEDDING_MODEL",
		}
	}
	if r.cfg == nil || !r.cfg.KnowledgeEnabled {
		return nil, &KnowledgeRetrieval{Status: StatusDisabled}
	}
	var settings UserRAGSettings
	if overrides.Settings != nil {
		settings = *overrides.Settings
	} else {
		settings = r.GetRetrievalSettings(actorID(userID))
	}
	settings = applyRetrievalOverrides(settings, overrides)
	if settings.RerankCandidateK < settings.TopK {
		settings.RerankCandidateK = settings.TopK
	}
	profile := AnalyzeQueryProfile(query)
	if len(overrides.Subqueries) > 0 && settings.AdaptiveRetrievalEnabled {
		profile.Identifiers = overrides.Subqueries
	}
	prep := &retrievalPrep{
		userID:   actorID(userID),
		settings: settings,
		profile:  profile,
		pipeline: PipelineStats{
			RerankEnabled: settings.RerankEnabled && strings.TrimSpace(settings.RerankModel) != "",
			RerankModel:   settings.RerankModel,
		},
	}
	prep.hasKnowledgeScope = len(knowledgeBaseIDs) > 0
	if overrides.IncludeTrace {
		prep.trace = newRetrievalTrace(query, settings, profile)
	}
	if !settings.KnowledgeEnabled {
		return nil, &KnowledgeRetrieval{
			Status: StatusDisabled, HasKnowledgeScope: prep.hasKnowledgeScope,
			Pipeline: prep.pipeline, Trace: prep.trace,
		}
	}
	return prep, nil
}

// vectorizeQuery 确认库内有片段后把查询向量化；失败时返回可直接透传的结果。
func (r *Retriever) vectorizeQuery(ctx context.Context, query string, prep *retrievalPrep, knowledgeBaseIDs []int64) ([]float32, *KnowledgeRetrieval) {
	hasChunks, err := r.store.HasKnowledgeChunks(r.cfg.EmbeddingModel, prep.userID, knowledgeBaseIDs)
	if err != nil {
		return nil, &KnowledgeRetrieval{
			Status: StatusError, ErrorMessage: "检查知识库片段失败：" + truncateStr(err.Error(), 500),
			HasKnowledgeScope: prep.hasKnowledgeScope, Pipeline: prep.pipeline, Trace: prep.trace,
		}
	}
	if !hasChunks {
		return nil, &KnowledgeRetrieval{
			Status: StatusEmpty, HasKnowledgeScope: prep.hasKnowledgeScope,
			Pipeline: prep.pipeline, Trace: prep.trace,
		}
	}
	queryVector, err := r.embClient.Embed(ctx, query)
	if err != nil {
		log.Printf("知识库检索向量化失败，降级为普通聊天: %v", err)
		return nil, &KnowledgeRetrieval{
			Status: StatusError, ErrorMessage: truncateStr(err.Error(), 600),
			HasKnowledgeScope: prep.hasKnowledgeScope, Pipeline: prep.pipeline, Trace: prep.trace,
		}
	}
	return queryVector, nil
}

// searchHybrid 主通道混合检索，并在比较型查询时按实体追加自适应召回。
func (r *Retriever) searchHybrid(ctx context.Context, query string, queryVector []float32, knowledgeBaseIDs []int64, overrides RetrievalOverrides, prep *retrievalPrep) []store.KnowledgeChunkRecord {
	if overrides.MetadataFilter == nil {
		overrides.MetadataFilter = &MetadataFilter{}
	}
	filter := *overrides.MetadataFilter
	if filter.AsOf == "" {
		filter.AsOf = time.Now().Format("2006-01-02")
	}
	overrides.MetadataFilter = &filter
	opts := hybridOptions(overrides, prep.settings)
	result := r.store.HybridSearchKnowledgeChunks(
		toVector(queryVector), query, r.cfg.EmbeddingModel, prep.userID, knowledgeBaseIDs, opts,
	)
	rows := result.Rows
	prep.pipeline.VectorCandidates = result.ChannelCounts.Vector
	prep.pipeline.KeywordCandidates = result.ChannelCounts.Keyword
	prep.pipeline.GraphCandidates = result.ChannelCounts.Graph
	prep.pipeline.FusedCandidates = result.FusedCount
	if prep.trace != nil {
		prep.trace.Search = result.Trace
	}

	adaptiveTrace := buildAdaptiveTrace(prep.settings, prep.profile)
	if prep.settings.AdaptiveRetrievalEnabled && (prep.profile.Compare || len(overrides.Subqueries) > 0) && len(prep.profile.Identifiers) > 0 {
		rows = r.mergeAdaptiveLanes(ctx, query, knowledgeBaseIDs, opts, prep, adaptiveTrace, rows)
	}
	if prep.trace != nil {
		prep.trace.Adaptive = adaptiveTrace
	}
	return rows
}

// hybridOptions 由生效配置构造混合检索选项。
// 向量召回前阈值与 rerank 后的最终分数门分离：关闭开关时传负数给 store，
// 明确取消 SQL 相似度过滤，而不是误用旧的 KNOWLEDGE_MIN_SIMILARITY。
func hybridOptions(overrides RetrievalOverrides, settings UserRAGSettings) store.HybridOptions {
	vectorMinSimilarity := -1.0
	if settings.VectorRecallThresholdEnabled {
		vectorMinSimilarity = settings.VectorRecallMinSimilarity
	}
	return store.HybridOptions{
		TopK:               settings.RerankCandidateK,
		CandidateK:         settings.CandidateK,
		MinSimilarity:      vectorMinSimilarity,
		HybridEnabled:      settings.HybridEnabled,
		KeywordCandidateK:  settings.KeywordCandidateK,
		KeywordMinCoverage: settings.KeywordMinCoverage,
		GraphEnabled:       settings.GraphEnabled,
		GraphCandidateK:    settings.GraphCandidateK,
		GraphMinCoverage:   settings.GraphMinCoverage,
		RRFK:               settings.RRFK,
		IncludeTrace:       overrides.IncludeTrace,
		MetadataFilter:     StoreFilter(overrides.MetadataFilter),
	}
}

// mergeAdaptiveLanes 对比较型查询按实体追加多路召回并合并去重。
func (r *Retriever) mergeAdaptiveLanes(ctx context.Context, query string, knowledgeBaseIDs []int64, opts store.HybridOptions, prep *retrievalPrep, adaptiveTrace *AdaptiveRetrievalTrace, rows []store.KnowledgeChunkRecord) []store.KnowledgeChunkRecord {
	extraLanes := make([][]store.KnowledgeChunkRecord, 0, 3)
	var queries []string
	seen := map[string]bool{strings.TrimSpace(query): true}
	for _, entity := range prep.profile.Identifiers {
		q := strings.TrimSpace(entity)
		if q != "" && !seen[q] {
			queries = append(queries, q)
			seen[q] = true
		}
		if len(queries) == 3 {
			break
		}
	}
	if len(queries) == 0 {
		return rows
	}
	vectors, err := r.embClient.EmbedBatch(ctx, queries)
	if err != nil {
		log.Print("子查询向量化失败，保留原查询结果")
		return rows
	}
	opts.IncludeTrace = false
	results := make([]store.HybridSearchResult, len(queries))
	var wg sync.WaitGroup
	for i, q := range queries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if ctx.Err() != nil {
				return
			}
			results[i] = r.store.HybridSearchKnowledgeChunks(toVector(vectors[i]), q, r.cfg.EmbeddingModel, prep.userID, knowledgeBaseIDs, opts)
		}()
	}
	wg.Wait()
	for i, entityResult := range results {
		adaptiveQuery := queries[i]
		extraLanes = append(extraLanes, entityResult.Rows)
		adaptiveTrace.Queries = append(adaptiveTrace.Queries, adaptiveQuery)
		adaptiveTrace.ExtraSearches++
		prep.pipeline.VectorCandidates += entityResult.ChannelCounts.Vector
		prep.pipeline.KeywordCandidates += entityResult.ChannelCounts.Keyword
		prep.pipeline.GraphCandidates += entityResult.ChannelCounts.Graph
		prep.pipeline.FusedCandidates += entityResult.FusedCount
	}
	if len(extraLanes) == 0 {
		return rows
	}
	rows = mergeAdaptiveRows(rows, extraLanes, prep.settings.RerankCandidateK)
	prep.pipeline.AdaptiveQueries = append([]string{}, adaptiveTrace.Queries...)
	if prep.trace != nil && prep.trace.Search != nil {
		prep.trace.Search.SetFusionCandidates(rows, prep.settings.RerankCandidateK)
	}
	return rows
}

// rerankCandidates 调用 rerank 服务重排候选；失败时保留原顺序并记录错误。
func (r *Retriever) rerankCandidates(ctx context.Context, query string, rows []store.KnowledgeChunkRecord, prep *retrievalPrep) []store.KnowledgeChunkRecord {
	prep.pipeline.RerankCandidates = len(rows)
	rerankTrace := &RerankTrace{
		Enabled:        prep.pipeline.RerankEnabled,
		Model:          prep.settings.RerankModel,
		CandidateCount: len(rows),
		Results:        make([]RerankTraceResult, 0),
	}
	if prep.trace != nil {
		prep.trace.Rerank = rerankTrace
	}
	if !prep.pipeline.RerankEnabled || len(rows) <= 1 {
		return rows
	}

	rerankClient := llm.NewRerankClientWithSettings(
		r.cfg, prep.settings.RerankBaseURL, prep.settings.RerankModel, prep.settings.RerankTimeout,
	)
	if !rerankClient.Configured() {
		// 未配置独立精排服务时直接保留 RRF 顺序，不再发起注定失败的 HTTP 请求。
		prep.pipeline.RerankError = "rerank service not configured"
		rerankTrace.Error = prep.pipeline.RerankError
		return rows
	}
	docs := make([]string, len(rows))
	for i, row := range rows {
		docs[i] = row.Section + "\n" + row.Content
	}
	rerankTimeout := time.Duration(prep.settings.RerankTimeout * float64(time.Second))
	if rerankTimeout <= 0 {
		rerankTimeout = 20 * time.Second
	}
	rerankCtx, cancel := context.WithTimeout(ctx, rerankTimeout)
	ranked, rerankErr := rerankClient.Rerank(rerankCtx, query, docs, len(rows))
	cancel()
	rerankTrace.TopN = len(rows)
	if rerankErr != nil {
		prep.pipeline.RerankError = truncateStr(rerankErr.Error(), 300)
		rerankTrace.Error = prep.pipeline.RerankError
		return rows
	}
	return applyRerankOrder(rows, ranked, rerankTrace, &prep.pipeline)
}

// applyRerankOrder 按 rerank 结果重排候选；服务异常少返回时保留未返回的 RRF 顺序候选，避免静默丢证据。
func applyRerankOrder(rows []store.KnowledgeChunkRecord, ranked []llm.RerankResult, rerankTrace *RerankTrace, pipeline *PipelineStats) []store.KnowledgeChunkRecord {
	reranked := make([]store.KnowledgeChunkRecord, 0, len(ranked))
	used := make(map[int]struct{}, len(ranked))
	traceResults := make([]RerankTraceResult, 0, len(ranked))
	for _, item := range ranked {
		if item.Index < 0 || item.Index >= len(rows) {
			continue
		}
		if _, exists := used[item.Index]; exists {
			continue
		}
		used[item.Index] = struct{}{}
		row := rows[item.Index]
		score := item.Score
		row.RerankScore = &score
		reranked = append(reranked, row)
		traceResults = append(traceResults, RerankTraceResult{
			Index: item.Index, Score: score, ChunkID: row.ChunkID,
			DocumentID: row.DocumentID, DocumentTitle: row.Title,
			DocumentPath: row.DocumentPath, ChunkIndex: row.ChunkIndex,
		})
	}
	for i, row := range rows {
		if _, exists := used[i]; !exists {
			reranked = append(reranked, row)
		}
	}
	pipeline.RerankApplied = true
	rerankTrace.Applied = true
	rerankTrace.Results = traceResults
	return reranked
}

// assembleResult 终选、领域映射、父子上下文扩展，组装最终检索结果。
func (r *Retriever) assembleResult(rows []store.KnowledgeChunkRecord, prep *retrievalPrep) *KnowledgeRetrieval {
	selection := SelectFinalChunks(rows, SelectionOptions{
		MaxChunks:      prep.settings.TopK,
		TokenBudget:    prep.settings.FinalTokenBudget,
		RerankMinScore: prep.settings.RerankMinScore,
		PerDocumentCap: prep.settings.PerDocumentChunkCap,
		Profile:        prep.profile,
	})
	rows = selection.Rows
	if prep.trace != nil {
		prep.trace.Final = finalSelectionTrace(rows, selection, prep)
	}

	chunks := make([]RetrievedChunk, 0, len(rows))
	for _, row := range rows {
		chunks = append(chunks, toChunk(row))
	}
	if len(chunks) == 0 {
		return &KnowledgeRetrieval{
			Status: StatusNoMatch, Pipeline: prep.pipeline,
			HasKnowledgeScope: prep.hasKnowledgeScope, Trace: prep.trace,
		}
	}

	units, parentTrace := r.ExpandParentContext(chunks, prep.settings)
	for i := range chunks {
		for _, unit := range units {
			if unit.DocumentID == chunks[i].DocumentID && containsInt(unit.HitChunkIndexes, chunks[i].ChunkIndex) {
				chunks[i].ContextMode = unit.Mode
				break
			}
		}
	}
	if prep.trace != nil {
		prep.trace.Parent = parentTrace
	}
	return &KnowledgeRetrieval{
		Status: StatusHits, Chunks: chunks, Pipeline: prep.pipeline,
		HasKnowledgeScope: prep.hasKnowledgeScope, Trace: prep.trace, ContextUnits: units,
	}
}

// finalSelectionTrace 记录终选阶段的候选与过滤情况。
func finalSelectionTrace(rows []store.KnowledgeChunkRecord, selection SelectionResult, prep *retrievalPrep) *FinalSelectionTrace {
	chunkIDs := make([]int64, 0, len(rows))
	for _, row := range rows {
		chunkIDs = append(chunkIDs, row.ChunkID)
	}
	return &FinalSelectionTrace{
		Limit:             prep.settings.TopK,
		CandidateCount:    prep.pipeline.RerankCandidates,
		ReturnedCount:     len(rows),
		ChunkIDs:          chunkIDs,
		TokenBudget:       prep.settings.FinalTokenBudget,
		EstimatedTokens:   selection.EstimatedTokens,
		RerankMinScore:    prep.settings.RerankMinScore,
		PerDocumentCap:    prep.settings.PerDocumentChunkCap,
		FilteredByScore:   selection.FilteredByScore,
		DeduplicatedCount: selection.DeduplicatedCount,
		Strategy:          selection.Strategy,
	}
}

func newRetrievalTrace(query string, settings UserRAGSettings, profile QueryProfile) *RetrievalTrace {
	tokens := store.TokenizeForSearch(query)
	return &RetrievalTrace{
		Query:             query,
		QueryTokens:       append([]string{}, tokens...),
		UniqueQueryTokens: uniqueNonEmpty(tokens),
		EffectiveSettings: settings,
		Adaptive:          buildAdaptiveTrace(settings, profile),
		Rerank: &RerankTrace{
			Enabled: settings.RerankEnabled && strings.TrimSpace(settings.RerankModel) != "",
			Model:   settings.RerankModel,
			Results: make([]RerankTraceResult, 0),
		},
		Final: &FinalSelectionTrace{ChunkIDs: make([]int64, 0)},
	}
}

func buildAdaptiveTrace(settings UserRAGSettings, profile QueryProfile) *AdaptiveRetrievalTrace {
	return &AdaptiveRetrievalTrace{
		Enabled:     settings.AdaptiveRetrievalEnabled,
		Intent:      profile.Intent,
		Identifiers: append([]string{}, profile.Identifiers...),
		Entities:    append([]string{}, profile.Entities...),
		ExactTerms:  append([]string{}, profile.ExactTerms...),
		Queries:     make([]string, 0),
	}
}

func actorID(userID string) string {
	if userID == "" {
		return "local"
	}
	return userID
}

func containsInt(values []int, target int) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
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
