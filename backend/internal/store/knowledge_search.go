package store

import (
	"sort"
	"strings"

	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/pkg/knowledge"
	"github.com/pgvector/pgvector-go"
	"gorm.io/gorm"
)

// 检索工具函数桥接（避免 store 与 rag 互相依赖）。
func TokenizeForSearch(text string) []string { return knowledge.TokenizeKeywordText(text) }
func TokenizeCoverage(queryTokens []string, docTokens string) float64 {
	return knowledge.QueryCoverage(queryTokens, docTokens)
}
func BM25ForSearch(queryTokens []string, docs []string) []float64 {
	return knowledge.BM25Scores(queryTokens, docs)
}
func FuseRankings(rankings [][]int64, k int) map[int64]float64 {
	return knowledge.ReciprocalRankFusion(rankings, k)
}
func NormalizeGraphEntity(value string) string { return knowledge.NormalizeEntity(value) }

// 以下方法补充知识库检索：关键词通道、图谱通道、混合融合与用户级配置。

// knowledgeRow 关键词/图谱检索的行结构。
type knowledgeRow struct {
	models.KnowledgeChunk
	DocumentPath      string
	Title             string
	KnowledgeBaseName string
	KnowledgeBaseID   int64
	DomainType        string
	GameVersion       string
	GamePlatform      string
	PublishedAt       *string
	MedicalSource     string
	MedicalReviewer   string
	MedicalReviewedAt *string
}

func (r knowledgeRow) record(similarity float64, matchType string) KnowledgeChunkRecord {
	return KnowledgeChunkRecord{
		Content: r.Content, DocumentPath: r.DocumentPath, Title: r.Title,
		Section: r.Section, ChunkIndex: r.ChunkIndex, Similarity: similarity,
		ChunkID: r.ID, DocumentID: r.DocumentID, KnowledgeBaseID: r.KnowledgeBaseID,
		KnowledgeBaseName: r.KnowledgeBaseName, DomainType: r.DomainType,
		GameVersion: r.GameVersion, GamePlatform: r.GamePlatform, PublishedAt: r.PublishedAt,
		MedicalSource: r.MedicalSource, MedicalReviewer: r.MedicalReviewer, MedicalReviewedAt: r.MedicalReviewedAt,
		MatchType: matchType,
	}
}

