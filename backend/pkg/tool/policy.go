// Package tool 运行时工具开关策略。对齐 Python app/services/tool_config.py 的 ToolPolicy。
package tool

import (
	"context"
	"encoding/json"
	"os"
	"strings"
)

// ToolConfigScope 可独立配置的层级。
type ToolConfigScope string

const (
	ScopeCategory ToolConfigScope = "category"
	ScopeService  ToolConfigScope = "service"
	ScopeTool     ToolConfigScope = "tool"
)

// CategoryMeta 分类元数据：[0]=名称 [1]=描述。
var CategoryMeta = map[string][2]string{
	"local": {"内置工具", "运行在后端进程内的对话与交互能力"},
	"mcp":   {"MCP 服务", "通过 Model Context Protocol 连接的外部工具服务"},
}

// CategoryOrder 管理台分类 tab 的固定展示顺序（对齐 Python dict 插入顺序）；
// CategoryMeta 仅作查表，未登记的新分类由组装层按字典序兜底追加。
var CategoryOrder = []string{"local", "mcp"}

// ServiceMeta 服务元数据：[0]=名称 [1]=来源 [2]=描述。
var ServiceMeta = map[string][3]string{
	"interaction":  {"对话交互", "local", "结构化提问、用户确认与信息补充"},
	"bocha_search": {"博查搜索", "mcp", "国内可直连的网页实时搜索 MCP 服务"},
	"sandbox":      {"沙箱任务", "local", "断网且内存/CPU/时长受限的一次性容器任务执行"},
}

// ServiceOrder 管理台服务卡片的固定展示顺序（对齐 Python dict 插入顺序）；
// ServiceMeta 仅作查表，未登记的新服务由组装层按字典序兜底追加。
var ServiceOrder = []string{"interaction", "bocha_search", "sandbox"}

const defaultEnabled = true

const disabledMessage = "该工具已被停用或当前不可用，请基于已有信息继续回答，不要重复调用。"

// settingReady 检查工具依赖的运行配置是否已填写。
func settingReady(settingName string) bool {
	if settingName == "" {
		return true
	}
	return os.Getenv(strings.ToUpper(settingName)) != ""
}

// UnavailableReason 返回管理台展示的运行条件缺失原因；可用时为空串。
func UnavailableReason(def *ToolDefinition) string {
	setting := def.RequiredSetting
	if setting == "" || settingReady(setting) {
		return ""
	}
	if setting == "bocha_api_key" {
		return "BOCHA_API_KEY 未配置，请在后端环境变量中填写后重启服务"
	}
	return "运行配置 " + setting + " 尚未就绪"
}

// Policy 一次聊天运行开始时的工具开关快照。
type Policy struct {
	ResearchDepth   int
	SaveResearch    func() json.RawMessage
	KnowledgeSearch func(context.Context, map[string]interface{}) (string, []map[string]interface{}, bool)
	QueryVector     []float32
	Overrides       map[[2]string]bool
	LoadSucceeded   bool
}

// NewPolicy 构造默认全开策略。
func NewPolicy() *Policy {
	return &Policy{Overrides: make(map[[2]string]bool), LoadSucceeded: true}
}

func (p *Policy) enabled(scope ToolConfigScope, target string) bool {
	if !p.LoadSucceeded {
		return false
	}
	v, ok := p.Overrides[[2]string{string(scope), target}]
	if !ok {
		return defaultEnabled
	}
	return v
}

// Enabled2 导出的层级开关读取（供 services 层构建管理台快照）。
func (p *Policy) Enabled2(scope ToolConfigScope, target string) bool {
	return p.enabled(scope, target)
}

// IsUserEnabled 只判断三级用户选择。
func (p *Policy) IsUserEnabled(def *ToolDefinition) bool {
	return p.enabled(ScopeCategory, string(def.Source)) &&
		p.enabled(ScopeService, string(def.Service)) &&
		p.enabled(ScopeTool, def.Spec.Name)
}

// FindDefinition 按工具名查找注册定义。
func FindDefinition(name string) (*ToolDefinition, bool) {
	return GetTool(name)
}

// AllowsName 按工具名判断用户策略是否允许执行。
func (p *Policy) AllowsName(name string) bool {
	def, ok := FindDefinition(name)
	return ok && p.IsEnabled(def)
}

// IsEnabled 综合三级选择及运行依赖，决定是否向模型声明该工具。
func (p *Policy) IsEnabled(def *ToolDefinition) bool {
	return p.IsUserEnabled(def) && UnavailableReason(def) == ""
}

// EnabledSpecs 返回本轮允许注入模型的工具 Schema。
func (p *Policy) EnabledSpecs() []ToolSpec {
	var out []ToolSpec
	for _, def := range AllTools() {
		if p.IsEnabled(def) {
			out = append(out, def.Spec)
		}
	}
	return out
}

// Rejection 生成确定性的停用结果。
func (p *Policy) Rejection(name string) string {
	_, known := FindDefinition(name)
	message := disabledMessage
	if !known {
		message = "未知工具: " + name
	}
	b, _ := json.Marshal(map[string]string{"error": message})
	return string(b)
}
