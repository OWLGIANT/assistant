// Package tool 博查搜索 MCP 客户端：通过官方 Streamable HTTP 端点执行网页搜索。
// 最小 JSON-RPC/MCP 实现：initialize → notifications/initialized → tools/call。
package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

// MCPStreamableClient 博查 MCP 最小客户端（每次调用建立短会话）。
type MCPStreamableClient struct {
	URL     string
	APIKey  string
	Timeout time.Duration
}

type mcpRPCRequest struct {
	JSONRPC string        `json:"jsonrpc"`
	ID      int64         `json:"id"`
	Method  string        `json:"method"`
	Params  interface{}   `json:"params,omitempty"`
}

type mcpRPCResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      int64           `json:"id"`
	Result  json.RawMessage `json:"result,omitempty"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

// post 发送一次 JSON-RPC 请求并携带 Mcp-Session-Id（如有）。
func (c *MCPStreamableClient) post(ctx context.Context, sessionID string, payload interface{}) (json.RawMessage, string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", c.URL, bytes.NewReader(body))
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if c.APIKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.APIKey)
	}
	if sessionID != "" {
		req.Header.Set("Mcp-Session-Id", sessionID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	newSession := resp.Header.Get("Mcp-Session-Id")
	if resp.StatusCode != http.StatusOK {
		return nil, newSession, fmt.Errorf("MCP HTTP %d", resp.StatusCode)
	}
	// 响应可能是 JSON 或 SSE 帧；两者都容错解析。
	raw, _ := readAll(resp.Body)
	text := string(raw)
	if idx := strings.Index(text, "data: "); idx >= 0 {
		line := text[idx+6:]
		if end := strings.Index(line, "\n"); end >= 0 {
			line = line[:end]
		}
		text = strings.TrimSpace(line)
	}
	var rpc mcpRPCResponse
	if err := json.Unmarshal([]byte(text), &rpc); err != nil {
		return nil, newSession, err
	}
	if rpc.Error != nil {
		return nil, newSession, fmt.Errorf("MCP error %d: %s", rpc.Error.Code, rpc.Error.Message)
	}
	return rpc.Result, newSession, nil
}

func readAll(r interface{ Read([]byte) (int, error) }) ([]byte, error) {
	var buf bytes.Buffer
	tmp := make([]byte, 4096)
	for {
		n, err := r.Read(tmp)
		buf.Write(tmp[:n])
		if err != nil {
			if err.Error() == "EOF" {
				return buf.Bytes(), nil
			}
			return buf.Bytes(), nil
		}
	}
}

// CallTool 调用远端 MCP 工具并返回文本结果。
func (c *MCPStreamableClient) CallTool(ctx context.Context, toolName string, arguments map[string]interface{}) (string, error) {
	// 1. initialize
	initResult, sessionID, err := c.post(ctx, "", mcpRPCRequest{
		JSONRPC: "2.0", ID: 1, Method: "initialize",
		Params: map[string]interface{}{
			"protocolVersion": "2025-03-26",
			"capabilities":    map[string]interface{}{},
			"clientInfo":      map[string]interface{}{"name": "assistant-go", "version": "1.0"},
		},
	})
	if err != nil {
		return "", fmt.Errorf("initialize: %w", err)
	}
	_ = initResult
	// 2. initialized 通知（无响应体）
	_, _, _ = c.post(ctx, sessionID, mcpRPCRequest{
		JSONRPC: "2.0", ID: 0, Method: "notifications/initialized",
	})
	// 3. tools/call
	result, _, err := c.post(ctx, sessionID, mcpRPCRequest{
		JSONRPC: "2.0", ID: 2, Method: "tools/call",
		Params: map[string]interface{}{"name": toolName, "arguments": arguments},
	})
	if err != nil {
		return "", err
	}
	return extractMCPText(result)
}

func extractMCPText(result json.RawMessage) (string, error) {
	var parsed struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
		IsError bool `json:"isError"`
	}
	if err := json.Unmarshal(result, &parsed); err != nil {
		return "", err
	}
	var texts []string
	for _, item := range parsed.Content {
		if item.Type == "text" && strings.TrimSpace(item.Text) != "" {
			texts = append(texts, strings.TrimSpace(item.Text))
		}
	}
	text := strings.Join(texts, "\n\n")
	if parsed.IsError {
		if text == "" {
			text = "博查搜索返回错误"
		}
		return text, fmt.Errorf("%s", text)
	}
	if text == "" {
		return "", fmt.Errorf("博查搜索未返回文本结果")
	}
	return text, nil
}

// maxResultChars 单次搜索结果截断上限。
const maxResultChars = 20000

// WebSearchSpec 对模型保留 web_search 名称。
var WebSearchSpec = ToolSpec{
	Name: "web_search",
	Description: "搜索互联网网页,获取实时/时效性信息(天气、新闻、资讯、概念解释等)。" +
		"回答'某地今天天气/最近发生了什么'类问题时优先调用;" +
		"需要具体地点时 query 里带地点和时间。" +
		"搜索结果由博查提供,包含网页标题、链接、摘要和发布时间。",
	Parameters: map[string]interface{}{
		"type": "object",
		"properties": map[string]interface{}{
			"query":       map[string]interface{}{"type": "string", "description": "搜索词(中文具体描述要查的内容,可含地点/时间)"},
			"max_results": map[string]interface{}{"type": "integer", "description": "返回条数 1~10,默认 5", "default": 5},
		},
		"required": []string{"query"},
	},
}

// NewWebSearchDefinition 构造 web_search 工具定义（依赖 BOCHA_API_KEY 配置）。
func NewWebSearchDefinition(url, apiKey string, timeout time.Duration) *ToolDefinition {
	return &ToolDefinition{
		Spec:    WebSearchSpec,
		Handler: bochaSearchHandler(url, apiKey, timeout),
		Title:   "网页搜索",
		Summary: "通过博查 MCP 获取实时网页、新闻、天气与时效性信息",
		Source:  SourceMCP,
		Service: ServiceBochaSearch,
	}
}

func bochaSearchHandler(url, apiKey string, timeout time.Duration) func(context.Context, map[string]interface{}) string {
	return func(ctx context.Context, args map[string]interface{}) string {
		query, _ := args["query"].(string)
		query = strings.TrimSpace(query)
		if query == "" {
			return JSONError("query 不能为空")
		}
		count := 5
		if v, ok := args["max_results"].(float64); ok {
			count = int(v)
		}
		if count < 1 {
			count = 1
		}
		if count > 10 {
			count = 10
		}
		if apiKey == "" {
			return JSONError("BOCHA_API_KEY 未配置")
		}
		client := &MCPStreamableClient{URL: url, APIKey: apiKey, Timeout: timeout}
		callCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		text, err := client.CallTool(callCtx, "bocha_web_search", map[string]interface{}{"query": query, "count": count})
		if err != nil {
			return JSONError(fmt.Sprintf("博查 MCP 搜索失败: %v", err))
		}
		if len([]rune(text)) > maxResultChars {
			text = string([]rune(text)[:maxResultChars])
		}
		payload, _ := json.Marshal(map[string]interface{}{
			"searched_at": time.Now().Format("2006-01-02 15:04 UTC+8"),
			"query":       query,
			"engine":      "bocha",
			"result":      text,
		})
		return string(payload)
	}
}
