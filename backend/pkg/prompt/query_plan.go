package prompt

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// ---------- 查询计划 Prompt ----------

//go:embed templates/query_plan.txt
var queryPlanPromptTemplate string

// QueryPlanRequest 查询计划请求参数
type QueryPlanRequest struct {
	Query   string   `json:"query"`    // 用户原始问题
	History []string `json:"history"`  // 对话历史（可选）
	Context string   `json:"context"`  // 额外上下文（可选）
}

// QueryPlanResponse 查询计划响应结构
type QueryPlanResponse struct {
	Intent              string   `json:"intent"`               // 查询意图：compare, fact, troubleshoot, other
	Analysis            string   `json:"analysis"`             // 简短中文分析
	RewrittenQuery      string   `json:"rewritten_query"`      // 检索化重写
	HypotheticalAnswer  string   `json:"hypothetical_answer"`  // 假设答案（HyDE）
	Entities            []string `json:"entities"`             // 识别的实体
	Aliases             []string `json:"aliases"`              // 型号别名
	Subqueries          []string `json:"subqueries"`           // 子查询列表
}

// BuildQueryPlanPrompt 构建查询计划 Prompt
func BuildQueryPlanPrompt(req QueryPlanRequest) string {
	prompt := queryPlanPromptTemplate

	// 替换占位符
	prompt = strings.ReplaceAll(prompt, "{{USER_QUERY}}", req.Query)

	// 添加对话历史（如果有）
	if len(req.History) > 0 {
		historyText := "对话历史：\n"
		for i, msg := range req.History {
			historyText += fmt.Sprintf("%d. %s\n", i+1, msg)
		}
		prompt = strings.ReplaceAll(prompt, "{{HISTORY}}", historyText)
	} else {
		prompt = strings.ReplaceAll(prompt, "{{HISTORY}}", "")
	}

	// 添加额外上下文（如果有）
	if req.Context != "" {
		prompt = strings.ReplaceAll(prompt, "{{CONTEXT}}", "上下文："+req.Context)
	} else {
		prompt = strings.ReplaceAll(prompt, "{{CONTEXT}}", "")
	}

	return prompt
}

// ParseQueryPlanResponse 解析查询计划响应
func ParseQueryPlanResponse(response string) (*QueryPlanResponse, error) {
	// 去除可能的 Markdown 代码块标记
	response = strings.TrimSpace(response)
	response = strings.TrimPrefix(response, "```json")
	response = strings.TrimPrefix(response, "```")
	response = strings.TrimSuffix(response, "```")
	response = strings.TrimSpace(response)

	var result QueryPlanResponse
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		return nil, fmt.Errorf("解析查询计划响应失败: %w", err)
	}

	return &result, nil
}

// ValidateQueryPlanResponse 验证响应字段
func (r *QueryPlanResponse) Validate() error {
	if r.RewrittenQuery == "" {
		return fmt.Errorf("rewritten_query 不能为空")
	}

	if len(r.RewrittenQuery) > 160 {
		return fmt.Errorf("rewritten_query 超过 160 字")
	}

	validIntents := map[string]bool{
		"compare":      true,
		"fact":         true,
		"troubleshoot": true,
		"other":        true,
	}

	if !validIntents[r.Intent] {
		return fmt.Errorf("无效的 intent: %s", r.Intent)
	}

	if len(r.Subqueries) > 4 {
		return fmt.Errorf("subqueries 超过 4 条")
	}

	if len(r.Aliases) > 8 {
		return fmt.Errorf("aliases 超过 8 个")
	}

	return nil
}