// SearchKeywordChunks BM25/关键词召回；与向量通道使用完全相同的知识库范围。
func (s *Store) SearchKeywordChunks(queryText string, embeddingModel, userID string, queryEmbedding pgvector.Vector, knowledgeBaseIDs []int64, candidateK int, minCoverage float64, metadataFilter *MetadataFilter) []KnowledgeChunkRecord {
	knowledgeBaseIDs = s.resolveSearchScope(userID, knowledgeBaseIDs)
	if len(knowledgeBaseIDs) == 0 || candidateK <= 0 {
		return nil
	}
	queryTokens := dedupeTokens(TokenizeForSearch(queryText))
	if len(queryTokens) == 0 {
		return nil
	}

	// PG 走 tsvector 全文检索；SQLite 退化为候选集内存 BM25。
	var rows []knowledgeRow
	var err error
	if s.IsPostgres() {
		tsQuery := " | "
		quoted := make([]string, 0, len(queryTokens))
		for _, t := range queryTokens {
			quoted = append(quoted, "'"+strings.ReplaceAll(t, "'", "''")+"'")
		}
		tsQuery = strings.Join(quoted, " | ")

		baseSQL := `SELECT c.*, d.path AS document_path, d.title, kb.name AS knowledge_base_name,
			        d.knowledge_base_id, kb.domain_type, d.game_version, d.game_platform, d.published_at,
			        d.medical_source, d.medical_reviewer, d.medical_reviewed_at
			 FROM knowledge_chunks c
			 JOIN knowledge_documents d ON d.id = c.document_id
			 JOIN knowledge_bases kb ON kb.id = d.knowledge_base_id
			 WHERE c.embedding_model = ? AND d.status = 'ready' AND kb.enabled = true
			   AND d.knowledge_base_id IN ? AND (kb.owner_id = ? OR kb.visibility = 'public')
			   AND to_tsvector('simple', c.search_tokens) @@ to_tsquery('simple', ?)`
		args := []interface{}{embeddingModel, knowledgeBaseIDs, userID, tsQuery}

		// 应用元数据预过滤
		if metadataFilter != nil {
			filterSQL, filterArgs := buildMetadataFilterSQL(metadataFilter, "d")
			if filterSQL != "" {
				baseSQL += " AND " + filterSQL
				args = append(args, filterArgs...)
			}
		}

		args = append(args, tsQuery, queryEmbedding, candidateK*4)
		baseSQL += ` ORDER BY ts_rank_cd(to_tsvector('simple', c.search_tokens), to_tsquery('simple', ?)) DESC,
			          c.embedding <=> ? ASC, c.id ASC LIMIT ?`
		err = s.db.Raw(baseSQL, args...).Scan(&rows).Error
	} else {
		baseSQL := `SELECT c.*, d.path AS document_path, d.title, kb.name AS knowledge_base_name,
			        d.knowledge_base_id, kb.domain_type, d.game_version, d.game_platform, d.published_at,
			        d.medical_source, d.medical_reviewer, d.medical_reviewed_at
			 FROM knowledge_chunks c
			 JOIN knowledge_documents d ON d.id = c.document_id
			 JOIN knowledge_bases kb ON kb.id = d.knowledge_base_id
			 WHERE c.embedding_model = ? AND d.status = 'ready' AND kb.enabled = 1
			   AND d.knowledge_base_id IN ? AND (kb.owner_id = ? OR kb.visibility = 'public')`
		args := []interface{}{embeddingModel, knowledgeBaseIDs, userID}

		// 应用元数据预过滤
		if metadataFilter != nil {
			filterSQL, filterArgs := buildMetadataFilterSQL(metadataFilter, "d")
			if filterSQL != "" {
				baseSQL += " AND " + filterSQL
				args = append(args, filterArgs...)
			}
		}

		err = s.db.Raw(baseSQL, args...).Scan(&rows).Error
	}
	if err != nil {
		return nil
	}

	var out []KnowledgeChunkRecord
	if s.IsPostgres() {
		for _, r := range rows {
			coverage := TokenizeCoverage(queryTokens, r.SearchTokens)
			if coverage >= minCoverage {
				rec := r.record(1.0-cosineDistance(queryEmbedding.Slice(), r.Embedding.Slice()), "keyword")
				rec.CoverageScore = coverage
				out = append(out, rec)
			}
		}
	} else {
		tokensList := make([]string, len(rows))
		for i, r := range rows {
			tokensList[i] = r.SearchTokens
		}
		scores := BM25ForSearch(queryTokens, tokensList)
		type scored struct {
			row   knowledgeRow
			score float64
			sim   float64
		}
		var candidates []scored
		for i, r := range rows {
			if scores[i] > 0 {
				candidates = append(candidates, scored{
					row: r, score: scores[i],
					sim: 1.0 - cosineDistance(queryEmbedding.Slice(), r.Embedding.Slice()),
				})
			}
		}
		sort.Slice(candidates, func(a, b int) bool {
			if candidates[a].score != candidates[b].score {
				return candidates[a].score > candidates[b].score
			}
			if candidates[a].sim != candidates[b].sim {
				return candidates[a].sim > candidates[b].sim
			}
			return candidates[a].row.ID < candidates[b].row.ID
		})
		for _, c := range candidates {
			coverage := TokenizeCoverage(queryTokens, c.row.SearchTokens)
			if coverage >= minCoverage {
				rec := c.row.record(c.sim, "keyword")
				rec.CoverageScore = coverage
				out = append(out, rec)
			}
		}
	}
	if len(out) > candidateK {
		out = out[:candidateK]
	}
	return out
}

