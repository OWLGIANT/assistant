// Package tool 博查搜索 web_search 工具：工具 Schema、注册定义与执行适配。
// MCP 协议客户端实现（initialize/SSE/JSON-RPC）位于 pkg/mcp/websearch.go，本文件不混入协议细节。
package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/pkg/mcp"
)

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
		Spec:            WebSearchSpec,
		Handler:         bochaSearchHandler(url, apiKey, timeout),
		Title:           "网页搜索",
		Summary:         "通过博查 MCP 获取实时网页、新闻、天气与时效性信息",
		Source:          SourceMCP,
		Service:         ServiceBochaSearch,
		RequiredSetting: "bocha_api_key",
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
		client := &mcp.MCPStreamableClient{URL: url, APIKey: apiKey, Timeout: timeout}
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
