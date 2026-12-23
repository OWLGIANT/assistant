// Package tool 注册全部内置工具；对齐 Python app/tool/__init__.py。
package tool

import (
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
