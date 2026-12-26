package ingest

import (
	"strings"
	"testing"
)

func TestTrailingLineOverlapReturnsWholeLinesOnly(t *testing.T) {
	prev := "第一行说明\n第二行参数：60W 总功率\n第三行结论"
	cur := "新的正文"
	got := trailingLineOverlap(prev, cur, 10)
	if got != "第三行结论" {
		t.Fatalf("expected whole last line overlap, got %q", got)
	}

	if got := trailingLineOverlap("第一行说明\n第二行长参数内容超过限制错误地截断", "完全不同", 5); got != "" {
		t.Fatalf("expected no overlap when no whole line fits, got %q", got)
	}

	if got := trailingLineOverlap("已有内容", "已有内容\n后文", 20); got != "" {
		t.Fatalf("expected duplicate-prefix overlap to be skipped, got %q", got)
	}
	if got := trailingLineOverlap("前文\n已有内容", "已有内容\n后文", 20); got != "前文" {
		t.Fatalf("expected already-present tail line dropped from overlap, got %q", got)
	}
}

func TestSplitMarkdownDoesNotOverlapAcrossSections(t *testing.T) {
	a := strings.Repeat("甲", 100)
	b := strings.Repeat("乙", 100)
	text := "# 文档\n## 第一节\n" + a + "\n## 第二节\n" + b

	sections := SplitMarkdown(text, 6, 60, 20, 10)
	if len(sections) != 2 {
		t.Fatalf("expected two chunks, got %d: %#v", len(sections), sections)
	}
	if sections[1].Content != b {
		t.Fatalf("second section chunk should not carry overlap from previous section, got %q", sections[1].Content)
	}
}

func TestSplitMarkdownSameSectionOverlapUsesWholeLines(t *testing.T) {
	lineA := strings.Repeat("甲", 30)
	lineB := strings.Repeat("乙", 30)
	lineC := strings.Repeat("丙", 30)
	text := "# 文档\n## 参数\n" + lineA + "\n" + lineB + "\n\n" + lineC

	sections := SplitMarkdown(text, 6, 70, 40, 10)
	if len(sections) != 2 {
		t.Fatalf("expected two chunks, got %d: %#v", len(sections), sections)
	}
	if !strings.HasPrefix(sections[1].Content, lineB+"\n\n") {
		t.Fatalf("expected overlap to be whole line %q, got %q", lineB, sections[1].Content)
	}
	if sections[1].Section != sections[0].Section {
		t.Fatalf("expected same section for both chunks, got %q and %q", sections[0].Section, sections[1].Section)
	}
}

func TestSplitMarkdownDoesNotCutOverlapMidLine(t *testing.T) {
	long := strings.Repeat("丁", 100)
	text := "# 文档\n## 参数\n" + long + "\n\n" + strings.Repeat("戊", 50)

	sections := SplitMarkdown(text, 6, 60, 20, 10)
	if len(sections) < 2 {
		t.Fatalf("expected at least two chunks, got %d", len(sections))
	}
	for _, sec := range sections[1:] {
		runes := []rune(sec.Content)
		if len(runes) > 0 && runes[0] == '丁' {
			t.Fatalf("chunk starts with mid-line overlap fragment: %q", sec.Content)
		}
	}
}
