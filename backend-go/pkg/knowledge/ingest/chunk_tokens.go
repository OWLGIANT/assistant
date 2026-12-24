package ingest

import "github.com/OWLGIANT/assistant/pkg/knowledge"

// BuildSearchTokens 是入库侧的薄封装：实际词法契约（分词 + 复合词展开 + 空格连接）
// 统一在 knowledge.BuildSearchTokenString，入库与存量回填共用同一份定义。
func BuildSearchTokens(title, section, content string) string {
	return knowledge.BuildSearchTokenString(title, section, content)
}
