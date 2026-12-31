// Package llm 提供 OpenAI 兼容的 LLM 客户端实现。
// 支持流式/非流式调用、工具调用（function calling）、多轮对话。
// 不访问数据库、不调用外部检索，仅负责与 LLM API 通信。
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

// ---------- OpenAI 客户端 ----------

// OpenAIClient 实现 Client 接口的 OpenAI 兼容客户端。
// 兼容所有遵循 OpenAI Chat Completions API 格式的端点（如 vLLM、Together AI）。
// 每个实例维护独立的 HTTP 客户端与连接池，支持并发调用。
type OpenAIClient struct {
	config     Config       // API 配置（BaseURL、APIKey、Model 等）
	httpClient *http.Client // 复用连接池的 HTTP 客户端
}

// NewOpenAIClient 创建 OpenAI 兼容客户端。
// Timeout 从 cfg.Timeout 读取；若未设置则使用 http.Client 默认值（无超时）。
func NewOpenAIClient(cfg Config) *OpenAIClient {
	return &OpenAIClient{
		config: cfg,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

// ---------- OpenAI API 请求/响应结构 ----------

// openAIRequest 对应 OpenAI Chat Completions API 的请求体。
type openAIRequest struct {
	Model         string               `json:"model"`                    // 模型名称
	Messages      []openAIMessage      `json:"messages"`                 // 对话消息列表
	Temperature   float64              `json:"temperature,omitempty"`    // 采样温度 [0, 2]
	MaxTokens     int                  `json:"max_tokens,omitempty"`     // 最大生成 token 数
	Stream        bool                 `json:"stream,omitempty"`         // 是否流式返回
	StreamOptions *openAIStreamOptions `json:"stream_options,omitempty"` // 流式选项：请求返回 token 用量
	Tools         []openAITool         `json:"tools,omitempty"`          // 工具定义列表（function calling）
}

// openAIStreamOptions 流式调用选项。
// IncludeUsage=true 时，服务商会在最后一个 chunk（choices 为空数组）返回 usage 统计。
type openAIStreamOptions struct {
	IncludeUsage bool `json:"include_usage"`
}

// openAIMessage 单条消息。
// 根据 role 不同，部分字段互斥：user/system 只有 content；assistant 可能带 tool_calls；tool 必须带 tool_call_id。
type openAIMessage struct {
	Role       string           `json:"role"`                   // 角色：system/user/assistant/tool
	Content    any              `json:"content"`                // 消息文本内容
	Name       string           `json:"name,omitempty"`         // 可选的发送者名称（用于多用户场景）
	ToolCallID string           `json:"tool_call_id,omitempty"` // role=tool 时必填，对应 assistant 消息中的 tool_call.id
	ToolCalls  []openAIToolCall `json:"tool_calls,omitempty"`   // role=assistant 时可带的工具调用列表
}

// openAIToolCall assistant 发起的单次工具调用。
type openAIToolCall struct {
	ID       string         `json:"id"`       // 工具调用唯一 ID，tool 消息需引用此 ID
	Type     string         `json:"type"`     // 类型，当前只支持 "function"
	Function openAIFunction `json:"function"` // 函数名与参数
}

// openAIFunction 工具调用的函数部分。
type openAIFunction struct {
	Name      string `json:"name"`      // 函数名
	Arguments string `json:"arguments"` // JSON 格式的参数字符串
}

// openAITool 工具定义（function calling schema）。
type openAITool struct {
	Type     string                 `json:"type"`     // 类型，当前只支持 "function"
	Function map[string]interface{} `json:"function"` // 函数定义：name、description、parameters（JSON Schema）
}

// openAIResponse 非流式调用的完整响应。
type openAIResponse struct {
	ID      string `json:"id"`      // 响应唯一 ID
	Object  string `json:"object"`  // 对象类型，固定为 "chat.completion"
	Created int64  `json:"created"` // Unix 时间戳
	Model   string `json:"model"`   // 实际使用的模型名
	Choices []struct {
		Index   int `json:"index"` // 候选索引（通常只有 1 个）
		Message struct {
			Role      string           `json:"role"`                 // 角色，通常为 "assistant"
			Content   string           `json:"content"`              // 生成的文本内容
			ToolCalls []openAIToolCall `json:"tool_calls,omitempty"` // 工具调用列表
		} `json:"message"`
		FinishReason string `json:"finish_reason"` // 结束原因：stop/length/tool_calls/content_filter
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`     // 输入 token 数
		CompletionTokens int `json:"completion_tokens"` // 输出 token 数
		TotalTokens      int `json:"total_tokens"`      // 总 token 数
	} `json:"usage"`
}

// openAIStreamChunk 流式调用的单个数据块（SSE 格式）。
// 与非流式响应的主要区别：Choices 中是 Delta（增量）而非完整 Message，Usage 只在最后一块出现。
type openAIStreamChunk struct {
	ID      string `json:"id"`      // 本次流的唯一 ID（所有块共享）
	Object  string `json:"object"`  // 对象类型，固定为 "chat.completion.chunk"
	Created int64  `json:"created"` // Unix 时间戳
	Model   string `json:"model"`   // 实际使用的模型名
	Choices []struct {
		Index int `json:"index"` // 候选索引
		Delta struct {
			Role      string `json:"role,omitempty"`    // 首块带角色，后续块为空
			Content   string `json:"content,omitempty"` // 本块新增的文本片段
			ToolCalls []struct {
				Index    int    `json:"index"`          // 工具调用在列表中的索引
				ID       string `json:"id,omitempty"`   // 首次出现时带 ID
				Type     string `json:"type,omitempty"` // 首次出现时带类型
				Function struct {
					Name      string `json:"name,omitempty"`      // 首次出现时带函数名
					Arguments string `json:"arguments,omitempty"` // 参数 JSON 的增量片段（需拼接）
				} `json:"function,omitempty"`
			} `json:"tool_calls,omitempty"` // 工具调用增量
		} `json:"delta"`
		FinishReason string `json:"finish_reason,omitempty"` // 最后一块带结束原因
	} `json:"choices"`
	Usage *struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage,omitempty"` // 只在最后一块出现
}

// ---------- 请求构建与调用 ----------

// buildRequest 将通用请求格式转换为 OpenAI API 格式。
// 自动从 Config 读取 Model 与 Temperature（请求未指定时）；工具调用的 Arguments 从 map 序列化为 JSON 字符串。
func (c *OpenAIClient) buildRequest(req Request) openAIRequest {
	messages := make([]openAIMessage, len(req.Messages))
	for i, msg := range req.Messages {
		oaiMsg := openAIMessage{
			Role:       string(msg.Role),
			Content:    msg.Content,
			Name:       msg.Name,
			ToolCallID: msg.ToolCallID,
		}

		if msg.ImageDataURL != "" && msg.Role == RoleUser {
			oaiMsg.Content = []map[string]any{{"type": "text", "text": msg.Content}, {"type": "image_url", "image_url": map[string]string{"url": msg.ImageDataURL}}}
		}
		// 转换工具调用（assistant 消息带 tool_calls 时）
		if len(msg.ToolCalls) > 0 {
			oaiMsg.ToolCalls = make([]openAIToolCall, len(msg.ToolCalls))
			for j, tc := range msg.ToolCalls {
				argsJSON, _ := json.Marshal(tc.Function.Arguments)
				oaiMsg.ToolCalls[j] = openAIToolCall{
					ID:   tc.ID,
					Type: tc.Type,
					Function: openAIFunction{
						Name:      tc.Function.Name,
						Arguments: string(argsJSON),
					},
				}
			}
		}

		messages[i] = oaiMsg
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

// Invoke 发起非流式调用，等待完整响应后返回。
// context 取消会立即中断 HTTP 请求；API 错误（非 200）包装为 error 返回。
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

// parseResponse 将 OpenAI API 响应转换为通用格式。
// 工具调用的 Arguments 从 JSON 字符串反序列化为 map；解析失败时 map 为空，不返回错误（降级处理）。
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

// Stream 发起流式调用，返回事件 channel 供调用方逐块读取。
// channel 在流结束或出错时关闭；调用方应一直读到 channel 关闭，否则会泄漏 goroutine。
// HTTP 错误（非 200）在调用时立即返回，不会返回 channel。
func (c *OpenAIClient) Stream(ctx context.Context, req Request) (<-chan StreamEvent, error) {
	apiReq := c.buildRequest(req)
	apiReq.Stream = true
	apiReq.StreamOptions = &openAIStreamOptions{IncludeUsage: true}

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

// readStream 在独立 goroutine 中读取 SSE 流，解析并发送到 channel。
// 工具调用以增量形式到达（Arguments 分多块），用 toolCallBuilder 按 index 拼接，在 Done 事件中组装完整结构。
// 解析失败的块会被跳过，不中断流；流结束后关闭 channel 与 body。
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
			// 开启 include_usage 后，最后一块只带 usage、choices 为空数组，不能跳过
			if chunk.Usage != nil {
				ch <- StreamEvent{
					Model: chunk.Model,
					Usage: &Usage{
						InputTokens:  chunk.Usage.PromptTokens,
						OutputTokens: chunk.Usage.CompletionTokens,
						TotalTokens:  chunk.Usage.TotalTokens,
					},
				}
			}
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

// toolCallBuilder 拼接流式响应中的工具调用增量。
// Arguments 以 JSON 字符串片段形式分批到达，需要完整拼接后才能反序列化。
type toolCallBuilder struct {
	id   string // 工具调用 ID
	typ  string // 类型（通常为 "function"）
	name string // 函数名
	args string // 参数 JSON 字符串（增量拼接）
}

// Complete 便捷方法：单轮对话，返回完整响应。
// 自动将 system 消息（若非空）插入为首条消息。
func (c *OpenAIClient) Complete(ctx context.Context, prompt string, system string) (*Response, error) {
	messages := []Message{{Role: RoleUser, Content: prompt}}
	if system != "" {
		messages = append([]Message{{Role: RoleSystem, Content: system}}, messages...)
	}
	return c.Invoke(ctx, Request{Messages: messages})
}

// Close 关闭空闲连接，释放资源。
// OpenAI 客户端无需显式关闭，调用此方法仅为实现 Client 接口并清理连接池。
func (c *OpenAIClient) Close() error {
	c.httpClient.CloseIdleConnections()
	return nil
}

// ---------- 协议工厂 ----------
//
// 模型管理模块按 API 协议（而非服务商名）创建客户端：
// 同一协议的端点（官方 API / 各家网关 / BigModel 的 anthropic 兼容端点等）行为一致。
// protocol 取值：openai | openai_responses | anthropic | gemini
func NewProtocolClient(protocol string, cfg Config) (Client, error) {
	switch strings.ToLower(strings.ReplaceAll(protocol, "-", "_")) {
	case "openai", "openai_chat", "openai_compatible", "":
		return NewOpenAIClient(cfg), nil
	case "anthropic", "anthropic_messages":
		return NewAnthropicClient(cfg), nil
	case "gemini":
		return NewGeminiClient(cfg), nil
	default:
		return nil, fmt.Errorf("unsupported api protocol: %s", protocol)
	}
}

// ---------- Gemini 客户端（占位） ----------

// GeminiClient Google Gemini 客户端占位实现。
// 当前未实现，所有方法返回 "not implemented" 错误。
type GeminiClient struct {
	config Config
}

// NewGeminiClient 创建 Gemini 客户端（占位）。
func NewGeminiClient(cfg Config) *GeminiClient {
	return &GeminiClient{config: cfg}
}

// Invoke 占位方法，当前未实现。
func (c *GeminiClient) Invoke(ctx context.Context, req Request) (*Response, error) {
	return nil, fmt.Errorf("Gemini client not implemented yet")
}

// Stream 占位方法，当前未实现。
func (c *GeminiClient) Stream(ctx context.Context, req Request) (<-chan StreamEvent, error) {
	return nil, fmt.Errorf("Gemini client not implemented yet")
}

// Complete 占位方法，当前未实现。
func (c *GeminiClient) Complete(ctx context.Context, prompt string, system string) (*Response, error) {
	return nil, fmt.Errorf("Gemini client not implemented yet")
}

// Close 占位方法，无需清理。
func (c *GeminiClient) Close() error {
	return nil
}
