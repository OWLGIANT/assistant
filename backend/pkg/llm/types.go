package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
)

// MessageRole 消息角色
type MessageRole string

const (
	RoleSystem    MessageRole = "system"
	RoleUser      MessageRole = "user"
	RoleAssistant MessageRole = "assistant"
	RoleTool      MessageRole = "tool"
)

// Message LLM 消息
type Message struct {
	ImageDataURL string      `json:"-"`
	Role         MessageRole `json:"role"`
	Content      string      `json:"content"`
	Name         string      `json:"name,omitempty"`         // 工具调用时的函数名
	ToolCallID   string      `json:"tool_call_id,omitempty"` // 工具响应时的调用ID
	ToolCalls    []ToolCall  `json:"tool_calls,omitempty"`   // 助手消息携带的工具调用指令
}

// ToolCall 工具调用
type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"` // "function"
	Function ToolFunction `json:"function"`
}

// ToolFunction 工具函数
type ToolFunction struct {
	Name      string                 `json:"name"`
	Arguments map[string]interface{} `json:"arguments"`
}

// Tool 工具定义
type Tool struct {
	Type     string     `json:"type"` // "function"
	Function ToolSchema `json:"function"`
}

// ToolSchema 工具模式
type ToolSchema struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// Request LLM 请求
type Request struct {
	Messages    []Message `json:"messages"`
	Tools       []Tool    `json:"tools,omitempty"`
	Temperature float64   `json:"temperature,omitempty"`
	MaxTokens   int       `json:"max_tokens,omitempty"`
	Stream      bool      `json:"stream,omitempty"`
}

// Response LLM 响应
type Response struct {
	Content      string     `json:"content"`
	ToolCalls    []ToolCall `json:"tool_calls,omitempty"`
	Usage        Usage      `json:"usage"`
	Model        string     `json:"model"`
	FinishReason string     `json:"finish_reason,omitempty"`
}

// Usage Token 用量
type Usage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

// StreamEvent 流式事件
type StreamEvent struct {
	Text      string     `json:"text,omitempty"`
	ToolCalls []ToolCall `json:"tool_calls,omitempty"`
	Usage     *Usage     `json:"usage,omitempty"`
	Model     string     `json:"model,omitempty"`
	Done      bool       `json:"done"`
}

// Config LLM 配置
type Config struct {
	Provider           string
	Model              string
	APIKey             string
	BaseURL            string
	Temperature        float64
	Timeout            time.Duration
	StreamTotalTimeout time.Duration
	MaxRetries         int
}

// Client LLM 客户端接口
type Client interface {
	// Invoke 非流式调用
	Invoke(ctx context.Context, req Request) (*Response, error)

	// Stream 流式调用
	Stream(ctx context.Context, req Request) (<-chan StreamEvent, error)

	// Complete 便捷方法：单轮文本补全
	Complete(ctx context.Context, prompt string, system string) (*Response, error)

	// Close 关闭客户端
	Close() error
}

// NewClient 创建 LLM 客户端
func NewClient(cfg *config.Settings) (Client, error) {
	llmConfig := Config{
		Provider:           cfg.LLMProvider,
		Model:              cfg.LLMModel,
		APIKey:             cfg.LLMAPIKey,
		BaseURL:            cfg.LLMBaseURL,
		Temperature:        cfg.LLMTemperature,
		Timeout:            time.Duration(cfg.LLMTimeout * float64(time.Second)),
		StreamTotalTimeout: time.Duration(cfg.LLMStreamTotalTimeout * float64(time.Second)),
		MaxRetries:         cfg.LLMMaxRetries,
	}

	// 检查配置
	if llmConfig.BaseURL == "" || llmConfig.Model == "" {
		return &MockClient{}, nil // 返回 Mock 客户端
	}

	// 根据 provider 创建对应客户端
	provider := strings.ToLower(strings.ReplaceAll(llmConfig.Provider, "-", "_"))

	switch provider {
	case "openai", "openai_compatible":
		return NewOpenAIClient(llmConfig), nil
	case "anthropic":
		return NewAnthropicClient(llmConfig), nil
	case "gemini":
		return NewGeminiClient(llmConfig), nil
	default:
		return nil, fmt.Errorf("unsupported LLM provider: %s", llmConfig.Provider)
	}
}