// SearchGraphChunks 查询实体链接到图谱节点，沿一度关系返回关联原始片段。
func (s *Store) SearchGraphChunks(queryText string, embeddingModel, userID string, queryEmbedding pgvector.Vector, knowledgeBaseIDs []int64, candidateK int, minCoverage float64, metadataFilter *MetadataFilter) []KnowledgeChunkRecord {
	knowledgeBaseIDs = s.resolveSearchScope(userID, knowledgeBaseIDs)
	if len(knowledgeBaseIDs) == 0 || candidateK <= 0 {
		return nil
	}
	queryTokens := dedupeTokens(TokenizeForSearch(queryText))
	if len(queryTokens) == 0 {
		return nil
	}
	// 第一步：找出查询命中的实体。
	var entityRows []struct {
		SourceEntity string
		TargetEntity string
	}
	q := s.db.Table("knowledge_graph_edges").
		Select("knowledge_graph_edges.source_entity, knowledge_graph_edges.target_entity").
		Joins("JOIN knowledge_chunks ON knowledge_chunks.id = knowledge_graph_edges.chunk_id").
		Joins("JOIN knowledge_documents ON knowledge_documents.id = knowledge_graph_edges.document_id").
		Joins("JOIN knowledge_bases ON knowledge_bases.id = knowledge_graph_edges.knowledge_base_id").
		Where("knowledge_chunks.embedding_model = ? AND knowledge_documents.status = 'ready' AND knowledge_bases.enabled = ? AND knowledge_documents.knowledge_base_id IN ?",
			embeddingModel, s.enabledTrue(), knowledgeBaseIDs).
		Where("knowledge_bases.owner_id = ? OR knowledge_bases.visibility = 'public'", userID)

	// 应用元数据预过滤（第一步）
	q = ApplyMetadataFilter(q, metadataFilter, "knowledge_documents")

	for _, token := range queryTokens {
		if norm := NormalizeGraphEntity(token); norm != "" {
			pattern := "%" + norm + "%"
			q = q.Or("knowledge_graph_edges.source_entity LIKE ?", pattern).
				Or("knowledge_graph_edges.target_entity LIKE ?", pattern)
		}
	}
	if err := q.Limit(200).Scan(&entityRows).Error; err != nil {
		return nil
	}

	linked := make(map[string]struct{})
	for _, row := range entityRows {
		for _, entity := range []string{row.SourceEntity, row.TargetEntity} {
			matched := 0
			for _, token := range queryTokens {
				if strings.Contains(entity, token) {
					matched++
				}
			}
			coverage := float64(matched) / float64(len(queryTokens))
			if coverage >= minCoverage {
				linked[entity] = struct{}{}
			}
		}
	}
	if len(linked) == 0 {
		return nil
	}

	linkedKeys := make([]string, 0, len(linked))
	for k := range linked {
		linkedKeys = append(linkedKeys, k)
	}
	sort.Strings(linkedKeys)

	// 第二步：用实体集合取全部相邻边。
	var edgeRows []struct {
		knowledgeRow
		SourceEntity string
		TargetEntity string
	}
	q2 := s.db.Table("knowledge_graph_edges").
		Select(`DISTINCT knowledge_chunks.*, knowledge_documents.path AS document_path, knowledge_documents.title,
		        kb.name AS knowledge_base_name, knowledge_documents.knowledge_base_id, kb.domain_type,
		        knowledge_documents.game_version, knowledge_documents.game_platform, knowledge_documents.published_at,
		        knowledge_documents.medical_source, knowledge_documents.medical_reviewer, knowledge_documents.medical_reviewed_at,
		        knowledge_graph_edges.source_entity, knowledge_graph_edges.target_entity`).
		Joins("JOIN knowledge_chunks ON knowledge_chunks.id = knowledge_graph_edges.chunk_id").
		Joins("JOIN knowledge_documents ON knowledge_documents.id = knowledge_graph_edges.document_id").
		Joins("JOIN knowledge_bases kb ON kb.id = knowledge_graph_edges.knowledge_base_id").
		Where("knowledge_chunks.embedding_model = ? AND knowledge_documents.status = 'ready' AND kb.enabled = ? AND knowledge_documents.knowledge_base_id IN ?",
			embeddingModel, s.enabledTrue(), knowledgeBaseIDs).
		Where("kb.owner_id = ? OR kb.visibility = 'public'", userID).
		Where("knowledge_graph_edges.source_entity IN ? OR knowledge_graph_edges.target_entity IN ?", linkedKeys, linkedKeys)

	// 应用元数据预过滤（第二步）
	q2 = ApplyMetadataFilter(q2, metadataFilter, "knowledge_documents")

	err := q2.Limit(candidateK * 8).Scan(&edgeRows).Error
	if err != nil {
		return nil
	}

	// 按片段聚合，coverage 取相邻边中与已链接实体的最大覆盖率。
	type grouped struct {
		row        knowledgeRow
		similarity float64
		coverage   float64
		edges      int
	}
	byChunk := make(map[int64]*grouped)
	for _, er := range edgeRows {
		entities := []string{er.SourceEntity, er.TargetEntity}
		matched := 0
		for _, entity := range entities {
			if _, ok := linked[entity]; ok {
				matched++
			}
		}
		coverage := float64(matched) / float64(len(entities))
		g, ok := byChunk[er.ID]
		if !ok {
			g = &grouped{
				row:        er.knowledgeRow,
				similarity: 1.0 - cosineDistance(queryEmbedding.Slice(), er.Embedding.Slice()),
				coverage:   1.0,
			}
			byChunk[er.ID] = g
		}
		if coverage > g.coverage {
			g.coverage = coverage
		}
		g.edges++
	}
	items := make([]*grouped, 0, len(byChunk))
	for _, g := range byChunk {
		items = append(items, g)
	}
	sort.Slice(items, func(a, b int) bool {
		if items[a].coverage != items[b].coverage {
			return items[a].coverage > items[b].coverage
		}
		if items[a].edges != items[b].edges {
			return items[a].edges > items[b].edges
		}
		if items[a].similarity != items[b].similarity {
			return items[a].similarity > items[b].similarity
		}
		return items[a].row.ID < items[b].row.ID
	})
	out := make([]KnowledgeChunkRecord, 0, candidateK)
	for _, item := range items {
		if len(out) >= candidateK {
			break
		}
		rec := item.row.record(item.similarity, "graph")
		rec.GraphScore = item.coverage
		rec.CoverageScore = item.coverage
		out = append(out, rec)
	}
	return out
}

