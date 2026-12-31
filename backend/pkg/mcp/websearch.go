// Package mcp 博查搜索 MCP 客户端：通过官方 Streamable HTTP 端点执行网页搜索。
// 最小 JSON-RPC/MCP 实现：initialize → notifications/initialized → tools/call。
package mcp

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
	JSONRPC string      `json:"jsonrpc"`
	ID      int64       `json:"id,omitempty"`
	Method  string      `json:"method"`
	Params  interface{} `json:"params,omitempty"`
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
	if resp.StatusCode == 202 || resp.StatusCode == 204 {
		return nil, newSession, nil
	}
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

func (c *MCPStreamableClient) start(ctx context.Context) (string, error) {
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
	_, _, err = c.post(ctx, sessionID, mcpRPCRequest{
		JSONRPC: "2.0", ID: 0, Method: "notifications/initialized",
	})

	return sessionID, err
}

type RemoteTool struct {
	Name        string
	Description string
	InputSchema map[string]interface{}
}

func (c *MCPStreamableClient) ListTools(ctx context.Context) ([]RemoteTool, error) {
	session, err := c.start(ctx)
	if err != nil {
		return nil, err
	}
	params := map[string]string{}
	var tools []RemoteTool
	for id := int64(2); id < 1026; id++ {
		raw, _, err := c.post(ctx, session, mcpRPCRequest{JSONRPC: "2.0", ID: id, Method: "tools/list", Params: params})
		if err != nil {
			return nil, err
		}
		var page struct {
			Tools      []RemoteTool
			NextCursor string
		}
		if err := json.Unmarshal(raw, &page); err != nil {
			return nil, err
		}
		tools = append(tools, page.Tools...)
		if page.NextCursor == "" {
			return tools, nil
		}
		params["cursor"] = page.NextCursor
	}
	return nil, fmt.Errorf("MCP 工具分页超限")
}

// CallTool 调用远端 MCP 工具并返回文本结果。
func (c *MCPStreamableClient) CallTool(ctx context.Context, toolName string, arguments map[string]interface{}) (string, error) {
	sessionID, err := c.start(ctx)
	if err != nil {
		return "", err
	}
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
