// Package tool ask_user 工具：由聊天编排层特殊拦截，生成暂停点。
package tool

import "context"

// AskUserHandler 兜底执行器；正常路径被编排层拦截。
func askUserHandler(_ context.Context, _ map[string]interface{}) string {
	return `{"error":"ask_user 必须由聊天编排层暂停等待用户输入"}`
}

// AskUserDefinition ask_user 工具定义。
var AskUserDefinition = &ToolDefinition{
	Spec: ToolSpec{
		Name: "ask_user",
		Description: "当继续执行前确实需要用户确认、选择范围或补充信息时,向用户提问。" +
			"需求明确或可以安全推断时直接完成。需要用户决定时调用本工具，前端自动显示题目，不要再用正文重复列出选项。" +
			"优先提供 2 到 4 个简短且有区别的选项，说明各自影响。有明确依据时用 recommended_value 推荐一项并简述理由。" +
			"不手写其他或跳过选项。需要用户提供具体内容时用 none。跳过不表示同意。" +
			"一次只问一个关键问题,且必须单独调用,不要与其他工具并行调用。" +
			"已经获得答案后不要重复询问;非必要不打断用户。",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"title":             map[string]interface{}{"type": "string", "description": "问题标题,清楚说明需要用户决定什么"},
				"description":       map[string]interface{}{"type": "string", "description": "补充背景、影响或推荐项;没有可留空"},
				"selection_mode":    map[string]interface{}{"type": "string", "enum": []string{"single", "multiple", "none"}, "description": "单选、多选或仅文本输入;有选项时默认 single,无选项时为 none"},
				"recommended_value": map[string]interface{}{"type": "string", "description": "可选，推荐项的 value，不会自动选中"},
				"options": map[string]interface{}{
					"type":        "array",
					"description": "可选项;每项包含稳定的 value、展示标题 label 和可选说明 description",
					"items": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"value":       map[string]interface{}{"type": "string"},
							"label":       map[string]interface{}{"type": "string"},
							"description": map[string]interface{}{"type": "string"},
						},
						"required": []string{"value", "label"},
					},
				},
				"allow_custom":      map[string]interface{}{"type": "boolean", "description": "是否允许用户选择其他并输入自定义内容,默认 true"},
				"allow_skip":        map[string]interface{}{"type": "boolean", "description": "是否允许跳过;非必要决策可设 true,强制确认设 false"},
				"min_selections":    map[string]interface{}{"type": "integer", "description": "多选时最少回答项数，自定义回答也算一项"},
				"max_selections":    map[string]interface{}{"type": "integer", "minimum": 1, "description": "多选时最多选择数;默认不超过选项总数"},
				"max_custom_length": map[string]interface{}{"type": "integer", "minimum": 1, "description": "自定义输入最大长度,默认 500"},
			},
			"required": []string{"title"},
		},
	},
	Handler: askUserHandler,
	Title:   "向用户提问",
	Summary: "缺少必要决策时生成选项卡片，暂停运行并等待用户回答",
	Source:  SourceLocal,
	Service: ServiceInteraction,
}
