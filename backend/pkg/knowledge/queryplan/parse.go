package queryplan

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ParseResponse 从 LLM 响应文本中解析查询计划 JSON。
// 容忍 Markdown 代码块包裹和 JSON 前后的多余文本。
func ParseResponse(content string) (RawPlan, error) {
	text := stripCodeFence(strings.TrimSpace(content))
	start := strings.Index(text, "{")
	end := strings.LastIndex(text, "}")
	if start < 0 || end <= start {
		return RawPlan{}, fmt.Errorf("响应中缺少 JSON 对象")
	}
	var plan RawPlan
	if err := json.Unmarshal([]byte(text[start:end+1]), &plan); err != nil {
		return RawPlan{}, err
	}
	return plan, nil
}

// stripCodeFence 去掉 LLM 常见的 ``` 包裹。
func stripCodeFence(text string) string {
	if !strings.HasPrefix(text, "```") {
		return text
	}
	lines := strings.Split(text, "\n")
	if len(lines) >= 2 {
		lines = lines[1:]
	}
	if len(lines) > 0 && strings.HasSuffix(strings.TrimSpace(lines[len(lines)-1]), "```") {
		lines = lines[:len(lines)-1]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}
