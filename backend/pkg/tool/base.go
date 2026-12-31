// Package tool 工具基座：声明 + 执行器 + 注册表。对齐 Python app/tool/base.py。
package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// ToolSource 工具执行来源。
type ToolSource string

const (
	SourceLocal ToolSource = "local"
	SourceMCP   ToolSource = "mcp"
)

// ToolServiceId 工具所属服务。
type ToolServiceId string

const (
	ServiceInteraction ToolServiceId = "interaction"
	ServiceBochaSearch ToolServiceId = "bocha_search"
	ServiceSandbox     ToolServiceId = "sandbox"
)

// ToolSpec 给模型看的 JSON Schema。
type ToolSpec struct {
	Name        string                 `json:"name"`
	Description string                 `json:"description"`
	Parameters  map[string]interface{} `json:"parameters"`
}

// ToolDefinition 一个已注册的工具。
type ToolDefinition struct {
	Spec            ToolSpec
	Handler         func(ctx context.Context, args map[string]interface{}) string
	Title           string
	Summary         string
	Source          ToolSource
	Service         ToolServiceId
	RequiredSetting string
}

var (
	registryMu sync.RWMutex
	registry   = make(map[string]*ToolDefinition)
)

// RegisterTool 注册工具；重名忽略（等价 Python 的按名判重场景）或报错由调用方保证。
func RegisterTool(def *ToolDefinition) error {
	registryMu.Lock()
	defer registryMu.Unlock()
	if _, exists := registry[def.Spec.Name]; exists || def.Spec.Name == KnowledgeName || def.Spec.Name == SearchName {
		return fmt.Errorf("工具已注册: %s", def.Spec.Name)
	}
	registry[def.Spec.Name] = def

	return nil
}

// MustRegisterTool 注册工具；重名直接 panic（进程启动期错误）。
func MustRegisterTool(def *ToolDefinition) {
	if err := RegisterTool(def); err != nil {
		panic(err)
	}
}

// GetTool 按模型工具名读取注册定义。
func GetTool(name string) (*ToolDefinition, bool) {
	registryMu.RLock()
	defer registryMu.RUnlock()
	def, ok := registry[name]
	return def, ok
}

// AllTools 返回全部已注册工具定义。
func AllTools() []*ToolDefinition {
	registryMu.RLock()
	defer registryMu.RUnlock()
	out := make([]*ToolDefinition, 0, len(registry))
	for _, def := range registry {
		out = append(out, def)
	}
	return out
}

// AllSpecs 返回全部已注册工具的 Schema。
func AllSpecs() []ToolSpec {
	out := make([]ToolSpec, 0)
	for _, def := range AllTools() {
		out = append(out, def.Spec)
	}
	return out
}

// ValidateServiceMeta 启动期一致性校验：每个已注册工具所属的 Service 必须已在 ServiceMeta 登记展示信息，
// 避免出现“计入总数但管理台无服务卡片”的幽灵工具。
func ValidateServiceMeta() error {
	for _, def := range AllTools() {
		if _, ok := ServiceMeta[string(def.Service)]; !ok {
			return fmt.Errorf("工具 %q 所属服务 %q 缺少 ServiceMeta 展示配置", def.Spec.Name, def.Service)
		}
	}
	return nil
}

// ExecuteTool 按名字执行工具（白名单分派）；异常统一转 {"error": ...} 文本。
func ExecuteTool(ctx context.Context, name string, args map[string]interface{}) string {
	def, ok := GetTool(name)
	if !ok {
		return jsonError(fmt.Sprintf("未知工具: %s", name))
	}
	return def.Handler(ctx, args)
}

func jsonError(message string) string {
	b, _ := json.Marshal(map[string]string{"error": message})
	return string(b)
}

// JSONError 供各工具实现统一错误输出。
func JSONError(message string) string { return jsonError(message) }
