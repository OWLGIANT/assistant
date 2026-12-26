// Package queryplan 查询计划的纯逻辑：解析 LLM 返回、清洗字段、执行扩展查询、合并多路结果。
// 不访问数据库、不调用 LLM 客户端；由 service 层编排，这里只做可测试的计算。
package queryplan

import (
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
)

// RawPlan LLM 查询计划器返回的原始 JSON 结构。
type RawPlan struct {
	Intent             string   `json:"intent"`
	Analysis           string   `json:"analysis"`
	RewrittenQuery     string   `json:"rewritten_query"`
	HypotheticalAnswer string   `json:"hypothetical_answer"` // HyDE：假设答案
	Entities           []string `json:"entities"`
	Aliases            []string `json:"aliases"`
	Subqueries         []string `json:"subqueries"`
}

// Sanitized 清洗后的查询计划字段。
type Sanitized struct {
	RewrittenQuery     string
	HypotheticalAnswer string
	Entities           []string
	Aliases            []string
	Subqueries         []string
	Warnings           []string
}

// Result 查询计划的执行结果，作为检索测试响应中的 query_plan 字段输出。
type Result struct {
	Enabled            bool          `json:"enabled"`
	Applied            bool          `json:"applied"`
	Model              string        `json:"model,omitempty"`
	Intent             string        `json:"intent,omitempty"`
	Analysis           string        `json:"analysis,omitempty"`
	RewrittenQuery     string        `json:"rewritten_query,omitempty"`
	HypotheticalAnswer string        `json:"hypothetical_answer,omitempty"`
	Entities           []string      `json:"entities"`
	Aliases            []string      `json:"aliases"`
	Subqueries         []string      `json:"subqueries"`
	LatencyMS          int64         `json:"latency_ms"`
	FallbackReason     string        `json:"fallback_reason,omitempty"`
	Warnings           []string      `json:"warnings"`
	Queries            []QueryResult `json:"queries"`
}

// QueryResult 计划中一条查询（original/rewritten/hyde/subquery）的检索结果。
type QueryResult struct {
	Role       string                   `json:"role"`
	Query      string                   `json:"query"`
	Status     string                   `json:"status"`
	Error      string                   `json:"error,omitempty"`
	ChunkCount int                      `json:"chunk_count"`
	Pipeline   retrieve.PipelineStats   `json:"pipeline"`
	Trace      *retrieve.RetrievalTrace `json:"trace,omitempty"`

	// retrieval 保留完整检索结果供包内合并使用，不对外序列化。
	retrieval *retrieve.KnowledgeRetrieval
}

// NewResult 创建一个空白的查询计划结果。
func NewResult() *Result {
	return &Result{
		Enabled:    true,
		Entities:   []string{},
		Aliases:    []string{},
		Subqueries: []string{},
		Warnings:   []string{},
		Queries:    []QueryResult{},
	}
}

// Fallback 记录回退原因；计划已生效时不覆盖。
func (r *Result) Fallback(reason string) {
	if !r.Applied {
		r.FallbackReason = reason
	}
}

// ApplyPlan 把清洗后的计划填入结果；没有可用子查询时视为计划未生效。
func (r *Result) ApplyPlan(intent, analysis string, sanitized Sanitized) {
	r.Intent = intent
	r.Analysis = analysis
	r.RewrittenQuery = sanitized.RewrittenQuery
	r.HypotheticalAnswer = sanitized.HypotheticalAnswer
	r.Entities = sanitized.Entities
	r.Aliases = sanitized.Aliases
	r.Subqueries = sanitized.Subqueries
	r.Warnings = sanitized.Warnings
	r.Applied = len(sanitized.Subqueries) > 0
}
