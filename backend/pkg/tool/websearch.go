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
	Description: "通用网页搜索工具,可获取实时/时效性信息(如天气、新闻、资讯)。凡涉及近期事件、最新数据或超出你知识范围的事实,必须先调用本工具再回答,不得凭记忆回答。" +
		"有结果返回即搜索成功,结果是否切题、是否足够由你自行判断;回答时注明信息来源。" +
		"搜索成功后禁止声称无法获取数据,也不得让用户去别处查询。" +
		"若摘要不足以回答,请换关键词重新搜索,或基于摘要作答并如实说明信息局限,但绝不能否认搜索已发生。" +
		"query 用具体的搜索词,查天气/新闻时带地点,需要最新信息时可加'今天'等时间词。" +
		"返回内容为网页标题、链接、摘要与发布时间。",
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
