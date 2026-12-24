package ingest

import (
	"regexp"
	"strings"
)

// MarkdownSection 一个带章节路径的切分单元。
type MarkdownSection struct {
	Section string
	Content string
}

// SplitMarkdown 按标题层级分节并切分长段落。
func SplitMarkdown(text string, headingLevel, chunkSize, chunkOverlap, minChunkChars int) []MarkdownSection {
	if headingLevel <= 0 {
		headingLevel = 6
	}
	if chunkSize <= 0 {
		chunkSize = 700
	}
	if chunkOverlap < 0 {
		chunkOverlap = 100
	}
	if minChunkChars < 0 {
		minChunkChars = 80
	}

	// 按标题分节。
	var sections []MarkdownSection
	var path []string
	var current []string
	currentHeading := ""
	flushSection := func() {
		content := strings.TrimSpace(strings.Join(current, "\n"))
		if content != "" {
			sections = append(sections, MarkdownSection{Section: currentHeading, Content: content})
		}
		current = nil
	}
	for _, line := range strings.Split(text, "\n") {
		if headingMatch := regexp.MustCompile(`^(#{1,6})\s+(.*)$`).FindStringSubmatch(line); headingMatch != nil {
			level := len(headingMatch[1])
			if level <= headingLevel {
				flushSection()
				title := strings.TrimSpace(headingMatch[2])
				depth := level - 1
				if depth < len(path) {
					path = path[:depth]
				}
				path = append(path, title)
				currentHeading = strings.Join(path, " > ")
				continue
			}
		}
		current = append(current, line)
	}
	flushSection()
	if len(sections) == 0 {
		sections = append(sections, MarkdownSection{Content: strings.TrimSpace(text)})
	}

	// 每节内部按段落聚合到目标长度。
	var out []MarkdownSection
	for _, section := range sections {
		paragraphs := strings.Split(section.Content, "\n\n")
		var buf []string
		bufLen := 0
		appendChunk := func() {
			content := strings.TrimSpace(strings.Join(buf, "\n\n"))
			if len([]rune(content)) >= minChunkChars {
				out = append(out, MarkdownSection{Section: section.Section, Content: content})
			} else if content != "" && len(out) > 0 {
				// 太短时并入上一片段。
				out[len(out)-1].Content += "\n\n" + content
			} else if content != "" {
				out = append(out, MarkdownSection{Section: section.Section, Content: content})
			}
			buf = nil
			bufLen = 0
		}
		for _, para := range paragraphs {
			paraLen := len([]rune(para))
			if paraLen > chunkSize {
				// 长段落按句子切。
				for _, piece := range splitLongParagraph(para, chunkSize) {
					if bufLen+len([]rune(piece)) > chunkSize && bufLen > 0 {
						appendChunk()
					}
					buf = append(buf, piece)
					bufLen += len([]rune(piece))
				}
				continue
			}
			if bufLen+paraLen > chunkSize && bufLen > 0 {
				appendChunk()
			}
			buf = append(buf, para)
			bufLen += paraLen
		}
		if len(buf) > 0 {
			appendChunk()
		}
	}

	// 相邻片段重叠。
	if chunkOverlap > 0 && len(out) > 1 {
		for i := 1; i < len(out); i++ {
			prev := []rune(out[i-1].Content)
			start := len(prev) - chunkOverlap
			if start < 0 {
				start = 0
			}
			overlap := string(prev[start:])
			if !strings.HasPrefix(out[i].Content, overlap) {
				out[i].Content = overlap + "\n\n" + out[i].Content
			}
		}
	}
	return out
}

func splitLongParagraph(para string, chunkSize int) []string {
	sentenceRe := regexp.MustCompile(`[^。！？.!?]*[。！？.!?]?`)
	matches := sentenceRe.FindAllString(para, -1)
	var out []string
	var buf strings.Builder
	bufLen := 0
	for _, sentence := range matches {
		sentence = strings.TrimSpace(sentence)
		if sentence == "" {
			continue
		}
		sentenceLen := len([]rune(sentence))
		if bufLen+sentenceLen > chunkSize && bufLen > 0 {
			out = append(out, strings.TrimSpace(buf.String()))
			buf.Reset()
			bufLen = 0
		}
		buf.WriteString(sentence)
		bufLen += sentenceLen
	}
	if buf.Len() > 0 {
		out = append(out, strings.TrimSpace(buf.String()))
	}
	return out
}
