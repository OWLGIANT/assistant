package queryplan

import "github.com/OWLGIANT/assistant/pkg/prompt"

// FromPromptResponse 将 prompt 包的响应转换为 queryplan.Result
//
// 这是适配函数，桥接新的规范化 Prompt 系统和现有的 queryplan 包。
func FromPromptResponse(p *prompt.QueryPlanResponse, originalQuery string) *Result {
	// 1. 清洗字段
	sanitized := Sanitize(RawPlan{
		Intent:             p.Intent,
		Analysis:           p.Analysis,
		RewrittenQuery:     p.RewrittenQuery,
		HypotheticalAnswer: p.HypotheticalAnswer,
		Entities:           p.Entities,
		Aliases:            p.Aliases,
		Subqueries:         p.Subqueries,
	})

	// 2. 构建 Result
	return &Result{
		Enabled:            true,
		Applied:            false, // 在 Expand 时设置为 true
		Model:              "gpt-3.5-turbo",
		Intent:             p.Intent,
		Analysis:           p.Analysis,
		RewrittenQuery:     sanitized.RewrittenQuery,
		HypotheticalAnswer: sanitized.HypotheticalAnswer,
		Entities:           sanitized.Entities,
		Aliases:            sanitized.Aliases,
		Subqueries:         sanitized.Subqueries,
		Warnings:           sanitized.Warnings,
		Queries:            []QueryResult{},
	}
}
