package llm

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// OpenAIClient OpenAI 兼容客户端
type OpenAIClient struct {
	config     Config
	httpClient *http.Client
}

// NewOpenAIClient 创建 OpenAI 客户端
func NewOpenAIClient(cfg Config) *OpenAIClient {
	return &OpenAIClient{
		config: cfg,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

// openAIRequest OpenAI API 请求格式
type openAIRequest struct {
	Model       string            `json:"model"`
	Messages    []openAIMessage   `json:"messages"`
	Temperature float64           `json:"temperature,omitempty"`
	MaxTokens   int               `json:"max_tokens,omitempty"`
	Stream      bool              `json:"stream,omitempty"`
	Tools       []openAITool      `json:"tools,omitempty"`
}

type openAIMessage struct {
	Role       string              `json:"role"`
	Content    string              `json:"content"`
	Name       string              `json:"name,omitempty"`
	ToolCallID string              `json:"tool_call_id,omitempty"`
	ToolCalls  []openAIToolCall    `json:"tool_calls,omitempty"`
}

type openAIToolCall struct {
	ID       string            `json:"id"`
	Type     string            `json:"type"`
	Function openAIFunction    `json:"function"`
}

type openAIFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type openAITool struct {
	Type     string                 `json:"type"`
	Function map[string]interface{} `json:"function"`
}

// openAIResponse OpenAI API 响应格式
type openAIResponse struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index   int `json:"index"`
		Message struct {
			Role      string           `json:"role"`
			Content   string           `json:"content"`
			ToolCalls []openAIToolCall `json:"tool_calls,omitempty"`
		} `json:"message"`
		FinishReason string `json:"finish_reason"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

// openAIStreamChunk OpenAI 流式响应块
type openAIStreamChunk struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	Model   string `json:"model"`
	Choices []struct {
		Index int `json:"index"`
		Delta struct {
			Role      string           `json:"role,omitempty"`
			Content   string           `json:"content,omitempty"`
			ToolCalls []struct {
				Index    int    `json:"index"`
				ID       string `json:"id,omitempty"`
				Type     string `json:"type,omitempty"`
				Function struct {
					Name      string `json:"name,omitempty"`
					Arguments string `json:"arguments,omitempty"`
				} `json:"function,omitempty"`
			} `json:"tool_calls,omitempty"`
		} `json:"delta"`
		FinishReason string `json:"finish_reason,omitempty"`
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage,omitempty"`
}

func (c *OpenAIClient) buildRequest(req Request) openAIRequest {
	messages := make([]openAIMessage, len(req.Messages))
	for i, msg := range req.Messages {
		messages[i] = openAIMessage{
			Role:       string(msg.Role),
			Content:    msg.Content,
			Name:       msg.Name,
			ToolCallID: msg.ToolCallID,
		}
	}

	apiReq := openAIRequest{
		Model:       c.config.Model,
		Messages:    messages,
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		Stream:      req.Stream,
	}

	if c.config.Temperature > 0 && req.Temperature == 0 {
		apiReq.Temperature = c.config.Temperature
	}

	// 转换工具定义
	if len(req.Tools) > 0 {
		apiReq.Tools = make([]openAITool, len(req.Tools))
		for i, tool := range req.Tools {
			apiReq.Tools[i] = openAITool{
				Type: tool.Type,
				Function: map[string]interface{}{
					"name":        tool.Function.Name,
					"description": tool.Function.Description,
					"parameters":  tool.Function.Parameters,
				},
			}
		}
	}

	return apiReq
}

func (c *OpenAIClient) Invoke(ctx context.Context, req Request) (*Response, error) {
	apiReq := c.buildRequest(req)
	apiReq.Stream = false

	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	endpoint := strings.TrimSuffix(c.config.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.config.APIKey)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	var apiResp openAIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return c.parseResponse(apiResp), nil
}

func (c *OpenAIClient) parseResponse(apiResp openAIResponse) *Response {
	resp := &Response{
		Model: apiResp.Model,
		Usage: Usage{
			InputTokens:  apiResp.Usage.PromptTokens,
			OutputTokens: apiResp.Usage.CompletionTokens,
			TotalTokens:  apiResp.Usage.TotalTokens,
		},
	}

	if len(apiResp.Choices) > 0 {
		choice := apiResp.Choices[0]
		resp.Content = choice.Message.Content
		resp.FinishReason = choice.FinishReason

		// 解析工具调用
		if len(choice.Message.ToolCalls) > 0 {
			resp.ToolCalls = make([]ToolCall, len(choice.Message.ToolCalls))
			for i, tc := range choice.Message.ToolCalls {
				var args map[string]interface{}
				json.Unmarshal([]byte(tc.Function.Arguments), &args)
				resp.ToolCalls[i] = ToolCall{
					ID:   tc.ID,
					Type: tc.Type,
					Function: ToolFunction{
						Name:      tc.Function.Name,
						Arguments: args,
					},
				}
			}
		}
	}

	return resp
}

func (c *OpenAIClient) Stream(ctx context.Context, req Request) (<-chan StreamEvent, error) {
	apiReq := c.buildRequest(req)
	apiReq.Stream = true

	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	endpoint := strings.TrimSuffix(c.config.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.config.APIKey)
	httpReq.Header.Set("Accept", "text/event-stream")

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		return nil, fmt.Errorf("API error %d: %s", resp.StatusCode, string(body))
	}

	ch := make(chan StreamEvent, 10)
	go c.readStream(resp.Body, ch)

	return ch, nil
}

