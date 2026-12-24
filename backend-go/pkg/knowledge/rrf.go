package knowledge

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
