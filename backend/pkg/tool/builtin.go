// Package tool 注册全部内置工具；对齐 Python app/tool/__init__.py。
package tool

import (
	"context"
	"github.com/OWLGIANT/assistant/pkg/mcp"
	"log"
	"regexp"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
)

var registered bool

// RegisterBuiltin 注册全部内置工具（web_search/ask_user/sandbox_*）。
func RegisterBuiltin(cfg *config.Settings) {
	if registered {
		return
	}
	registered = true
	if cfg != nil {
		MustRegisterTool(NewWebSearchDefinition(cfg.BochaMCPURL, cfg.BochaAPIKey, time.Duration(cfg.BochaMCPTimeout*float64(time.Second))))
	} else {
		MustRegisterTool(NewWebSearchDefinition("", "", 20*time.Second))
	}
	MustRegisterTool(AskUserDefinition)
	MustRegisterTool(SandboxRunDefinition)
	MustRegisterTool(SandboxStatusDefinition)
	MustRegisterTool(SandboxHistoryDefinition)
}

// SyncCatalog 在启动时同步已配置的博查服务，网页搜索沿用原有适配器。
func SyncCatalog(cfg *config.Settings) {
	if cfg.BochaAPIKey == "" || cfg.BochaMCPURL == "" {
		return
	}
	timeout := time.Duration(cfg.BochaMCPTimeout * float64(time.Second))
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	client := &mcp.MCPStreamableClient{URL: cfg.BochaMCPURL, APIKey: cfg.BochaAPIKey, Timeout: timeout}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	tools, err := client.ListTools(ctx)
	if err != nil {
		log.Print("MCP 目录同步失败，保留内置搜索")
		return
	}
	valid := regexp.MustCompile("^[a-zA-Z0-9_-]{1,58}$")
	for _, remote := range tools {
		if remote.Name == "bocha_web_search" || !valid.MatchString(remote.Name) || remote.InputSchema == nil {
			continue
		}
		def := &ToolDefinition{Spec: ToolSpec{Name: "bocha_" + remote.Name, Description: remote.Description, Parameters: remote.InputSchema}, Title: remote.Name, Summary: remote.Description, Source: SourceMCP, Service: ServiceBochaSearch, RequiredSetting: "bocha_api_key",
			Handler: func(ctx context.Context, args map[string]interface{}) string {
				call, cancel := context.WithTimeout(ctx, timeout)
				defer cancel()
				result, err := client.CallTool(call, remote.Name, args)
				if err != nil {
					return JSONError(err.Error())
				}
				return result
			}}
		if err := RegisterTool(def); err != nil {
			log.Print(err)
		}
	}
}
