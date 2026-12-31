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

// ---------- Anthropic Messages 协议客户端 ----------
//
// 对接 Anthropic Messages API（/v1/messages），同样兼容所有遵循该协议的端点
// （如 BigModel 的 /api/anthropic、各类 Claude 网关）。
//
// 与 OpenAI 协议的关键差异：
//   - system 是顶层字段，不是消息列表的一员
//   - max_tokens 为必填字段
//   - 工具定义用 input_schema（非 parameters）；工具结果是 user 消息里的 tool_result 块
//   - 流式为事件流：usage 拆在 message_start（输入）与 message_delta（输出，累计值）两个事件里
//   - 鉴权头为 x-api-key + anthropic-version，而非 Bearer

const (
	anthropicVersion    = "2023-06-01"
	anthropicMaxTokens  = 4096 // 未指定 max_tokens 时的默认值（该字段为协议必填）
	anthropicMaxTemp    = 1.0  // Anthropic 温度上限
	defaultAnthropicURL = "https://api.anthropic.com"
)

// AnthropicClient 实现 Client 接口的 Anthropic Messages 客户端。
type AnthropicClient struct {
	config     Config
	httpClient *http.Client
}

// NewAnthropicClient 创建 Anthropic Messages 客户端。
func NewAnthropicClient(cfg Config) *AnthropicClient {
	if cfg.BaseURL == "" {
		cfg.BaseURL = defaultAnthropicURL
	}
	return &AnthropicClient{
		config: cfg,
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
		},
	}
}

// ---------- 请求/响应结构 ----------

// anthropicRequest Messages API 请求体。
type anthropicRequest struct {
	Model       string                `json:"model"`
	MaxTokens   int                   `json:"max_tokens"`
	System      string                `json:"system,omitempty"`
	Messages    []anthropicMessage    `json:"messages"`
	Tools       []anthropicTool       `json:"tools,omitempty"`
	ToolChoice  *anthropicToolChoice  `json:"tool_choice,omitempty"`
	Temperature float64               `json:"temperature,omitempty"`
	Stream      bool                  `json:"stream,omitempty"`
}

// anthropicMessage 单条消息：content 为块列表（文本块 / tool_use 块 / tool_result 块）。
type anthropicMessage struct {
	Role    string                 `json:"role"` // "user" | "assistant"
	Content []anthropicContentBlock `json:"content"`
}

// anthropicContentBlock 内容块：文本、工具调用（assistant）、工具结果（user）。
type anthropicContentBlock struct {
	Type      string                 `json:"type"` // "text" | "tool_use" | "tool_result"
	Text      string                 `json:"text,omitempty"`
	ID        string                 `json:"id,omitempty"`         // tool_use 块的调用 ID
	Name      string                 `json:"name,omitempty"`       // tool_use 块的函数名
	Input     map[string]interface{} `json:"input,omitempty"`      // tool_use 块的参数
	ToolUseID string                 `json:"tool_use_id,omitempty"` // tool_result 块对应的调用 ID
	Content   string                 `json:"content,omitempty"`     // tool_result 块的结果文本
	IsError   bool                   `json:"is_error,omitempty"`     // tool_result 是否为执行错误
}

// anthropicTool 工具定义。
type anthropicTool struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description,omitempty"`
	InputSchema map[string]interface{} `json:"input_schema"`
}

// anthropicToolChoice 工具选择策略。
type anthropicToolChoice struct {
	Type string `json:"type"` // "auto" | "any" | "tool"
	Name string `json:"name,omitempty"`
}

// anthropicResponse Messages API 非流式响应。
type anthropicResponse struct {
	ID         string                  `json:"id"`
	Model      string                  `json:"model"`
	Content    []anthropicContentBlock `json:"content"`
	StopReason string                  `json:"stop_reason"` // "end_turn" | "tool_use" | "max_tokens" | "stop_sequence"
	Usage      struct {
		InputTokens  int `json:"input_tokens"`
		OutputTokens int `json:"output_tokens"`
	} `json:"usage"`
}

// ---------- 通用调用 ----------

