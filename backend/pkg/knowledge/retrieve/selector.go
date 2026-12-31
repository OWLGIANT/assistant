package retrieve

import (
	"github.com/OWLGIANT/assistant/pkg/llm"
	"math"
	"sort"
	"strings"
	"unicode"

	"github.com/OWLGIANT/assistant/internal/store"
)

// SelectionOptions 控制 rerank 之后的最终上下文选择。
// 召回池、精排池和最终注入预算必须分开，避免一个 TopK 同时控制所有阶段。
type SelectionOptions struct {
	MaxChunks      int
	TokenBudget    int
	RerankMinScore float64
	PerDocumentCap int
	Profile        QueryProfile
}

// SelectionResult 保存最终选择结果和可展示给诊断轨迹的统计信息。
type SelectionResult struct {
	Rows              []store.KnowledgeChunkRecord
	EstimatedTokens   int
	FilteredByScore   int
	DeduplicatedCount int
	Strategy          string
}

// SelectFinalChunks 按"分数门 → 去重 → 多实体覆盖 → 全局分数顺序 → Token/文档配额"选择上下文。
// 输入顺序应为 rerank 后的顺序；未启用 rerank 时为 RRF 顺序。
func SelectFinalChunks(candidates []store.KnowledgeChunkRecord, opts SelectionOptions) SelectionResult {
	maxChunks := opts.MaxChunks
	if maxChunks <= 0 {
		maxChunks = 8
	}
	tokenBudget := opts.TokenBudget
	if tokenBudget <= 0 {
		tokenBudget = 6000
	}
	perDocumentCap := opts.PerDocumentCap
	if perDocumentCap <= 0 {
		perDocumentCap = 3
	}

	eligible := make([]store.KnowledgeChunkRecord, 0, len(candidates))
	filteredByScore := 0
	for _, row := range candidates {
		if opts.RerankMinScore > 0 && row.RerankScore != nil && *row.RerankScore < opts.RerankMinScore {
			filteredByScore++
			continue
		}
		eligible = append(eligible, row)
	}

	deduplicated := make([]store.KnowledgeChunkRecord, 0, len(eligible))
	seenContent := make(map[string]struct{}, len(eligible))
	deduplicatedCount := 0
	for _, row := range eligible {
		key := contentDedupeKey(row.Content)
		if key != "" {
			if _, ok := seenContent[key]; ok {
				deduplicatedCount++
				continue
			}
			seenContent[key] = struct{}{}
		}
		deduplicated = append(deduplicated, row)
	}

	selected := make([]store.KnowledgeChunkRecord, 0, maxChunks)
	selectedIndex := make(map[int]struct{}, maxChunks)
	documentCounts := make(map[int64]int)
	estimatedTokens := 0

	addAllowed := func(row store.KnowledgeChunkRecord) bool {
		if len(selected) >= maxChunks {
			return false
		}
		if documentCounts[row.DocumentID] >= perDocumentCap {
			return false
		}
		chunkTokens := EstimateChunkTokens(row)
		// Token 预算是软预算：即使第一条超长，也保留一条证据，避免预算估算误差导致空上下文。
		if len(selected) > 0 && estimatedTokens+chunkTokens > tokenBudget {
			return false
		}
		return true
	}
	add := func(idx int) bool {
		if _, ok := selectedIndex[idx]; ok {
			return false
		}
		row := deduplicated[idx]
		if !addAllowed(row) {
			return false
		}
		selectedIndex[idx] = struct{}{}
		selected = append(selected, row)
		documentCounts[row.DocumentID]++
		estimatedTokens += EstimateChunkTokens(row)
		return true
	}

	coverageUsed := false
	terms := selectionCoverageTerms(opts.Profile)
	if opts.Profile.Compare && len(terms) > 0 {
		coverageUsed = true
		quota := coverageQuota(maxChunks, len(terms))
		termCounts := make(map[string]int, len(terms))
		// 先给每个实体/型号一个最小覆盖名额。
		for range terms {
			progress := false
			for _, term := range terms {
				if termCounts[term] >= quota || len(selected) >= maxChunks {
					continue
				}
				// 已选片段中有「以该实体为标题」的文档时视为已覆盖，不重复占用名额。
				if selectedHasTitleMatch(selected, term) {
					termCounts[term]++
					progress = true
					continue
				}
				idx, found := bestCoverageCandidate(deduplicated, selectedIndex, term)
				if !found {
					continue
				}
				if !add(idx) {
					// 同一实体的第一条证据可能触发 Token/文档配额；继续尝试后续候选。
					continue
				}
				progress = true
				// 只有「标题即该实体」的片段才算覆盖了它顺带提到的其它实体：
				// 同时提到两个型号的说明页不能代替任一型号自己的文档。
				for _, matchedTerm := range terms {
					if rowTitleMatchesTerm(deduplicated[idx], matchedTerm) {
						termCounts[matchedTerm]++
					}
				}
				termCounts[term]++
			}
			if !progress {
				break
			}
		}
	}

	// MMR 以原始排名为相关性先验，惩罚与已选证据过于相近的候选。
	redundancy := make([]float64, len(deduplicated))
	processed := 0
	for len(selected) < maxChunks {
		best := -1
		score := math.Inf(-1)
		for i, row := range deduplicated {
			if _, ok := selectedIndex[i]; ok || !addAllowed(row) {
				continue
			}
			for _, other := range selected[processed:] {
				if len(row.Vector) > 0 && len(row.Vector) == len(other.Vector) {
					redundancy[i] = max(redundancy[i], llm.CosineSimilarity(row.Vector, other.Vector))
				}
			}
			v := 0.75/(1+float64(i)*0.1) - 0.25*redundancy[i]
			if v > score {
				best, score = i, v
			}
		}
		processed = len(selected)
		if best < 0 || !add(best) {
			break
		}
	}

	rows := make([]store.KnowledgeChunkRecord, 0, len(selected))
	for idx := range deduplicated {
		if _, ok := selectedIndex[idx]; ok {
			rows = append(rows, deduplicated[idx])
		}
	}

	// 相邻片段因入库时的重叠切分而首尾重复，同时命中时裁剪后一个片段开头的重复文本。
	rows, overlapDropped := trimCrossChunkOverlap(rows)
	deduplicatedCount += overlapDropped

	strategy := "rank_token_budget_document_cap"
	if len(candidates) > 0 && candidates[0].RerankScore != nil {
		strategy = "rerank_score_token_budget_document_cap"
	}
	if coverageUsed {
		strategy += "_comparison_entity_coverage"
	}

	return SelectionResult{
		Rows:              rows,
		EstimatedTokens:   estimatedTokens,
		FilteredByScore:   filteredByScore,
		DeduplicatedCount: deduplicatedCount,
		Strategy:          strategy,
	}
}