// RecallChannelStats 各召回通道在过滤后、融合前返回的候选数量。
type RecallChannelStats struct {
	Vector  int
	Keyword int
	Graph   int
}

// HybridSearchResult 融合结果及可观测计数。
type HybridSearchResult struct {
	Rows          []KnowledgeChunkRecord
	ChannelCounts RecallChannelStats
	FusedCount    int
	Trace         *SearchTrace `json:"trace,omitempty"`
}

// SearchTraceCandidate 是检索诊断中单个候选的精简快照。
type SearchTraceCandidate struct {
	ChunkID        int64    `json:"chunk_id"`
	DocumentID     int64    `json:"document_id"`
	DocumentTitle  string   `json:"document_title"`
	DocumentPath   string   `json:"document_path"`
	ChunkIndex     int      `json:"chunk_index"`
	Section        string   `json:"section"`
	ContentPreview string   `json:"content_preview"`
	Similarity     float64  `json:"similarity"`
	Coverage       float64  `json:"coverage,omitempty"`
	GraphScore     float64  `json:"graph_score,omitempty"`
	RRFScore       float64  `json:"rrf_score,omitempty"`
	MatchType      string   `json:"match_type,omitempty"`
	RecallChannels []string `json:"recall_channels,omitempty"`
}

// SearchTraceChannel 记录单个召回通道在过滤和通道截断后的候选。
type SearchTraceChannel struct {
	Count      int                    `json:"count"`
	Candidates []SearchTraceCandidate `json:"candidates"`
}

// SearchTraceFusion 记录 RRF 去重后、最终 TopK 截断前的顺序。
type SearchTraceFusion struct {
	CandidateCount int                    `json:"candidate_count"`
	Limit          int                    `json:"limit"`
	Truncated      bool                   `json:"truncated"`
	Candidates     []SearchTraceCandidate `json:"candidates"`
}

// SearchTrace 是检索测试专用的混合召回诊断轨迹。
type SearchTrace struct {
	Query             string                        `json:"query"`
	QueryTokens       []string                      `json:"query_tokens"`
	UniqueQueryTokens []string                      `json:"unique_query_tokens"`
	Options           HybridOptions                 `json:"options"`
	Channels          map[string]SearchTraceChannel `json:"channels"`
	Fusion            SearchTraceFusion             `json:"fusion"`
}