// buildEndpoint 根据 BaseURL 推导 /v1/messages 端点。
// 兼容三种写法：完整端点（.../v1/messages）、带 /v1 前缀、纯主机名。
func buildEndpoint(baseURL string) string {
	base := strings.TrimSuffix(baseURL, "/")
	if strings.HasSuffix(base, "/v1/messages") {
		return base
	}
	if strings.HasSuffix(base, "/v1") {
		return base + "/messages"
	}
	return base + "/v1/messages"
}

// buildRequest 将通用请求转换为 Anthropic Messages 格式。
// system 消息提升为顶层字段；工具结果消息转换为 user 消息中的 tool_result 块；
// 连续的 tool_result 归并进同一条 user 消息（协议要求 tool_result 必须紧跟工具调用轮）。
func (c *AnthropicClient) buildRequest(req Request) anthropicRequest {
	apiReq := anthropicRequest{
		Model:     c.config.Model,
		MaxTokens: anthropicMaxTokens,
	}

	if req.MaxTokens > 0 {
		apiReq.MaxTokens = req.MaxTokens
	}
	// Anthropic 温度范围 [0,1]，OpenAI 侧常用值可能超过，需截断
	temp := req.Temperature
	if temp == 0 {
		temp = c.config.Temperature
	}
	if temp > anthropicMaxTemp {
		temp = anthropicMaxTemp
	}
	apiReq.Temperature = temp

	// 工具定义转换
	for _, t := range req.Tools {
		apiReq.Tools = append(apiReq.Tools, anthropicTool{
			Name:        t.Function.Name,
			Description: t.Function.Description,
			InputSchema: t.Function.Parameters,
		})
	}

	// 消息转换：system 提升为顶层；tool 消息转 user 的 tool_result 块；相邻 tool_result 归并
	for _, msg := range req.Messages {
		switch msg.Role {
		case RoleSystem:
			if apiReq.System != "" {
				apiReq.System += "\n"
			}
			apiReq.System += msg.Content
		case RoleUser:
			apiReq.Messages = append(apiReq.Messages, anthropicMessage{
				Role:    "user",
				Content: []anthropicContentBlock{{Type: "text", Text: msg.Content}},
			})
		case RoleAssistant:
			blocks := []anthropicContentBlock{}
			if msg.Content != "" {
				blocks = append(blocks, anthropicContentBlock{Type: "text", Text: msg.Content})
			}
			for _, tc := range msg.ToolCalls {
				blocks = append(blocks, anthropicContentBlock{
					Type:  "tool_use",
					ID:    tc.ID,
					Name:  tc.Function.Name,
					Input: tc.Function.Arguments,
				})
			}
			if len(blocks) == 0 {
				blocks = append(blocks, anthropicContentBlock{Type: "text", Text: ""})
			}
			apiReq.Messages = append(apiReq.Messages, anthropicMessage{Role: "assistant", Content: blocks})
		case RoleTool:
			// 工具结果：转为 user 消息的 tool_result 块；连续 tool_result 归并到同一条消息
			resultBlock := anthropicContentBlock{
				Type:      "tool_result",
				ToolUseID: msg.ToolCallID,
				Content:   msg.Content,
			}
			if n := len(apiReq.Messages); n > 0 && apiReq.Messages[n-1].Role == "user" && len(apiReq.Messages[n-1].Content) > 0 && apiReq.Messages[n-1].Content[0].Type == "tool_result" {
				apiReq.Messages[n-1].Content = append(apiReq.Messages[n-1].Content, resultBlock)
			} else {
				apiReq.Messages = append(apiReq.Messages, anthropicMessage{
					Role:    "user",
					Content: []anthropicContentBlock{resultBlock},
				})
			}
		}
	}

	// 消息列表必须以 user 开头（协议要求）；首位是 assistant 时补一条占位 user 消息
	if len(apiReq.Messages) > 0 && apiReq.Messages[0].Role == "assistant" {
		apiReq.Messages = append([]anthropicMessage{{
			Role:    "user",
			Content: []anthropicContentBlock{{Type: "text", Text: "(continue)"}},
		}}, apiReq.Messages...)
	}

	return apiReq
}

