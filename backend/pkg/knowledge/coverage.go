package knowledge

import "strings"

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
