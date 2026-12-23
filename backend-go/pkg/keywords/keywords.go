// Package keywords 提供轻量中文关键词分词与 BM25（rag 与 store 共用的中立包）。
// 中文按二元词组，英文和型号保留整词。对齐 Python app/rag/keywords.py 与 graph.normalize_entity。
package keywords

import (
	"math"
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

// QueryCoverage 查询中的唯一关键词有多少出现在资料里。
func QueryCoverage(queryTokens []string, documentTokens string) float64 {
	querySet := make(map[string]struct{}, len(queryTokens))
	for _, t := range queryTokens {
		querySet[t] = struct{}{}
	}
	if len(querySet) == 0 {
		return 0.0
	}
	documentSet := make(map[string]struct{})
	for _, t := range strings.Fields(documentTokens) {
		documentSet[t] = struct{}{}
	}
	matched := 0
	for t := range querySet {
		if _, ok := documentSet[t]; ok {
			matched++
		}
	}
	coverage := float64(matched) / float64(len(querySet))
	// 型号、订单状态等 Latin/数字整词允许独立构成精确匹配。
	var exactTokens []string
	for t := range querySet {
		if strings.ContainsAny(t, "abcdefghijklmnopqrstuvwxyz0123456789") {
			exactTokens = append(exactTokens, t)
		}
	}
	if len(exactTokens) > 0 {
		allExact := true
		for _, t := range exactTokens {
			if _, ok := documentSet[t]; !ok {
				allExact = false
				break
			}
		}
		if allExact {
			return 1.0
		}
	}
	return coverage
}

// BM25Scores 对 SQLite 测试/小规模资料计算 BM25；生产 PG 使用 ts_rank。
func BM25Scores(queryTokens []string, documentsTokens []string) []float64 {
	const k1, b = 1.5, 0.75
	scores := make([]float64, len(documentsTokens))
	if len(queryTokens) == 0 || len(documentsTokens) == 0 {
		return scores
	}

	tokenized := make([][]string, len(documentsTokens))
	lengths := make([]float64, len(documentsTokens))
	var totalLen float64
	for i, doc := range documentsTokens {
		tokenized[i] = strings.Fields(doc)
		lengths[i] = float64(len(tokenized[i]))
		totalLen += lengths[i]
	}
	averageLength := totalLen / float64(len(documentsTokens))

	docFrequency := make(map[string]int)
	for _, tokens := range tokenized {
		seen := make(map[string]struct{}, len(tokens))
		for _, t := range tokens {
			if _, ok := seen[t]; !ok {
				seen[t] = struct{}{}
				docFrequency[t]++
			}
		}
	}

	queryCounts := make(map[string]int)
	for _, t := range queryTokens {
		queryCounts[t]++
	}

	total := float64(len(documentsTokens))
	for i, tokens := range tokenized {
		counts := make(map[string]int, len(tokens))
		for _, t := range tokens {
			counts[t]++
		}
		score := 0.0
		for token, queryFrequency := range queryCounts {
			frequency := counts[token]
			if frequency == 0 {
				continue
			}
			documentCount := docFrequency[token]
			inverseFrequency := math.Log(1.0 + (total-float64(documentCount)+0.5)/(float64(documentCount)+0.5))
			denominator := float64(frequency) + k1*(1.0-b+b*lengths[i]/averageLength)
			score += inverseFrequency * float64(frequency) * (k1 + 1.0) / denominator * float64(queryFrequency)
		}
		scores[i] = score
	}
	return scores
}

// ReciprocalRankFusion 融合不同检索通道的名次。
func ReciprocalRankFusion(rankings [][]int64, k int) map[int64]float64 {
	scores := make(map[int64]float64)
	for _, ranking := range rankings {
		for position, key := range ranking {
			scores[key] += 1.0 / (float64(k) + float64(position+1))
		}
	}
	return scores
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