// doRequest 发送 HTTP 请求并处理错误响应。
func (c *AnthropicClient) doRequest(ctx context.Context, body []byte) (*http.Response, error) {
	endpoint := buildEndpoint(c.config.BaseURL)
	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("x-api-key", c.config.APIKey)
	httpReq.Header.Set("anthropic-version", anthropicVersion)

	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		respBody, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		// 尽量提取服务商返回的原始错误信息
		var errResp struct {
			Error struct {
				Type    string `json:"type"`
				Message string `json:"message"`
			} `json:"error"`
		}
		if json.Unmarshal(respBody, &errResp) == nil && errResp.Error.Message != "" {
			return nil, fmt.Errorf("anthropic api %d: %s", resp.StatusCode, errResp.Error.Message)
		}
		return nil, fmt.Errorf("anthropic api %d: %s", resp.StatusCode, string(respBody))
	}
	return resp, nil
}

// Invoke 发起非流式调用。
func (c *AnthropicClient) Invoke(ctx context.Context, req Request) (*Response, error) {
	apiReq := c.buildRequest(req)
	apiReq.Stream = false

	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	resp, err := c.doRequest(ctx, body)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	var apiResp anthropicResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return c.toResponse(&apiResp), nil
}

// toResponse 将协议响应转换为通用 Response。
func (c *AnthropicClient) toResponse(apiResp *anthropicResponse) *Response {
	resp := &Response{
		Model: apiResp.Model,
		Usage: Usage{
			InputTokens:  apiResp.Usage.InputTokens,
			OutputTokens: apiResp.Usage.OutputTokens,
			TotalTokens:  apiResp.Usage.InputTokens + apiResp.Usage.OutputTokens,
		},
	}

	var parts []string
	for _, block := range apiResp.Content {
		switch block.Type {
		case "text":
			parts = append(parts, block.Text)
		case "tool_use":
			resp.ToolCalls = append(resp.ToolCalls, ToolCall{
				ID:   block.ID,
				Type: "function",
				Function: ToolFunction{
					Name:      block.Name,
					Arguments: block.Input,
				},
			})
		}
	}
	resp.Content = strings.Join(parts, "")
	resp.FinishReason = mapStopReason(apiResp.StopReason)
	return resp
}

// mapStopReason 将 Anthropic stop_reason 映射为通用结束原因。
func mapStopReason(reason string) string {
	switch reason {
	case "tool_use":
		return "tool_calls"
	case "max_tokens":
		return "length"
	case "end_turn", "stop_sequence":
		return "stop"
	default:
		return reason
	}
}

// Stream 发起流式调用，返回事件 channel。
// 事件顺序：message_start(输入 tokens) → content_block_* (文本/工具增量) → message_delta(输出 tokens, stop_reason) → message_stop。
func (c *AnthropicClient) Stream(ctx context.Context, req Request) (<-chan StreamEvent, error) {
	apiReq := c.buildRequest(req)
	apiReq.Stream = true

	body, err := json.Marshal(apiReq)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	resp, err := c.doRequest(ctx, body)
	if err != nil {
		return nil, err
	}

	ch := make(chan StreamEvent, 10)
	go c.readStream(resp.Body, ch)
	return ch, nil
}

// ---------- 流式解析 ----------

// SSE 事件负载结构（按 type 字段区分）。
type anthropicSSEEvent struct {
	Type string `json:"type"` // message_start | content_block_start | content_block_delta | content_block_stop | message_delta | message_stop | ping | error

	Message *struct {
		Model string `json:"model"`
		Usage struct {
			InputTokens  int `json:"input_tokens"`
			OutputTokens int `json:"output_tokens"`
		} `json:"usage"`
	} `json:"message"`

	Index       int `json:"index"`
	ContentBlock *struct {
		Type  string `json:"type"` // "text" | "tool_use"
		ID    string `json:"id"`
		Name  string `json:"name"`
	} `json:"content_block"`

	Delta *struct {
		Type        string `json:"type"` // "text_delta" | "input_json_delta"
		Text        string `json:"text,omitempty"`
		PartialJSON string `json:"partial_json,omitempty"`
		StopReason  string `json:"stop_reason,omitempty"` // message_delta 事件携带
	} `json:"delta"`

	Usage *struct {
		OutputTokens int `json:"output_tokens"` // message_delta 携带，累计值
	} `json:"usage"`

	Error *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	} `json:"error"`
}

