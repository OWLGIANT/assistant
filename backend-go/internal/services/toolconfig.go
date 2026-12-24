// Package services 工具与 MCP 配置业务：清单生成、三级开关解析。
// 对齐 Python app/services/tool_config.py。
package services

import (
	"encoding/json"
	"fmt"
	"sort"
	"time"

	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/tool"
)

// ToolConfigResponse 完整工具清单与当前用户的配置快照。
type ToolConfigResponse struct {
	UserID     string                 `json:"user_id"`
	Categories []toolCategoryItem     `json:"categories"`
	Services   []toolServiceItem      `json:"services"`
	Tools      []toolItem             `json:"tools"`
	UpdatedAt  *time.Time             `json:"updated_at"`
}

type toolCategoryItem struct {
	Source       string `json:"source"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Enabled      bool   `json:"enabled"`
	ServiceCount int    `json:"service_count"`
	ToolCount    int    `json:"tool_count"`
	ActiveCount  int    `json:"active_count"`
}

type toolServiceItem struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	Description       string `json:"description"`
	Source            string `json:"source"`
	Enabled           bool   `json:"enabled"`
	Available         bool   `json:"available"`
	UnavailableReason string `json:"unavailable_reason"`
	ToolCount         int    `json:"tool_count"`
	ActiveCount       int    `json:"active_count"`
}

type toolItem struct {
	Name              string                 `json:"name"`
	Title             string                 `json:"title"`
	Description       string                 `json:"description"`
	Source            string                 `json:"source"`
	Service           string                 `json:"service"`
	Enabled           bool                   `json:"enabled"`
	CategoryEnabled   bool                   `json:"category_enabled"`
	ServiceEnabled    bool                   `json:"service_enabled"`
	Available         bool                   `json:"available"`
	EffectiveEnabled  bool                   `json:"effective_enabled"`
	UnavailableReason string                 `json:"unavailable_reason"`
	InputSchema       map[string]interface{} `json:"input_schema"`
}

// ToolConfigChange 一项开关变更。
type ToolConfigChange struct {
	Scope   string `json:"scope"`
	Target  string `json:"target"`
	Enabled bool   `json:"enabled"`
}

func policyFromRows(rows []store.UserToolConfig) *tool.Policy {
	overrides := make(map[[2]string]bool, len(rows))
	for _, row := range rows {
		overrides[[2]string{row.Scope, row.Target}] = row.Enabled
	}
	return &tool.Policy{Overrides: overrides, LoadSucceeded: true}
}

// BuildToolConfigResponse 根据注册表、用户覆盖项生成完整快照。
func BuildToolConfigResponse(userID string, rows []store.UserToolConfig) *ToolConfigResponse {
	policy := policyFromRows(rows)
	definitions := tool.AllTools()
	toolItems := make([]toolItem, 0, len(definitions))
	for _, def := range definitions {
		categoryEnabled := policy.Enabled2(tool.ScopeCategory, string(def.Source))
		serviceEnabled := policy.Enabled2(tool.ScopeService, string(def.Service))
		toolEnabled := policy.Enabled2(tool.ScopeTool, def.Spec.Name)
		reason := tool.UnavailableReason(def)
		toolItems = append(toolItems, toolItem{
			Name: def.Spec.Name,
			Title: def.Title, Description: def.Summary,
			Source: string(def.Source), Service: string(def.Service),
			Enabled: toolEnabled, CategoryEnabled: categoryEnabled, ServiceEnabled: serviceEnabled,
			Available: reason == "",
			EffectiveEnabled: categoryEnabled && serviceEnabled && toolEnabled && reason == "",
			UnavailableReason: reason, InputSchema: def.Spec.Parameters,
		})
	}

	serviceItems := []toolServiceItem{}
	for _, serviceID := range orderedMetaKeys(tool.ServiceOrder, tool.ServiceMeta) {
		meta := tool.ServiceMeta[serviceID]
		var related []toolItem
		for _, item := range toolItems {
			if item.Service == serviceID {
				related = append(related, item)
			}
		}
		if len(related) == 0 {
			continue
		}
		anyAvailable := false
		firstReason := ""
		active := 0
		for _, item := range related {
			if item.Available {
				anyAvailable = true
			} else if firstReason == "" {
				firstReason = item.UnavailableReason
			}
			if item.EffectiveEnabled {
				active++
			}
		}
		reason := ""
		if !anyAvailable {
			if firstReason == "" {
				firstReason = "服务暂无可用工具"
			}
			reason = firstReason
		}
		serviceItems = append(serviceItems, toolServiceItem{
			ID: serviceID, Name: meta[0], Description: meta[2], Source: meta[1],
			Enabled: policy.Enabled2(tool.ScopeService, serviceID),
			Available: anyAvailable, UnavailableReason: reason,
			ToolCount: len(related), ActiveCount: active,
		})
	}

	categoryItems := []toolCategoryItem{}
	for _, source := range orderedMetaKeys(tool.CategoryOrder, tool.CategoryMeta) {
		meta := tool.CategoryMeta[source]
		var related []toolItem
		for _, item := range toolItems {
			if item.Source == source {
				related = append(related, item)
			}
		}
		if len(related) == 0 {
			continue
		}
		serviceCount := 0
		seen := map[string]struct{}{}
		active := 0
		for _, item := range related {
			if _, dup := seen[item.Service]; !dup {
				seen[item.Service] = struct{}{}
				serviceCount++
			}
			if item.EffectiveEnabled {
				active++
			}
		}
		categoryItems = append(categoryItems, toolCategoryItem{
			Source: source, Name: meta[0], Description: meta[1],
			Enabled: policy.Enabled2(tool.ScopeCategory, source),
			ServiceCount: serviceCount, ToolCount: len(related), ActiveCount: active,
		})
	}

	var updatedAt *time.Time
	for i := range rows {
		t := rows[i].UpdatedAt
		if updatedAt == nil || t.After(*updatedAt) {
			updatedAt = &t
		}
	}
	return &ToolConfigResponse{
		UserID: userID, Categories: categoryItems, Services: serviceItems,
		Tools: toolItems, UpdatedAt: updatedAt,
	}
}

// GetToolConfig 读取配置；未保存过的目标全部返回默认开启。
func GetToolConfig(st *store.Store, userID string) (*ToolConfigResponse, error) {
	if userID == "" {
		return BuildToolConfigResponse(userID, nil), nil
	}
	rows, err := st.ListToolConfigs(userID)
	if err != nil {
		return nil, err
	}
	return BuildToolConfigResponse(userID, rows), nil
}

// UpdateToolConfig 局部合并保存一项或多项开关。
func UpdateToolConfig(st *store.Store, userID string, changes []ToolConfigChange) (*ToolConfigResponse, error) {
	if userID == "" {
		return nil, errUnprocessable("保存工具配置需要用户身份")
	}
	categoryTargets := map[string]bool{}
	for k := range tool.CategoryMeta {
		categoryTargets[k] = true
	}
	serviceTargets := map[string]bool{}
	for k := range tool.ServiceMeta {
		serviceTargets[k] = true
	}
	toolTargets := map[string]bool{}
	for _, def := range tool.AllTools() {
		toolTargets[def.Spec.Name] = true
	}
	records := make([]store.ToolConfigChangeRecord, 0, len(changes))
	for _, change := range changes {
		var valid map[string]bool
		switch tool.ToolConfigScope(change.Scope) {
		case tool.ScopeCategory:
			valid = categoryTargets
		case tool.ScopeService:
			valid = serviceTargets
		case tool.ScopeTool:
			valid = toolTargets
		default:
			return nil, errUnprocessable(fmt.Sprintf("未知的配置目标: %s/%s", change.Scope, change.Target))
		}
		if !valid[change.Target] {
			return nil, errUnprocessable(fmt.Sprintf("未知的配置目标: %s/%s", change.Scope, change.Target))
		}
		records = append(records, store.ToolConfigChangeRecord{
			Scope: change.Scope, Target: change.Target, Enabled: change.Enabled,
		})
	}
	rows, err := st.UpsertToolConfigs(userID, records)
	if err != nil {
		return nil, err
	}
	return BuildToolConfigResponse(userID, rows), nil
}

// ResetToolConfig 删除用户覆盖项，恢复全部默认开关。
func ResetToolConfig(st *store.Store, userID string) (*ToolConfigResponse, error) {
	if userID == "" {
		return nil, errUnprocessable("重置工具配置需要用户身份")
	}
	if err := st.DeleteToolConfigs(userID); err != nil {
		return nil, err
	}
	return BuildToolConfigResponse(userID, nil), nil
}

var _ = json.Marshal

// orderedMetaKeys 按 prefer 声明顺序返回 meta 的键，使管理台输出顺序确定（Go map 直接 range 顺序随机）；
// meta 中存在但 prefer 未登记的键按字典序追加，避免新增元数据后服务/分类从页面消失。
func orderedMetaKeys[V any](prefer []string, meta map[string]V) []string {
	seen := make(map[string]struct{}, len(meta))
	keys := make([]string, 0, len(meta))
	for _, key := range prefer {
		if _, ok := meta[key]; !ok {
			continue
		}
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		keys = append(keys, key)
	}
	extra := make([]string, 0)
	for key := range meta {
		if _, ok := seen[key]; ok {
			continue
		}
		extra = append(extra, key)
	}
	sort.Strings(extra)
	return append(keys, extra...)
}