// HybridSearchKnowledgeChunks 融合向量、关键词和图谱名次；RRF 分不是概率。
func (s *Store) HybridSearchKnowledgeChunks(queryEmbedding pgvector.Vector, queryText, embeddingModel, userID string, knowledgeBaseIDs []int64, opts HybridOptions) HybridSearchResult {
	vectorRows, _ := s.SearchKnowledgeChunks(queryEmbedding, embeddingModel, userID, knowledgeBaseIDs, opts.CandidateK, opts.CandidateK, opts.MinSimilarity, opts.MetadataFilter)
	var keywordRows, graphRows []KnowledgeChunkRecord
	if opts.HybridEnabled {
		keywordRows = s.SearchKeywordChunks(queryText, embeddingModel, userID, queryEmbedding, knowledgeBaseIDs, opts.KeywordCandidateK, opts.KeywordMinCoverage, opts.MetadataFilter)
	}
	if opts.GraphEnabled {
		graphRows = s.SearchGraphChunks(queryText, embeddingModel, userID, queryEmbedding, knowledgeBaseIDs, opts.GraphCandidateK, opts.GraphMinCoverage, opts.MetadataFilter)
	}

	channelRows := map[string][]KnowledgeChunkRecord{
		"vector": vectorRows, "keyword": keywordRows, "graph": graphRows,
	}
	var rankings [][]int64
	for _, name := range []string{"vector", "keyword", "graph"} {
		rows := channelRows[name]
		if len(rows) == 0 {
			continue
		}
		ids := make([]int64, len(rows))
		for i, r := range rows {
			ids[i] = r.ChunkID
		}
		rankings = append(rankings, ids)
	}
	fused := FuseRankings(rankings, opts.RRFK)

	merged := make(map[int64]KnowledgeChunkRecord)
	matchedChannels := make(map[int64]map[string]struct{})
	for _, name := range []string{"vector", "keyword", "graph"} {
		for _, row := range channelRows[name] {
			set, ok := matchedChannels[row.ChunkID]
			if !ok {
				set = make(map[string]struct{})
				matchedChannels[row.ChunkID] = set
			}
			set[name] = struct{}{}
			if _, exists := merged[row.ChunkID]; !exists {
				merged[row.ChunkID] = row
			}
		}
	}
	ordered := make([]KnowledgeChunkRecord, 0, len(merged))
	for _, row := range merged {
		row.RRFScore = fused[row.ChunkID]
		channels := matchedChannels[row.ChunkID]
		_, hasVector := channels["vector"]
		_, hasKeyword := channels["keyword"]
		_, hasGraph := channels["graph"]
		row.RecallChannels = nil
		if hasVector {
			row.RecallChannels = append(row.RecallChannels, "vector")
		}
		if hasKeyword {
			row.RecallChannels = append(row.RecallChannels, "keyword")
		}
		if hasGraph {
			row.RecallChannels = append(row.RecallChannels, "graph")
		}
		switch {
		case hasVector && hasKeyword:
			row.MatchType = "hybrid"
		case hasVector:
			row.MatchType = "vector"
		case hasKeyword:
			row.MatchType = "keyword"
		default:
			row.MatchType = "graph"
		}
		ordered = append(ordered, row)
	}
	sort.Slice(ordered, func(a, b int) bool {
		if ordered[a].RRFScore != ordered[b].RRFScore {
			return ordered[a].RRFScore > ordered[b].RRFScore
		}
		if ordered[a].Similarity != ordered[b].Similarity {
			return ordered[a].Similarity > ordered[b].Similarity
		}
		return ordered[a].ChunkID < ordered[b].ChunkID
	})
	var trace *SearchTrace
	if opts.IncludeTrace {
		trace = newSearchTrace(queryText, opts, channelRows, ordered)
	}
	if len(ordered) > opts.TopK {
		ordered = ordered[:opts.TopK]
	}
	return HybridSearchResult{
		Rows:          ordered,
		ChannelCounts: RecallChannelStats{Vector: len(vectorRows), Keyword: len(keywordRows), Graph: len(graphRows)},
		FusedCount:    len(merged),
		Trace:         trace,
	}
}

func newSearchTrace(queryText string, opts HybridOptions, channelRows map[string][]KnowledgeChunkRecord, fused []KnowledgeChunkRecord) *SearchTrace {
	queryTokens := TokenizeForSearch(queryText)
	uniqueTokens := dedupeTokens(queryTokens)
	channelOrder := []string{"vector", "keyword", "graph"}
	channels := make(map[string]SearchTraceChannel, len(channelOrder))
	for _, name := range channelOrder {
		rows := channelRows[name]
		candidates := make([]SearchTraceCandidate, 0, len(rows))
		for _, row := range rows {
			candidates = append(candidates, newSearchTraceCandidate(row))
		}
		channels[name] = SearchTraceChannel{Count: len(rows), Candidates: candidates}
	}
	fusionCandidates := make([]SearchTraceCandidate, 0, len(fused))
	for _, row := range fused {
		fusionCandidates = append(fusionCandidates, newSearchTraceCandidate(row))
	}
	return &SearchTrace{
		Query:             queryText,
		QueryTokens:       queryTokens,
		UniqueQueryTokens: uniqueTokens,
		Options:           opts,
		Channels:          channels,
		Fusion: SearchTraceFusion{
			CandidateCount: len(fused),
			Limit:          opts.TopK,
			Truncated:      len(fused) > opts.TopK,
			Candidates:     fusionCandidates,
		},
	}
}