func selectionCoverageTerms(profile QueryProfile) []string {
	terms := make([]string, 0, len(profile.ExactTerms)+len(profile.Entities))
	terms = append(terms, profile.ExactTerms...)
	terms = append(terms, profile.Entities...)
	return uniqueNonEmpty(terms)
}

func coverageQuota(maxChunks, termCount int) int {
	if termCount <= 0 {
		return 1
	}
	quota := maxChunks / (termCount * 2)
	if quota < 1 {
		return 1
	}
	if quota > 2 {
		return 2
	}
	return quota
}

func rowMatchesTerm(row store.KnowledgeChunkRecord, term string) bool {
	term = strings.ToLower(strings.TrimSpace(term))
	if term == "" {
		return false
	}
	haystack := strings.ToLower(row.Title + "\n" + row.Section + "\n" + row.Content)
	return strings.Contains(haystack, term)
}

// bestCoverageCandidate 为实体挑选证据：优先选文档标题（或章节路径首段）带该实体的片段，
// 其次才是在正文中顺带提到它的片段；同一优先级内保持精排/融合顺序。
func bestCoverageCandidate(rows []store.KnowledgeChunkRecord, selected map[int]struct{}, term string) (int, bool) {
	fallback := -1
	for idx, row := range rows {
		if _, ok := selected[idx]; ok {
			continue
		}
		if !rowMatchesTerm(row, term) {
			continue
		}
		if rowTitleMatchesTerm(row, term) {
			return idx, true
		}
		if fallback < 0 {
			fallback = idx
		}
	}
	return fallback, fallback >= 0
}

func selectedHasTitleMatch(selected []store.KnowledgeChunkRecord, term string) bool {
	for _, row := range selected {
		if rowTitleMatchesTerm(row, term) {
			return true
		}
	}
	return false
}

