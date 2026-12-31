// Package question 结构化提问规则：生成题目、校验答案、序列化暂停点消息。
// 对齐 Python app/services/question.py。
package question

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/google/uuid"
)

// 提问相关常量。
const (
	QuestionTTL        = 30 * time.Minute
	MaxQuestionsPerRun = 3
	MaxToolTurns       = 4
)

// QuestionSelectionMode 问题选择模式。
type QuestionSelectionMode string

const (
	ModeSingle   QuestionSelectionMode = "single"
	ModeMultiple QuestionSelectionMode = "multiple"
	ModeNone     QuestionSelectionMode = "none"
)

// QuestionOption 一个可选项。
type QuestionOption struct {
	Value       string `json:"value"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

// ChatQuestion 一次完整的结构化提问。
type ChatQuestion struct {
	QuestionID       string                `json:"question_id"`
	Title            string                `json:"title"`
	Description      string                `json:"description"`
	SelectionMode    QuestionSelectionMode `json:"selection_mode"`
	Options          []QuestionOption      `json:"options"`
	RecommendedValue string                `json:"recommended_value,omitempty"`
	AllowCustom      bool                  `json:"allow_custom"`
	AllowSkip        bool                  `json:"allow_skip"`
	MinSelections    int                   `json:"min_selections"`
	MaxSelections    int                   `json:"max_selections"`
	MaxCustomLength  int                   `json:"max_custom_length"`
	ExpiresAt        time.Time             `json:"expires_at"`
}

// QuestionAnswer 用户作答。
type QuestionAnswer struct {
	SelectedValues []string `json:"selected_values"`
	CustomText     string   `json:"custom_text"`
	Skipped        bool     `json:"skipped"`
}

// QuestionStatus 问题生命周期状态。
type QuestionStatus string

const (
	StatusPending  QuestionStatus = "pending"
	StatusAnswered QuestionStatus = "answered"
	StatusSkipped  QuestionStatus = "skipped"
	StatusExpired  QuestionStatus = "expired"
)

// FlowError 可预期的答题错误，由路由映射为 HTTP 状态码。
type FlowError struct {
	Message    string
	StatusCode int
}

func (e *FlowError) Error() string { return e.Message }

// NewFlowError 构造答题业务错误。
func NewFlowError(message string, statusCode int) *FlowError {
	return &FlowError{Message: message, StatusCode: statusCode}
}

// Checkpoint 仅供服务端保存暂停点，端点 ID 不传给模型或页面。
type Checkpoint struct {
	Research json.RawMessage `json:"research,omitempty"`
	ChatQuestion
	ProviderKeyID int64 `json:"provider_key_id,omitempty"`
	ModelConfigID int64 `json:"model_config_id,omitempty"`
}

// BuildQuestion 规范化模型参数。问题 ID、有效期和端点始终由服务端决定。
func BuildQuestion(args map[string]interface{}) (*ChatQuestion, error) {
	raw, err := json.Marshal(args)
	if err != nil {
		return nil, err
	}
	input := struct {
		Title       string                `json:"title"`
		Description string                `json:"description"`
		Mode        QuestionSelectionMode `json:"selection_mode"`
		Options     []QuestionOption      `json:"options"`
		Recommended string                `json:"recommended_value"`
		Custom      bool                  `json:"allow_custom"`
		Skip        bool                  `json:"allow_skip"`
		Min         *int                  `json:"min_selections"`
		Max         *int                  `json:"max_selections"`
		Length      int                   `json:"max_custom_length"`
	}{Custom: true, Skip: true, Length: 500}
	if err := json.Unmarshal(raw, &input); err != nil {
		return nil, fmt.Errorf("提问参数格式错误: %w", err)
	}
	q := &ChatQuestion{
		QuestionID: "q_" + uuid.NewString()[:16],
		Title:      strings.TrimSpace(input.Title), Description: strings.TrimSpace(input.Description),
		SelectionMode: input.Mode, RecommendedValue: strings.TrimSpace(input.Recommended),
		Options: input.Options, AllowCustom: input.Custom, AllowSkip: input.Skip,
		MaxCustomLength: input.Length, ExpiresAt: time.Now().UTC().Add(QuestionTTL),
	}
	if q.Title == "" {
		return nil, fmt.Errorf("title 不能为空")
	}
	if q.Options == nil {
		q.Options = []QuestionOption{}
	}
	seen := make(map[string]bool, len(q.Options))
	for i := range q.Options {
		option := &q.Options[i]
		option.Value = strings.TrimSpace(option.Value)
		option.Label = strings.TrimSpace(option.Label)
		if option.Value == "" || option.Label == "" || seen[option.Value] {
			return nil, fmt.Errorf("选项必须包含非空 label 和唯一的非空 value")
		}
		seen[option.Value] = true
	}
	if q.RecommendedValue != "" && !seen[q.RecommendedValue] {
		return nil, fmt.Errorf("recommended_value 必须对应已有选项")
	}
	if q.AllowCustom && q.MaxCustomLength < 1 {
		return nil, fmt.Errorf("max_custom_length 必须为正整数")
	}
	if q.SelectionMode == "" {
		q.SelectionMode = ModeSingle
		if len(q.Options) == 0 {
			q.SelectionMode = ModeNone
		}
	}
	switch q.SelectionMode {
	case ModeNone:
		if !q.AllowCustom || len(q.Options) != 0 {
			return nil, fmt.Errorf("none 模式需要允许自由输入且不提供选项")
		}
	case ModeSingle, ModeMultiple:
		if len(q.Options) == 0 {
			return nil, fmt.Errorf("选择题需要提供选项")
		}
		q.MinSelections, q.MaxSelections = 1, 1
		if q.SelectionMode == ModeMultiple {
			q.MaxSelections = len(q.Options)
			if input.Min != nil {
				q.MinSelections = *input.Min
			}
			if input.Max != nil {
				q.MaxSelections = *input.Max
			}
			if q.MinSelections < 0 || q.MaxSelections < 1 || q.MinSelections > q.MaxSelections || q.MaxSelections > len(q.Options) {
				return nil, fmt.Errorf("多选数量范围无效，请检查 min_selections 和 max_selections")
			}
		}
	default:
		return nil, fmt.Errorf("selection_mode 必须是 single/multiple/none")
	}
	return q, nil
}

// ValidateAnswer 校验选项归属、选择数量、自定义输入和跳过权限。
func ValidateAnswer(q *ChatQuestion, answer *QuestionAnswer) error {
	if answer == nil || q == nil {
		return NewFlowError("问题或答案为空", 422)
	}
	answer.CustomText = strings.TrimSpace(answer.CustomText)
	if answer.Skipped {
		if len(answer.SelectedValues) > 0 || answer.CustomText != "" {
			return NewFlowError("跳过时不能同时提交答案", 422)
		}
		if !q.AllowSkip {
			return NewFlowError("该问题不允许跳过", 422)
		}
		return nil
	}
	validValues := make(map[string]struct{}, len(q.Options))
	for _, option := range q.Options {
		validValues[option.Value] = struct{}{}
	}
	for _, value := range answer.SelectedValues {
		if _, ok := validValues[value]; !ok {
			return NewFlowError("包含重复或不存在的选项", 422)
		}
		delete(validValues, value)
	}
	selectedCount := len(answer.SelectedValues)
	if selectedCount > q.MaxSelections {
		return NewFlowError(fmt.Sprintf("最多选择 %d 个选项", q.MaxSelections), 422)
	}
	customText := strings.TrimSpace(answer.CustomText)
	if customText != "" {
		if !q.AllowCustom {
			return NewFlowError("该问题不允许自定义输入", 422)
		}
		if utf8.RuneCountInString(customText) > q.MaxCustomLength {
			return NewFlowError(fmt.Sprintf("自定义输入不能超过 %d 字", q.MaxCustomLength), 422)
		}
	}
	answerCount := selectedCount
	if customText != "" {
		answerCount++
	}
	if answerCount < q.MinSelections {
		return NewFlowError(fmt.Sprintf("至少需要 %d 项答案", q.MinSelections), 422)
	}
	if answerCount == 0 {
		return NewFlowError("请选择选项或填写自定义内容", 422)
	}
	return nil
}

// IsExpired 判断问题是否过期。
func IsExpired(expiresAt time.Time) bool {
	return !expiresAt.After(time.Now())
}

// AnswerToolPayload 把答案转换为回传模型的 tool 结果。
func AnswerToolPayload(answer *QuestionAnswer) string {
	b, _ := json.Marshal(map[string]interface{}{
		"selected_values": answer.SelectedValues,
		"custom_text":     strings.TrimSpace(answer.CustomText),
		"skipped":         answer.Skipped,
	})
	return string(b)
}

// SerializeMessages 保留 assistant.tool_calls 和 tool_call_id，供答题后恢复。
func SerializeMessages(messages []llm.Message) string {
	type msgDTO struct {
		Role       string         `json:"role"`
		Content    string         `json:"content"`
		Name       string         `json:"name,omitempty"`
		ToolCallID string         `json:"tool_call_id,omitempty"`
		ToolCalls  []llm.ToolCall `json:"tool_calls,omitempty"`
	}
	dtos := make([]msgDTO, 0, len(messages))
	for _, m := range messages {
		dtos = append(dtos, msgDTO{
			Role: string(m.Role), Content: m.Content,
			Name: m.Name, ToolCallID: m.ToolCallID, ToolCalls: m.ToolCalls,
		})
	}
	b, _ := json.Marshal(dtos)
	return string(b)
}

// DeserializeMessages 从 JSON 重建消息；损坏数据直接报错。
func DeserializeMessages(raw string) ([]llm.Message, error) {
	var dtos []struct {
		Role       string         `json:"role"`
		Content    string         `json:"content"`
		Name       string         `json:"name"`
		ToolCallID string         `json:"tool_call_id"`
		ToolCalls  []llm.ToolCall `json:"tool_calls"`
	}
	if err := json.Unmarshal([]byte(raw), &dtos); err != nil {
		return nil, err
	}
	messages := make([]llm.Message, 0, len(dtos))
	for _, d := range dtos {
		messages = append(messages, llm.Message{
			Role: llm.MessageRole(d.Role), Content: d.Content,
			Name: d.Name, ToolCallID: d.ToolCallID, ToolCalls: d.ToolCalls,
		})
	}
	return messages, nil
}

// AppendAnswerToMessages 把答案作为 ask_user 的 tool 结果追加。
func AppendAnswerToMessages(messages []llm.Message, toolCallID, payload string) []llm.Message {
	return append(messages, llm.Message{
		Role: llm.RoleTool, Content: payload, ToolCallID: toolCallID, Name: "ask_user",
	})
}
