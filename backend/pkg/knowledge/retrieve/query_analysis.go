package retrieve

import (
	"regexp"
	"strings"

	"github.com/OWLGIANT/assistant/internal/store"
)

// AnalyzeQueryProfile 分析查询的意图和特征，用于检索策略选择。
// 这是一个轻量级的规则分析器，不依赖 LLM 调用。
func AnalyzeQueryProfile(query string) QueryProfile {
	query = strings.TrimSpace(query)
	lowered := strings.ToLower(query)

	profile := QueryProfile{
		Intent:          "factual",
		Compare:         false,
		ExactTerms:      make([]string, 0),
		Entities:        make([]string, 0),
		Identifiers:     make([]string, 0),
		AdaptiveQueries: make([]string, 0),
	}

	// 检测对比意图
	compareKeywords := []string{
		"对比", "比较", "区别", "差异", "哪个好", "选哪个",
		"vs", "versus", "和", "跟", "与", "or",
		"compare", "difference", "which is better",
	}
	for _, kw := range compareKeywords {
		if strings.Contains(lowered, kw) {
			profile.Compare = true
			profile.Intent = "comparison"
			break
		}
	}

	// 检测列表意图
	listKeywords := []string{"有哪些", "都有什么", "列举", "list", "what are"}
	for _, kw := range listKeywords {
		if strings.Contains(lowered, kw) {
			profile.Intent = "list"
			break
		}
	}

	// 检测操作意图
	howtoKeywords := []string{"怎么", "如何", "怎样", "how to", "how do", "怎么做"}
	for _, kw := range howtoKeywords {
		if strings.Contains(lowered, kw) {
			profile.Intent = "how-to"
			break
		}
	}

	// 提取引号中的精确词（型号、产品名等）
	quotedPattern := regexp.MustCompile(`["'「『]([^"'」』]+)["'」』]`)
	matches := quotedPattern.FindAllStringSubmatch(query, -1)
	for _, match := range matches {
		if len(match) > 1 {
			term := strings.TrimSpace(match[1])
			if term != "" {
				profile.ExactTerms = append(profile.ExactTerms, term)
				profile.Entities = append(profile.Entities, term)
			}
		}
	}

	// 提取常见型号格式（如 A100、RTX3090、M1 Pro、X100-PRO）
	modelPattern := regexp.MustCompile(`\b([A-Z]\d+(?:-[A-Z]+)?|[A-Z]{2,}\s?\d{3,4}[A-Z]*|[A-Z]\d+\s+[A-Za-z]+)\b`)
	modelMatches := modelPattern.FindAllString(query, -1)
	for _, model := range modelMatches {
		model = strings.TrimSpace(model)
		if model != "" && !contains(profile.Entities, model) {
			profile.Entities = append(profile.Entities, model)
		}
	}

	profile.ExactTerms = uniqueNonEmpty(profile.ExactTerms)
	profile.Entities = uniqueNonEmpty(profile.Entities)
	profile.Identifiers = profile.Entities // Identifiers 是 Entities 的别名

	// 如果查询包含标识符，优先识别为 identifier 意图
	if len(profile.Identifiers) > 0 && !profile.Compare {
		profile.Intent = "identifier"
	}

	// 为每个实体生成自适应查询（用于对比型查询）
	if profile.Compare && len(profile.Identifiers) > 0 {
		for _, id := range profile.Identifiers {
			profile.AdaptiveQueries = append(profile.AdaptiveQueries, id)
		}
	}

	return profile
}

// uniqueNonEmpty 去重并过滤空字符串
func uniqueNonEmpty(items []string) []string {
	seen := make(map[string]struct{}, len(items))
	result := make([]string, 0, len(items))
	for _, item := range items {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		if _, ok := seen[item]; !ok {
			seen[item] = struct{}{}
			result = append(result, item)
		}
	}
	return result
}

// contains 检查字符串切片是否包含指定项
func contains(items []string, target string) bool {
	for _, item := range items {
		if item == target {
			return true
		}
	}
	return false
}

// mergeAdaptiveRows 将主查询结果和实体查询结果以轮询方式合并。
func mergeAdaptiveRows(primary []store.KnowledgeChunkRecord, extra [][]store.KnowledgeChunkRecord, limit int) []store.KnowledgeChunkRecord {
	result := make([]store.KnowledgeChunkRecord, 0, limit)
	seen := make(map[int64]struct{})

	maxLen := len(primary)
	for _, lane := range extra {
		if len(lane) > maxLen {
			maxLen = len(lane)
		}
	}

	for i := 0; i < maxLen && len(result) < limit; i++ {
		// 先从主查询取一个
		if i < len(primary) {
			row := primary[i]
			if _, ok := seen[row.ChunkID]; !ok {
				seen[row.ChunkID] = struct{}{}
				result = append(result, row)
			}
		}

		// 再从每个实体查询各取一个
		for _, lane := range extra {
			if len(result) >= limit {
				break
			}
			if i < len(lane) {
				row := lane[i]
				if _, ok := seen[row.ChunkID]; !ok {
					seen[row.ChunkID] = struct{}{}
					result = append(result, row)
				}
			}
		}
	}

	return result
}

// applyRetrievalOverrides 应用临时参数覆盖，用于测试和调试。
func applyRetrievalOverrides(settings UserRAGSettings, overrides RetrievalOverrides) UserRAGSettings {
	result := settings

	if overrides.TopK > 0 {
		result.TopK = overrides.TopK
	}

	if overrides.MinSimilarity != nil {
		result.VectorRecallMinSimilarity = *overrides.MinSimilarity
		result.VectorRecallThresholdEnabled = true
	}

	if overrides.RerankMinScore != nil {
		result.RerankMinScore = *overrides.RerankMinScore
	}

	return result
}