// MockClient 模拟客户端（用于未配置 LLM 时）
type MockClient struct{}

func (c *MockClient) Invoke(ctx context.Context, req Request) (*Response, error) {
	return &Response{
		Content: "这是一个占位回复。请配置 LLM API Key 以启用真实的 AI 对话功能。",
		Usage: Usage{
			InputTokens:  0,
			OutputTokens: 0,
			TotalTokens:  0,
		},
		Model:        "mock",
		FinishReason: "stop",
	}, nil
}

func (c *MockClient) Stream(ctx context.Context, req Request) (<-chan StreamEvent, error) {
	ch := make(chan StreamEvent, 1)
	go func() {
		defer close(ch)
		ch <- StreamEvent{
			Text: "这是一个占位回复。请配置 LLM API Key 以启用真实的 AI 对话功能。",
			Done: true,
		}
	}()
	return ch, nil
}

func (c *MockClient) Complete(ctx context.Context, prompt string, system string) (*Response, error) {
	messages := []Message{{Role: RoleUser, Content: prompt}}
	if system != "" {
		messages = append([]Message{{Role: RoleSystem, Content: system}}, messages...)
	}
	return c.Invoke(ctx, Request{Messages: messages})
}

func (c *MockClient) Close() error {
	return nil
}

// IsConfigured 检查 LLM 是否已配置
func IsConfigured(cfg *config.Settings) bool {
	return cfg.LLMBaseURL != "" && cfg.LLMModel != "" && cfg.LLMAPIKey != ""
}

// TextMessage 创建文本消息
func TextMessage(role MessageRole, content string) Message {
	return Message{Role: role, Content: content}
}

// SystemMessage 创建系统消息
func SystemMessage(content string) Message {
	return TextMessage(RoleSystem, content)
}

// UserMessage 创建用户消息
func UserMessage(content string) Message {
	return TextMessage(RoleUser, content)
}

// AssistantMessage 创建助手消息
func AssistantMessage(content string) Message {
	return TextMessage(RoleAssistant, content)
}

// ToolResultMessage 创建工具结果消息
func ToolResultMessage(toolCallID, content string) Message {
	return Message{
		Role:       RoleTool,
		Content:    content,
		ToolCallID: toolCallID,
	}
}

// ParseToolArguments 解析工具参数
func ParseToolArguments(argsJSON string) (map[string]interface{}, error) {
	var args map[string]interface{}
	if err := json.Unmarshal([]byte(argsJSON), &args); err != nil {
		return nil, err
	}
	return args, nil
}

// ReadStream 从流式通道读取完整响应
func ReadStream(ch <-chan StreamEvent) (*Response, error) {
	var fullText strings.Builder
	var toolCalls []ToolCall
	var usage *Usage
	var model string

	for event := range ch {
		if event.Text != "" {
			fullText.WriteString(event.Text)
		}
		if len(event.ToolCalls) > 0 {
			toolCalls = event.ToolCalls
		}
		if event.Usage != nil {
			usage = event.Usage
		}
		if event.Model != "" {
			model = event.Model
		}
	}

	resp := &Response{
		Content:   fullText.String(),
		ToolCalls: toolCalls,
		Model:     model,
	}
	if usage != nil {
		resp.Usage = *usage
	}

	return resp, nil
}

// StreamToWriter 将流式事件写入 Writer（用于 SSE）
func StreamToWriter(w io.Writer, ch <-chan StreamEvent) error {
	for event := range ch {
		data, err := json.Marshal(event)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "data: %s\n\n", data); err != nil {
			return err
		}
		if flusher, ok := w.(interface{ Flush() }); ok {
			flusher.Flush()
		}
	}
	return nil
}
