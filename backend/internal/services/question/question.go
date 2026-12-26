// Package question 结构化提问规则：生成题目、校验答案、序列化暂停点消息。
// 对齐 Python app/services/question.py。
package question

import (
	"encoding/json"
	"fmt"
	"time"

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
	QuestionID      string                `json:"question_id"`
	Title           string                `json:"title"`
	Description     string                `json:"description"`
	SelectionMode   QuestionSelectionMode `json:"selection_mode"`
	Options         []QuestionOption      `json:"options"`
	AllowCustom     bool                  `json:"allow_custom"`
	AllowSkip       bool                  `json:"allow_skip"`
	MinSelections   int                   `json:"min_selections"`
	MaxSelections   int                   `json:"max_selections"`
	MaxCustomLength int                   `json:"max_custom_length"`
	ExpiresAt       time.Time             `json:"expires_at"`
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

var questionFields = map[string]bool{
	"title": true, "description": true, "options": true, "allow_custom": true,
	"allow_skip": true, "min_selections": true, "max_selections": true,
	"max_custom_length": true,
}

// BuildQuestion 把模型参数转为正式问题；ID 和过期时间由后端生成。
func BuildQuestion(args map[string]interface{}) (*ChatQuestion, error) {
	title, _ := args["title"].(string)
	if title == "" {
		return nil, fmt.Errorf("title 不能为空")
	}
	description, _ := args["description"].(string)

	var options []QuestionOption
	if rawOptions, ok := args["options"].([]interface{}); ok {
		for _, item := range rawOptions {
			m, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			value, _ := m["value"].(string)
			label, _ := m["label"].(string)
			desc, _ := m["description"].(string)
			if value == "" || label == "" {
				return nil, fmt.Errorf("选项必须包含 value 和 label")
			}
			options = append(options, QuestionOption{Value: value, Label: label, Description: desc})
		}
	}

	mode := QuestionSelectionMode("")
	if raw, ok := args["selection_mode"].(string); ok {
		mode = QuestionSelectionMode(raw)
	}
	if mode == "" {
		if len(options) > 0 {
			mode = ModeSingle
		} else {
			mode = ModeNone
		}
	}
	if mode != ModeSingle && mode != ModeMultiple && mode != ModeNone {
		return nil, fmt.Errorf("selection_mode 必须是 single/multiple/none")
	}

	minSelections := 0
	maxSelections := 0
	switch mode {
	case ModeSingle:
		minSelections, maxSelections = 1, 1
	case ModeMultiple:
		minSelections = 1
		if len(options) > 0 {
			maxSelections = len(options)
		}
	case ModeNone:
		minSelections, maxSelections = 0, 0
	}
	if v, ok := args["min_selections"].(float64); ok {
		minSelections = int(v)
	}
	if v, ok := args["max_selections"].(float64); ok {
		maxSelections = int(v)
	}

	allowCustom := true
	if v, ok := args["allow_custom"].(bool); ok {
		allowCustom = v
	}
	allowSkip := true
	if v, ok := args["allow_skip"].(bool); ok {
		allowSkip = v
	}
	maxCustomLength := 500
	if v, ok := args["max_custom_length"].(float64); ok {
		maxCustomLength = int(v)
	}

	// NONE 模式必须允许自定义输入。
	if mode == ModeNone && !allowCustom {
		return nil, fmt.Errorf("NONE 模式必须允许自定义输入")
	}
	if minSelections > maxSelections {
		return nil, fmt.Errorf("min_selections 不能大于 max_selections")
	}

	return &ChatQuestion{
		QuestionID:      "q_" + uuid.NewString()[:16],
		Title:           title,
		Description:     description,
		SelectionMode:   mode,
		Options:         options,
		AllowCustom:     allowCustom,
		AllowSkip:       allowSkip,
		MinSelections:   minSelections,
		MaxSelections:   maxSelections,
		MaxCustomLength: maxCustomLength,
		ExpiresAt:       time.Now().UTC().Add(QuestionTTL),
	}, nil
}

// ValidateAnswer 校验选项归属、选择数量、自定义输入和跳过权限。
func ValidateAnswer(q *ChatQuestion, answer *QuestionAnswer) error {
	if answer.Skipped {
		if !q.AllowSkip {
			return NewFlowError("该问题不允许跳过", 422)
		}
		return nil
	}
	validValues := make(map[string]struct{}, len(q.Options))
	for _, option := range q.Options {
		validValues[option.Value] = struct{}{}
	}
	var invalid []string
	for _, value := range answer.SelectedValues {
		if _, ok := validValues[value]; !ok {
			invalid = append(invalid, value)
		}
	}
	if len(invalid) > 0 {
		return NewFlowError(fmt.Sprintf("包含不属于该问题的选项: %s", joinStrings(invalid, ", ")), 422)
	}
	selectedCount := len(answer.SelectedValues)
	if selectedCount > q.MaxSelections {
		return NewFlowError(fmt.Sprintf("最多选择 %d 个选项", q.MaxSelections), 422)
	}
	customText := trimSpace(answer.CustomText)
	if customText != "" {
		if !q.AllowCustom {
			return NewFlowError("该问题不允许自定义输入", 422)
		}
		if len([]rune(customText)) > q.MaxCustomLength {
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
	return expiresAt.Before(time.Now().UTC()) || expiresAt.Equal(time.Now().UTC())
}

// AnswerToolPayload 把答案转换为回传模型的 tool 结果。
func AnswerToolPayload(answer *QuestionAnswer) string {
	b, _ := json.Marshal(map[string]interface{}{
		"selected_values": answer.SelectedValues,
		"custom_text":     trimSpace(answer.CustomText),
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

func trimSpace(s string) string {
	start, end := 0, len(s)
	for start < end && isSpaceByte(s[start]) {
		start++
	}
	for end > start && isSpaceByte(s[end-1]) {
		end--
	}
	return s[start:end]
}

func isSpaceByte(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r'
}

func joinStrings(items []string, sep string) string {
	out := ""
	for i, item := range items {
		if i > 0 {
			out += sep
		}
		out += item
	}
	return out
}