// anthropicToolBuilder 拼接流式工具调用（input_json_delta 分块到达）。
type anthropicToolBuilder struct {
	id    string
	name  string
	json  string
}

// readStream 读取 SSE 事件流，转换为通用 StreamEvent 发送到 channel。
func (c *AnthropicClient) readStream(body io.ReadCloser, ch chan<- StreamEvent) {
	defer close(ch)
	defer body.Close()

	scanner := bufio.NewScanner(body)
	toolBuilders := make(map[int]*anthropicToolBuilder) // 按 content block index
	inputTokens := 0
	model := ""

	send := func(ev StreamEvent) {
		ev.Model = model
		ch <- ev
	}

	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		data := strings.TrimPrefix(line, "data: ")
		if data == "[DONE]" {
			break
		}

		var ev anthropicSSEEvent
		if err := json.Unmarshal([]byte(data), &ev); err != nil {
			continue
		}

		switch ev.Type {
		case "ping":
			continue

		case "error":
			if ev.Error != nil {
				send(StreamEvent{Done: true})
				return
			}

		case "message_start":
			if ev.Message != nil {
				if ev.Message.Model != "" {
					model = ev.Message.Model
				}
				inputTokens = ev.Message.Usage.InputTokens
			}

		case "content_block_start":
			if ev.ContentBlock != nil && ev.ContentBlock.Type == "tool_use" {
				toolBuilders[ev.Index] = &anthropicToolBuilder{
					id:   ev.ContentBlock.ID,
					name: ev.ContentBlock.Name,
				}
			}

		case "content_block_delta":
			if ev.Delta == nil {
				continue
			}
			switch ev.Delta.Type {
			case "text_delta":
				if ev.Delta.Text != "" {
					send(StreamEvent{Text: ev.Delta.Text})
				}
			case "input_json_delta":
				if builder := toolBuilders[ev.Index]; builder != nil {
					builder.json += ev.Delta.PartialJSON
				}
			}

		case "content_block_stop":
			// 工具块结束：组装完整调用并发送
			if builder := toolBuilders[ev.Index]; builder != nil {
				var args map[string]interface{}
				if builder.json != "" {
					json.Unmarshal([]byte(builder.json), &args)
				}
				if args == nil {
					args = map[string]interface{}{}
				}
				send(StreamEvent{
					ToolCalls: []ToolCall{{
						ID:   builder.id,
						Type: "function",
						Function: ToolFunction{
							Name:      builder.name,
							Arguments: args,
						},
					}},
				})
				delete(toolBuilders, ev.Index)
			}

		case "message_delta":
			// 输出 tokens（累计终值）+ 结束原因
			outputTokens := 0
			if ev.Usage != nil {
				outputTokens = ev.Usage.OutputTokens
			}
			event := StreamEvent{
				Usage: &Usage{
					InputTokens:  inputTokens,
					OutputTokens: outputTokens,
					TotalTokens:  inputTokens + outputTokens,
				},
			}
			if ev.Delta != nil && ev.Delta.StopReason != "" {
				event.Done = true
			}
			send(event)

		case "message_stop":
			send(StreamEvent{Done: true})
			return
		}
	}
}

// Complete 便捷方法：单轮对话，返回完整响应。
func (c *AnthropicClient) Complete(ctx context.Context, prompt string, system string) (*Response, error) {
	messages := []Message{{Role: RoleUser, Content: prompt}}
	if system != "" {
		messages = append([]Message{{Role: RoleSystem, Content: system}}, messages...)
	}
	return c.Invoke(ctx, Request{Messages: messages})
}

// Close 关闭空闲连接，释放资源。
func (c *AnthropicClient) Close() error {
	c.httpClient.CloseIdleConnections()
	return nil
}
