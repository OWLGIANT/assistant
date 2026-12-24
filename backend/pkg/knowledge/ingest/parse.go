package ingest

import (
	"regexp"
	"strings"
)

// ParseDocument 解析文本文件：清洗为 Markdown 正文。
func ParseDocument(title string, content []byte) (string, string, string) {
	raw := strings.ReplaceAll(string(content), "\r\n", "\n")
	raw = strings.TrimSpace(raw)
	cleaned := cleanMarkdown(raw)
	docTitle := extractMarkdownTitle(cleaned)
	if docTitle == "" {
		docTitle = title
	}
	return docTitle, raw, cleaned
}

var multiBlankRe = regexp.MustCompile(`\n{3,}`)

func cleanMarkdown(text string) string {
	text = multiBlankRe.ReplaceAllString(text, "\n\n")
	return strings.TrimSpace(text)
}

func extractMarkdownTitle(text string) string {
	for _, line := range strings.Split(text, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, "# "))
		}
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			return ""
		}
	}
	return ""
}