func (c *OpenAIClient) readStream(body io.ReadCloser, ch chan<- StreamEvent) {
	defer close(ch)
	defer body.Close()

	scanner := bufio.NewScanner(body)
	toolCallBuilders := make(map[int]*toolCallBuilder)

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}

		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var chunk openAIStreamChunk
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}

		if len(chunk.Choices) == 0 {
			continue
		}

		choice := chunk.Choices[0]
		event := StreamEvent{Model: chunk.Model}

		// 文本内容
		if choice.Delta.Content != "" {
			event.Text = choice.Delta.Content
		}

		// 工具调用增量
		for _, tc := range choice.Delta.ToolCalls {
			builder := toolCallBuilders[tc.Index]
			if builder == nil {
				builder = &toolCallBuilder{}
				toolCallBuilders[tc.Index] = builder
			}
			if tc.ID != "" {
				builder.id = tc.ID
			}
			if tc.Type != "" {
				builder.typ = tc.Type
			}
			if tc.Function.Name != "" {
				builder.name += tc.Function.Name
			}
			if tc.Function.Arguments != "" {
				builder.args += tc.Function.Arguments
			}
		}

		// Usage 信息
		if chunk.Usage != nil {
			event.Usage = &Usage{
				InputTokens:  chunk.Usage.PromptTokens,
				OutputTokens: chunk.Usage.CompletionTokens,
				TotalTokens:  chunk.Usage.TotalTokens,
			}
		}

		// 完成标志
		if choice.FinishReason != "" {
			event.Done = true
			// 组装完整的工具调用
			if len(toolCallBuilders) > 0 {
				event.ToolCalls = make([]ToolCall, 0, len(toolCallBuilders))
				for _, builder := range toolCallBuilders {
					var args map[string]interface{}
					json.Unmarshal([]byte(builder.args), &args)
					event.ToolCalls = append(event.ToolCalls, ToolCall{
						ID:   builder.id,
						Type: builder.typ,
						Function: ToolFunction{
							Name:      builder.name,
							Arguments: args,
						},
					})
				}
			}
		}

		ch <- event
	}
}

type toolCallBuilder struct {
	id   string
	typ  string
	name string
	args string
}

func (c *OpenAIClient) Complete(ctx context.Context, prompt string, system string) (*Response, error) {
	messages := []Message{{Role: RoleUser, Content: prompt}}
	if system != "" {
		messages = append([]Message{{Role: RoleSystem, Content: system}}, messages...)
	}
	return c.Invoke(ctx, Request{Messages: messages})
}

func (c *OpenAIClient) Close() error {
	c.httpClient.CloseIdleConnections()
	return nil
}

// AnthropicClient Anthropic Claude 客户端（占位）
type AnthropicClient struct {
	config Config
}

func NewAnthropicClient(cfg Config) *AnthropicClient {
	return &AnthropicClient{config: cfg}
}

func (c *AnthropicClient) Invoke(ctx context.Context, req Request) (*Response, error) {
	return nil, fmt.Errorf("Anthropic client not implemented yet")
}

func (c *AnthropicClient) Stream(ctx context.Context, req Request) (<-chan StreamEvent, error) {
	return nil, fmt.Errorf("Anthropic client not implemented yet")
}

func (c *AnthropicClient) Complete(ctx context.Context, prompt string, system string) (*Response, error) {
	return nil, fmt.Errorf("Anthropic client not implemented yet")
}

func (c *AnthropicClient) Close() error {
	return nil
}

// GeminiClient Google Gemini 客户端（占位）
type GeminiClient struct {
	config Config
}

func NewGeminiClient(cfg Config) *GeminiClient {
	return &GeminiClient{config: cfg}
}

func (c *GeminiClient) Invoke(ctx context.Context, req Request) (*Response, error) {
	return nil, fmt.Errorf("Gemini client not implemented yet")
}

func (c *GeminiClient) Stream(ctx context.Context, req Request) (<-chan StreamEvent, error) {
	return nil, fmt.Errorf("Gemini client not implemented yet")
}

func (c *GeminiClient) Complete(ctx context.Context, prompt string, system string) (*Response, error) {
	return nil, fmt.Errorf("Gemini client not implemented yet")
}

func (c *GeminiClient) Close() error {
	return nil
}