func newSearchTraceCandidate(row KnowledgeChunkRecord) SearchTraceCandidate {
	return SearchTraceCandidate{
		ChunkID:        row.ChunkID,
		DocumentID:     row.DocumentID,
		DocumentTitle:  row.Title,
		DocumentPath:   row.DocumentPath,
		ChunkIndex:     row.ChunkIndex,
		Section:        row.Section,
		ContentPreview: previewSearchTraceText(row.Content, 180),
		Similarity:     row.Similarity,
		Coverage:       row.CoverageScore,
		GraphScore:     row.GraphScore,
		RRFScore:       row.RRFScore,
		MatchType:      row.MatchType,
		RecallChannels: append([]string(nil), row.RecallChannels...),
	}
}

// SetFusionCandidates 用自适应融合和精确词加权后的顺序覆盖诊断轨迹。
func (t *SearchTrace) SetFusionCandidates(rows []KnowledgeChunkRecord, limit int) {
	if t == nil {
		return
	}
	candidates := make([]SearchTraceCandidate, 0, len(rows))
	for _, row := range rows {
		candidates = append(candidates, newSearchTraceCandidate(row))
	}
	t.Fusion.CandidateCount = len(rows)
	t.Fusion.Limit = limit
	t.Fusion.Truncated = limit > 0 && len(rows) > limit
	t.Fusion.Candidates = candidates
}

func previewSearchTraceText(text string, limit int) string {
	text = strings.TrimSpace(text)
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return strings.TrimSpace(string(runes[:limit])) + "…"
}

// HybridOptions 混合检索参数。
type HybridOptions struct {
	TopK               int             `json:"top_k"`
	CandidateK         int             `json:"candidate_k"`
	MinSimilarity      float64         `json:"min_similarity"`
	HybridEnabled      bool            `json:"hybrid_enabled"`
	KeywordCandidateK  int             `json:"keyword_candidate_k"`
	KeywordMinCoverage float64         `json:"keyword_min_coverage"`
	GraphEnabled       bool            `json:"graph_enabled"`
	GraphCandidateK    int             `json:"graph_candidate_k"`
	GraphMinCoverage   float64         `json:"graph_min_coverage"`
	RRFK               int             `json:"rrf_k"`
	IncludeTrace       bool            `json:"include_trace,omitempty"`
	MetadataFilter     *MetadataFilter `json:"metadata_filter,omitempty"` // 元数据预过滤
}

// MapKnowledgeBaseDomains 批量读取知识库领域。
func (s *Store) MapKnowledgeBaseDomains(kbIDs []int64) map[int64]string {
	out := make(map[int64]string)
	if len(kbIDs) == 0 {
		return out
	}
	var rows []models.KnowledgeBase
	if err := s.db.Where("id IN ?", kbIDs).Find(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.DomainType
	}
	return out
}

// MapKnowledgeBaseNames 批量读取来源展示名称。
func (s *Store) MapKnowledgeBaseNames(kbIDs []int64) map[int64]string {
	out := make(map[int64]string)
	if len(kbIDs) == 0 {
		return out
	}
	var rows []models.KnowledgeBase
	if err := s.db.Where("id IN ?", kbIDs).Find(&rows).Error; err != nil {
		return out
	}
	for _, r := range rows {
		out[r.ID] = r.Name
	}
	return out
}

func dedupeTokens(tokens []string) []string {
	seen := make(map[string]struct{}, len(tokens))
	out := make([]string, 0, len(tokens))
	for _, t := range tokens {
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

func (s *Store) enabledTrue() bool {
	if s.IsPostgres() {
		return true
	}
	return true
}

var _ = gorm.ErrRecordNotFound
