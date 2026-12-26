package queryplan

import (
	"strings"

	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
)

// 查询角色：与前端展示顺序对应。
const (
	RoleOriginal  = "original"
	RoleRewritten = "rewritten"
	RoleHyDE      = "hyde"
	RoleSubquery  = "subquery"
)

// Expander 执行一条查询并返回完整检索结果；由 service 层注入真实检索。
type Expander func(query string) *retrieve.KnowledgeRetrieval

// NewQueryResult 由一次检索结果构建查询条目。
func NewQueryResult(role, query string, retrieval *retrieve.KnowledgeRetrieval) QueryResult {
	result := QueryResult{
		Role:      role,
		Query:     query,
		retrieval: retrieval,
	}
	if retrieval != nil {
		result.Status = string(retrieval.Status)
		result.Error = retrieval.ErrorMessage
		result.ChunkCount = len(retrieval.Chunks)
		result.Pipeline = retrieval.Pipeline
		result.Trace = retrieval.Trace
	}
	return result
}

// Expand 按重写查询、HyDE、子查询的顺序执行计划中的查询，
// 语义重复（归一化后相同）的查询会被跳过。
// 调用方应先把 original 查询追加到 plan.Queries。
func Expand(plan *Result, originalQuery string, expander Expander) {
	if plan == nil || !plan.Applied || expander == nil {
		return
	}
	seen := map[string]struct{}{NormalizeQuery(originalQuery): {}}
	run := func(role, query string) {
		query = strings.TrimSpace(query)
		if query == "" {
			return
		}
		key := NormalizeQuery(query)
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		plan.Queries = append(plan.Queries, NewQueryResult(role, query, expander(query)))
	}
	run(RoleRewritten, plan.RewrittenQuery)
	run(RoleHyDE, plan.HypotheticalAnswer)
	for _, subquery := range plan.Subqueries {
		run(RoleSubquery, subquery)
	}
}