// normalizeEntity 去掉大小写和分隔符差异，使 X100、x100-pro、X100 Pro 可以互相匹配。
func normalizeEntity(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || unicode.Is(unicode.Han, r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// rowTitleMatchesTerm 判断文档标题是否以该实体命名，例如「X100-PRO 智能手表用户手册」对应 X100。
// 实体后紧跟数字时不匹配，避免 X100 命中 X1000。
func rowTitleMatchesTerm(row store.KnowledgeChunkRecord, term string) bool {
	needle := normalizeEntity(term)
	if needle == "" {
		return false
	}
	haystack := normalizeEntity(row.Title + "\n" + row.Section)
	for from := 0; ; {
		i := strings.Index(haystack[from:], needle)
		if i < 0 {
			return false
		}
		end := from + i + len(needle)
		if end >= len(haystack) || haystack[end] < '0' || haystack[end] > '9' {
			return true
		}
		from = from + i + 1
	}
}

func contentDedupeKey(content string) string {
	return strings.Join(strings.Fields(strings.ToLower(strings.TrimSpace(content))), " ")
}

// minChunkOverlapRunes 判定为切分重叠所需的最短重复文本，避免把偶然相同的短句
// 误判为重叠而误删正文。
const minChunkOverlapRunes = 12

// trimCrossChunkOverlap 去除同文档相邻片段之间因切分重叠而重复的文本。
// 重叠只发生在 chunk_index 连续的片段上：后一个片段开头重复了前一个片段末尾。
// 检索同时命中相邻片段时，同一段内容会在上下文和回答里出现两次；这里按片段
// 顺序裁剪后一个片段的重复前缀，若裁剪后无剩余正文则整条丢弃。
func trimCrossChunkOverlap(rows []store.KnowledgeChunkRecord) ([]store.KnowledgeChunkRecord, int) {
	if len(rows) < 2 {
		return rows, 0
	}
	trimmed := make([]store.KnowledgeChunkRecord, len(rows))
	copy(trimmed, rows)

	groups := make(map[int64][]int, len(rows))
	for i := range trimmed {
		groups[trimmed[i].DocumentID] = append(groups[trimmed[i].DocumentID], i)
	}
	dropped := make(map[int]bool)
	droppedCount := 0
	for _, idxs := range groups {
		if len(idxs) < 2 {
			continue
		}
		sort.Slice(idxs, func(a, b int) bool {
			return trimmed[idxs[a]].ChunkIndex < trimmed[idxs[b]].ChunkIndex
		})
		for k := 1; k < len(idxs); k++ {
			if dropped[idxs[k-1]] {
				continue
			}
			prev := trimmed[idxs[k-1]]
			curIdx := idxs[k]
			cur := trimmed[curIdx]
			if cur.ChunkIndex != prev.ChunkIndex+1 {
				continue
			}
			overlap := trailingPrefixOverlapRunes(prev.Content, cur.Content)
			if overlap < minChunkOverlapRunes {
				continue
			}
			remaining := strings.TrimSpace(string([]rune(cur.Content)[overlap:]))
			if remaining == "" {
				dropped[curIdx] = true
				droppedCount++
				continue
			}
			cur.Content = remaining
			trimmed[curIdx] = cur
		}
	}

	out := make([]store.KnowledgeChunkRecord, 0, len(trimmed)-droppedCount)
	for i := range trimmed {
		if dropped[i] {
			continue
		}
		out = append(out, trimmed[i])
	}
	return out, droppedCount
}

// trailingPrefixOverlapRunes 计算 prev 末尾与 cur 开头相同的最长文本长度（rune 数）。
func trailingPrefixOverlapRunes(prevContent, curContent string) int {
	prev := []rune(prevContent)
	cur := []rune(curContent)
	maxLen := len(prev)
	if len(cur) < maxLen {
		maxLen = len(cur)
	}
	for l := maxLen; l >= minChunkOverlapRunes; l-- {
		if string(prev[len(prev)-l:]) == string(cur[:l]) {
			return l
		}
	}
	return 0
}

// EstimateChunkTokens 估算标题、章节和正文的综合 Token 数。
// 不依赖具体模型分词器，只用于产品级上下文预算和诊断展示。
func EstimateChunkTokens(row store.KnowledgeChunkRecord) int {
	return EstimateTextTokens(row.Title + "\n" + row.Section + "\n" + row.Content)
}

// EstimateTextTokens 用 CJK 字符偏保守、拉丁文本约 4 字符/token 的方式估算。
func EstimateTextTokens(text string) int {
	cjk := 0
	other := 0
	for _, r := range text {
		if isCJKRune(r) {
			cjk++
			continue
		}
		if !unicode.IsSpace(r) {
			other++
		}
	}
	return int(math.Ceil(float64(cjk)*1.2)) + int(math.Ceil(float64(other)/4.0))
}

func isCJKRune(r rune) bool {
	return unicode.Is(unicode.Han, r) ||
		unicode.Is(unicode.Hiragana, r) ||
		unicode.Is(unicode.Katakana, r) ||
		unicode.Is(unicode.Hangul, r)
}
