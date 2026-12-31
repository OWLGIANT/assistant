package ingest

import "strings"

// PrepareEmbeddingSections 把标题和章节计入输入预算，超长正文继续切分，不丢弃正文。
// 引用仍保留完整章节名，只有发给向量模型的元数据前缀使用有限长度。
func PrepareEmbeddingSections(title string, sections []MarkdownSection, maxInputRunes int) ([]MarkdownSection, []string) {
	var fitted []MarkdownSection
	var inputs []string
	for _, section := range sections {
		prefix := strings.TrimSpace(title + "\n" + section.Section)
		content := []rune(section.Content)
		if len(content) == 0 || strings.TrimSpace(section.Content) == "" {
			continue
		}
		budget := len(content)
		if maxInputRunes > 0 {
			// 至少保留四分之三的预算给正文，避免长文件名占满上下文。
			prefixRunes := []rune(prefix)
			prefixBudget := maxInputRunes / 4
			if len(prefixRunes) > prefixBudget {
				prefix = string(prefixRunes[:prefixBudget])
			}
			budget = maxInputRunes - len([]rune(prefix)) - 1
			if budget < 1 {
				budget = 1
			}
		}
		for start := 0; start < len(content); {
			end := start + budget
			if end > len(content) {
				end = len(content)
			}
			// 在预算末段优先找句末或换行，长代码行和无标点长句仍有硬上限。
			if end < len(content) {
				floor := start + budget*2/3
				for i := end - 1; i >= floor; i-- {
					if strings.ContainsRune("\n。！？.!?", content[i]) {
						end = i + 1
						break
					}
				}
			}
			piece := string(content[start:end])
			fitted = append(fitted, MarkdownSection{Section: section.Section, Content: piece})
			inputs = append(inputs, strings.TrimSpace(prefix+"\n"+piece))
			start = end
		}
	}
	return fitted, inputs
}
