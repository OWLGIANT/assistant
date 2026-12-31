package ingest

import (
	"strings"
	"testing"
)

func TestPrepareEmbeddingSectionsPreservesBodyAndBoundsInput(t *testing.T) {
	sections := []MarkdownSection{
		{Section: strings.Repeat("超长章节", 100), Content: strings.Repeat("这是没有标点的中文正文", 300) + "最后一段不能丢失"},
		{Section: "第二章", Content: strings.Repeat("文本。\n", 500)},
	}
	fitted, inputs := PrepareEmbeddingSections(strings.Repeat("文件标题", 200), sections, 480)
	if len(fitted) != len(inputs) || len(fitted) <= len(sections) {
		t.Fatalf("没有继续切分: %d %d", len(fitted), len(inputs))
	}
	bodies := map[string]string{}
	for i, section := range fitted {
		bodies[section.Section] += section.Content
		if len([]rune(inputs[i])) > 480 {
			t.Fatalf("第%d条输入超出预算: %d", i, len([]rune(inputs[i])))
		}
	}
	for _, section := range sections {
		if bodies[section.Section] != section.Content {
			t.Fatalf("正文没有完整保留: %s", section.Section)
		}
	}
}

func TestPrepareEmbeddingSectionsUnknownModel(t *testing.T) {
	sections := []MarkdownSection{{Section: "章节", Content: strings.Repeat("资料", 400)}}
	fitted, inputs := PrepareEmbeddingSections("标题", sections, 0)
	if len(fitted) != 1 || fitted[0] != sections[0] || inputs[0] != "标题\n章节\n"+sections[0].Content {
		t.Fatal("未知模型不应被强制切分")
	}
}
