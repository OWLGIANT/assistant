package queryplan

import "strings"

// 字段上限：与查询计划 Prompt 中的约束保持一致。
const (
	maxRewrittenRunes  = 160
	maxHyDERunes       = 500 // HyDE 假设答案是文档风格段落，允许更长
	maxEntityItems     = 4
	maxAliasItems      = 8
	maxSubqueryItems   = 4
	maxSubqueryRunes   = 160
	maxEntityAliasRuns = 80
)

// Sanitize 清洗 LLM 返回的计划字段：截断、去重、补齐子查询。
// 子查询缺失时依次用重写查询、实体兜底，保证多路检索总有查询可执行。
func Sanitize(raw RawPlan) Sanitized {
	out := Sanitized{
		RewrittenQuery:     cleanText(raw.RewrittenQuery, maxRewrittenRunes),
		HypotheticalAnswer: cleanText(raw.HypotheticalAnswer, maxHyDERunes),
		Entities:           cleanStrings(raw.Entities, maxEntityItems, maxEntityAliasRuns),
		Aliases:            cleanStrings(raw.Aliases, maxAliasItems, maxEntityAliasRuns),
		Subqueries:         cleanStrings(raw.Subqueries, maxSubqueryItems, maxSubqueryRunes),
		Warnings:           []string{},
	}
	out.applySubqueryFallback()
	return out
}

// applySubqueryFallback 子查询为空时按重写查询、实体顺序兜底，并记录提示。
func (s *Sanitized) applySubqueryFallback() {
	if len(s.Subqueries) > 0 {
		return
	}
	if s.RewrittenQuery != "" {
		s.Warnings = append(s.Warnings, "LLM 未提供有效子查询，已使用查询重写句执行检索。")
		s.Subqueries = []string{s.RewrittenQuery}
		return
	}
	if len(s.Entities) > 0 {
		s.Warnings = append(s.Warnings, "LLM 未提供有效子查询，已使用识别实体生成独立检索。")
		s.Subqueries = append([]string{}, s.Entities...)
	}
}

// NormalizeQuery 查询归一化：小写 + 压缩空白，用于去重判断。
func NormalizeQuery(query string) string {
	return strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(query)), " "))
}

// TruncateError 截断错误信息，避免回退原因过长。
func TruncateError(err error) string {
	if err == nil {
		return ""
	}
	const maxRunes = 220
	message := err.Error()
	runes := []rune(message)
	if len(runes) <= maxRunes {
		return message
	}
	return string(runes[:maxRunes]) + "…"
}

// cleanText 压缩空白并按 rune 截断。
func cleanText(value string, maxRunes int) string {
	value = strings.TrimSpace(strings.Join(strings.Fields(value), " "))
	if value == "" {
		return ""
	}
	runes := []rune(value)
	if len(runes) > maxRunes {
		value = strings.TrimSpace(string(runes[:maxRunes]))
	}
	return value
}

// cleanStrings 逐条清洗、去重（忽略大小写）并限制条数。
func cleanStrings(values []string, maxItems, maxRunes int) []string {
	out := make([]string, 0, len(values))
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		value = cleanText(value, maxRunes)
		if value == "" {
			continue
		}
		key := strings.ToLower(value)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, value)
		if len(out) >= maxItems {
			break
		}
	}
	return out
}
