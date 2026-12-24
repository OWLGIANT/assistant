package knowledge

import (
	"regexp"
	"strings"
)

var latinTokenRe = regexp.MustCompile(`[a-z0-9][a-z0-9_]*`)

// cjkRunRe 匹配 CJK 统一表意文字区段（U+3400..U+4DBF、U+4E00..U+9FFF）。
var cjkRunRe = regexp.MustCompile("[\u3400-\u4dbf\u4e00-\u9fff]+")

// connectorRe 匹配型号中的连接符。
var connectorRe = regexp.MustCompile(`[-./:+]+`)

var entityCleanRe = regexp.MustCompile(`[\s，。；：、！？!?.,;:()（）\[\]【】《》"'“”‘’]+`)

// queryFillerPhrases 只移除高频疑问/礼貌用语，避免业务词被误删。
var queryFillerPhrases = []string{
	"请问一下", "请问", "怎么样", "为什么", "多少", "哪里", "如何", "怎么",
	"什么", "可以", "需要", "一下", "我们", "你们", "这个", "那个", "是否",
}

// TokenizeKeywordText 生成可写入 simple 全文检索的关键词；重复词保留给 BM25 词频。
func TokenizeKeywordText(text string) []string {
	normalized := strings.ToLower(text)
	normalized = connectorRe.ReplaceAllString(normalized, "_")
	for _, phrase := range queryFillerPhrases {
		normalized = strings.ReplaceAll(normalized, phrase, " ")
	}

	var tokens []string
	tokens = append(tokens, latinTokenRe.FindAllString(normalized, -1)...)
	for _, run := range cjkRunRe.FindAllString(normalized, -1) {
		runes := []rune(run)
		if len(runes) == 2 {
			tokens = append(tokens, run)
		} else if len(runes) > 2 {
			for i := 0; i < len(runes)-1; i++ {
				tokens = append(tokens, string(runes[i:i+2]))
			}
		}
	}
	return tokens
}

// NormalizeEntity 统一实体大小写、空白和标点。
func NormalizeEntity(value string) string {
	normalized := strings.ToLower(strings.TrimSpace(value))
	normalized = connectorRe.ReplaceAllString(normalized, "_")
	normalized = entityCleanRe.ReplaceAllString(normalized, "")
	runes := []rune(normalized)
	if len(runes) > 128 {
		normalized = string(runes[:128])
	}
	return normalized
}
