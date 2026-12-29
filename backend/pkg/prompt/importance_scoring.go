package prompt

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
)

// ---------- 模板加载 ----------

//go:embed templates/importance_scoring.txt
var importanceScoringTemplate string

// ---------- 请求响应结构 ----------

// ImportanceScoringRequest 记忆重要性评分请求
type ImportanceScoringRequest struct {
	Role    string // user/assistant
	Content string // 对话内容
}

// ImportanceScoringResponse 记忆重要性评分响应
type ImportanceScoringResponse struct {
	TotalScore      int             `json:"total_score"`
	Dimensions      DimensionScores `json:"dimensions"`
	ExtractedMemory string          `json:"extracted_memory"`
	Reason          string          `json:"reason"`
}

// DimensionScores 各维度评分详情
type DimensionScores struct {
	Relevance int `json:"relevance"` // 个人相关性 (0-20)
	Utility   int `json:"utility"`   // 实用性 (0-25)
	Recency   int `json:"recency"`   // 时效性 (0-20)
	Clarity   int `json:"clarity"`   // 明确性 (0-20)
	TypeScore int `json:"type_score"` // 信息类型权重 (0-15)
}

// ---------- Prompt 构建 ----------

// BuildImportanceScoringPrompt 构建记忆重要性评分 Prompt
// 替换模板中的占位符：{{ROLE}} 和 {{CONTENT}}
func BuildImportanceScoringPrompt(req ImportanceScoringRequest) string {
	prompt := importanceScoringTemplate

	// 替换占位符
	prompt = strings.ReplaceAll(prompt, "{{ROLE}}", req.Role)
	prompt = strings.ReplaceAll(prompt, "{{CONTENT}}", req.Content)

	return prompt
}

// ---------- 响应解析 ----------

// ParseImportanceScoringResponse 解析记忆重要性评分响应
// 自动去除可能的 Markdown 代码块标记（```json 和 ```）
func ParseImportanceScoringResponse(response string) (*ImportanceScoringResponse, error) {
	// 去除可能的 Markdown 代码块
	response = strings.TrimSpace(response)
	response = strings.TrimPrefix(response, "```json")
	response = strings.TrimPrefix(response, "```")
	response = strings.TrimSuffix(response, "```")
	response = strings.TrimSpace(response)

	var result ImportanceScoringResponse
	if err := json.Unmarshal([]byte(response), &result); err != nil {
		return nil, fmt.Errorf("解析 JSON 响应失败: %w", err)
	}

	return &result, nil
}

// ---------- 响应验证 ----------

// Validate 验证评分响应的有效性
// 检查：总分范围、各维度分数上限、必填字段
func (r *ImportanceScoringResponse) Validate() error {
	// 1. 总分范围检查 [0, 100]
	if r.TotalScore < 0 || r.TotalScore > 100 {
		return fmt.Errorf("总分超出范围 [0,100]: %d", r.TotalScore)
	}

	// 2. 各维度分数上限检查
	if r.Dimensions.Relevance < 0 || r.Dimensions.Relevance > 20 {
		return fmt.Errorf("个人相关性分数超出范围 [0,20]: %d", r.Dimensions.Relevance)
	}
	if r.Dimensions.Utility < 0 || r.Dimensions.Utility > 25 {
		return fmt.Errorf("实用性分数超出范围 [0,25]: %d", r.Dimensions.Utility)
	}
	if r.Dimensions.Recency < 0 || r.Dimensions.Recency > 20 {
		return fmt.Errorf("时效性分数超出范围 [0,20]: %d", r.Dimensions.Recency)
	}
	if r.Dimensions.Clarity < 0 || r.Dimensions.Clarity > 20 {
		return fmt.Errorf("明确性分数超出范围 [0,20]: %d", r.Dimensions.Clarity)
	}
	if r.Dimensions.TypeScore < 0 || r.Dimensions.TypeScore > 15 {
		return fmt.Errorf("信息类型分数超出范围 [0,15]: %d", r.Dimensions.TypeScore)
	}

	// 3. 必填字段检查
	if r.ExtractedMemory == "" {
		return fmt.Errorf("提取的记忆文本不能为空")
	}
	if len(r.Reason) < 10 {
		return fmt.Errorf("评分理由过短，至少需要 10 个字符，当前: %d", len(r.Reason))
	}

	return nil
}
