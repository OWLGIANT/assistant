package knowledge

import (
	"math"
	"strings"
)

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
