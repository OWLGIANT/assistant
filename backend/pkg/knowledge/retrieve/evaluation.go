package retrieve

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strings"
)

// EvaluationCase 是离线检索评测集中的一条标注样本。
// ChunkKey 格式与系统内稳定标识一致："documentID:chunkIndex"。
type EvaluationHop struct {
	Query string   `json:"query"`
	Keys  []string `json:"keys"`
}
type EvaluationCase struct {
	Hops                 []EvaluationHop `json:"hops,omitempty"`
	Query                string          `json:"query"`
	RelevantChunkKeys    []string        `json:"relevant_chunk_keys,omitempty"`
	RelevantDocumentIDs  []int64         `json:"relevant_document_ids,omitempty"`
	RelevantDocumentKeys []string        `json:"relevant_document_keys,omitempty"`
	ExpectedIntent       string          `json:"expected_intent,omitempty"`
	ExpectedNoAnswer     bool            `json:"expected_no_answer,omitempty"`
	Notes                string          `json:"notes,omitempty"`
}

// QueryEvaluationResult 是单条查询在召回、排序和最终结果层的指标。
type QueryEvaluationResult struct {
	HopHits               []bool   `json:"hop_hits,omitempty"`
	Query                 string   `json:"query"`
	Intent                string   `json:"intent,omitempty"`
	RetrievedKeys         []string `json:"retrieved_keys"`
	RetrievedDocIDs       []int64  `json:"retrieved_doc_ids"`
	RetrievedDocumentKeys []string `json:"retrieved_document_keys"`
	RecallAt5             float64  `json:"recall_at_5"`
	RecallAt10            float64  `json:"recall_at_10"`
	RecallAt30            float64  `json:"recall_at_30"`
	PrecisionAt5          float64  `json:"precision_at_5"`
	MRRAt10               float64  `json:"mrr_at_10"`
	NDCGAt10              float64  `json:"ndcg_at_10"`
	DocumentHit           bool     `json:"document_hit"`
	DocumentKeyHits       []string `json:"document_key_hits,omitempty"`
	DocumentRecallAt10    float64  `json:"document_recall_at_10"`
	DocumentMRRAt10       float64  `json:"document_mrr_at_10"`
	ExpectedNoAnswer      bool     `json:"expected_no_answer,omitempty"`
	NoAnswerCorrect       bool     `json:"no_answer_correct,omitempty"`
	ExpectedIntentHit     bool     `json:"expected_intent_hit,omitempty"`
	Error                 string   `json:"error,omitempty"`
	// 原始标注信息，用于前端详细展示
	RelevantChunkKeys    []string        `json:"relevant_chunk_keys,omitempty"`
	RelevantDocumentIDs  []int64         `json:"relevant_document_ids,omitempty"`
	RelevantDocumentKeys []string        `json:"relevant_document_keys,omitempty"`
	Hops                 []EvaluationHop `json:"hops,omitempty"`
}

// EvaluationReport 汇总一个评测集的平均指标，用于调整默认策略而不是围绕单个案例手调。
type EvaluationReport struct {
	Cases                   int                     `json:"cases"`
	SuccessfulCases         int                     `json:"successful_cases"`
	ChunkLabeledCases       int                     `json:"chunk_labeled_cases"`
	DocumentLabeledCases    int                     `json:"document_labeled_cases"`
	DocumentKeyLabeledCases int                     `json:"document_key_labeled_cases"`
	NoAnswerCases           int                     `json:"no_answer_cases"`
	AvgRecallAt5            float64                 `json:"avg_recall_at_5"`
	AvgRecallAt10           float64                 `json:"avg_recall_at_10"`
	AvgRecallAt30           float64                 `json:"avg_recall_at_30"`
	AvgPrecisionAt5         float64                 `json:"avg_precision_at_5"`
	AvgMRRAt10              float64                 `json:"avg_mrr_at_10"`
	AvgNDCGAt10             float64                 `json:"avg_ndcg_at_10"`
	DocumentHitRate         float64                 `json:"document_hit_rate"`
	AvgDocumentRecallAt10   float64                 `json:"avg_document_recall_at_10"`
	AvgDocumentMRRAt10      float64                 `json:"avg_document_mrr_at_10"`
	NoAnswerAccuracy        float64                 `json:"no_answer_accuracy"`
	IntentAccuracy          float64                 `json:"intent_accuracy,omitempty"`
	Results                 []QueryEvaluationResult `json:"results"`
}

// SearchFunc 让评测器可以复用正式 Retriever，也可以在测试中注入假检索结果。
type SearchFunc func(ctx context.Context, query string) (*KnowledgeRetrieval, error)

type evaluationCaseFile struct {
	Hops                 []EvaluationHop `json:"hops,omitempty"`
	Query                string          `json:"query"`
	RelevantChunkKeys    []string        `json:"relevant_chunk_keys"`
	RelevantDocumentIDs  []int64         `json:"relevant_document_ids"`
	RelevantDocumentKeys []string        `json:"relevant_document_keys"`
	Expected             []string        `json:"expected"`
	ExpectedIntent       string          `json:"expected_intent"`
	ExpectedNoAnswer     *bool           `json:"expected_no_answer"`
	Notes                string          `json:"notes"`
	Challenge            string          `json:"challenge"`
}

// LoadEvaluationCasesJSONL 读取 JSONL 评测集。
// 同时支持新 schema（relevant_*）和项目早期的 {"expected":["document-slug"]} 格式。
func LoadEvaluationCasesJSONL(reader io.Reader) ([]EvaluationCase, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	cases := make([]EvaluationCase, 0)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var raw evaluationCaseFile
		if err := json.Unmarshal([]byte(line), &raw); err != nil {
			return nil, fmt.Errorf("evaluation jsonl line %d: %w", lineNo, err)
		}
		if strings.TrimSpace(raw.Query) == "" {
			return nil, fmt.Errorf("evaluation jsonl line %d: query is required", lineNo)
		}
		notes := raw.Notes
		if notes == "" {
			notes = raw.Challenge
		}
		documentKeys := make([]string, 0, len(raw.RelevantDocumentKeys)+len(raw.Expected))
		documentKeys = append(documentKeys, raw.RelevantDocumentKeys...)
		documentKeys = append(documentKeys, raw.Expected...)
		expectedNoAnswer := raw.ExpectedNoAnswer != nil && *raw.ExpectedNoAnswer
		if raw.Expected != nil && len(raw.Expected) == 0 {
			expectedNoAnswer = true
		}
		hasLabel := len(raw.RelevantChunkKeys)+len(raw.RelevantDocumentIDs)+len(documentKeys) > 0
		if expectedNoAnswer && (hasLabel || len(raw.Hops) > 0) {
			return nil, fmt.Errorf("第%d行：无答案不能同时标注相关证据", lineNo)
		}
		if len(raw.Hops) > 0 {
			if len(raw.Hops) < 2 || len(raw.Hops) > 6 {
				return nil, fmt.Errorf("第%d行：多跳题应包含 2 至 6 步", lineNo)
			}
			for _, hop := range raw.Hops {
				if strings.TrimSpace(hop.Query) == "" || len(hop.Keys) == 0 {
					return nil, fmt.Errorf("第%d行：每跳需填写 query 和 keys", lineNo)
				}
			}
		}
		cases = append(cases, EvaluationCase{Hops: raw.Hops,
			Query:                raw.Query,
			RelevantChunkKeys:    raw.RelevantChunkKeys,
			RelevantDocumentIDs:  raw.RelevantDocumentIDs,
			RelevantDocumentKeys: documentKeys,
			ExpectedIntent:       raw.ExpectedIntent,
			ExpectedNoAnswer:     expectedNoAnswer,
			Notes:                notes,
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read evaluation jsonl: %w", err)
	}
	return cases, nil
}

// RunRetrievalEvaluation 顺序执行评测集并汇总 Recall/MRR/nDCG/Precision/文档命中率。
func RunRetrievalEvaluation(ctx context.Context, cases []EvaluationCase, search SearchFunc) EvaluationReport {
	report := EvaluationReport{Cases: len(cases), Results: make([]QueryEvaluationResult, 0, len(cases))}
	if search == nil {
		return report
	}

	var chunkSums QueryEvaluationResult
	var docRecallSum, docMRRSum float64
	documentEvaluationCases := 0
	documentHitCases := 0
	intentCases := 0
	intentHits := 0
	for _, tc := range cases {
		if ctx.Err() != nil {
			break
		}
		profile := AnalyzeQueryProfile(tc.Query)
		result := QueryEvaluationResult{
			Query:                tc.Query,
			Intent:               profile.Intent,
			ExpectedNoAnswer:     tc.ExpectedNoAnswer,
			ExpectedIntentHit:    tc.ExpectedIntent == "",
			RelevantChunkKeys:    tc.RelevantChunkKeys,
			RelevantDocumentIDs:  tc.RelevantDocumentIDs,
			RelevantDocumentKeys: tc.RelevantDocumentKeys,
			Hops:                 tc.Hops,
		}
		var retrieval *KnowledgeRetrieval
		var err error
		if len(tc.Hops) == 0 {
			retrieval, err = search(ctx, tc.Query)
		} else {
			// 固定查询逐跳回放。前一步未命中时不泄露下一步的桥接实体。
			retrieval = &KnowledgeRetrieval{Status: StatusNoMatch}
			result.HopHits = make([]bool, len(tc.Hops))
			seen := map[string]bool{}
			for i, hop := range tc.Hops {
				if ctx.Err() != nil {
					return report
				}
				var step *KnowledgeRetrieval
				step, err = search(ctx, hop.Query)
				if err != nil || step == nil {
					break
				}
				for _, c := range step.Chunks {
					key := ChunkKey(c.DocumentID, c.ChunkIndex)
					for _, want := range hop.Keys {
						if key == want {
							result.HopHits[i] = true
						}
					}
					if !seen[key] {
						retrieval.Chunks = append(retrieval.Chunks, c)
						seen[key] = true
					}
				}
				if !result.HopHits[i] {
					break
				}
			}
		}
		if err != nil {
			result.Error = err.Error()
			report.Results = append(report.Results, result)
			continue
		}
		report.SuccessfulCases++
		if retrieval != nil {
			result.RetrievedKeys = make([]string, 0, len(retrieval.Chunks))
			result.RetrievedDocIDs = make([]int64, 0, len(retrieval.Chunks))
			result.RetrievedDocumentKeys = make([]string, 0, len(retrieval.Chunks))
			for _, chunk := range retrieval.Chunks {
				result.RetrievedKeys = append(result.RetrievedKeys, ChunkKey(chunk.DocumentID, chunk.ChunkIndex))
				result.RetrievedDocIDs = append(result.RetrievedDocIDs, chunk.DocumentID)
				result.RetrievedDocumentKeys = append(result.RetrievedDocumentKeys,
					NormalizeDocumentKey(chunk.DocumentPath), NormalizeDocumentKey(chunk.DocumentTitle))
			}
			if tc.ExpectedNoAnswer {
				result.NoAnswerCorrect = len(retrieval.Chunks) == 0 &&
					(retrieval.Status == StatusNoMatch || retrieval.Status == StatusEmpty)
			}
		}

		if len(tc.RelevantChunkKeys) > 0 {
			report.ChunkLabeledCases++
			relevant := make(map[string]struct{}, len(tc.RelevantChunkKeys))
			for _, key := range tc.RelevantChunkKeys {
				relevant[key] = struct{}{}
			}
			result.RecallAt5 = recallAtK(result.RetrievedKeys, relevant, 5)
			result.RecallAt10 = recallAtK(result.RetrievedKeys, relevant, 10)
			result.RecallAt30 = recallAtK(result.RetrievedKeys, relevant, 30)
			result.PrecisionAt5 = precisionAtK(result.RetrievedKeys, relevant, 5)
			result.MRRAt10 = mrrAtK(result.RetrievedKeys, relevant, 10)
			result.NDCGAt10 = ndcgAtK(result.RetrievedKeys, relevant, 10)
			chunkSums.RecallAt5 += result.RecallAt5
			chunkSums.RecallAt10 += result.RecallAt10
			chunkSums.RecallAt30 += result.RecallAt30
			chunkSums.PrecisionAt5 += result.PrecisionAt5
			chunkSums.MRRAt10 += result.MRRAt10
			chunkSums.NDCGAt10 += result.NDCGAt10
		}

		if len(tc.RelevantDocumentIDs) > 0 || len(tc.RelevantDocumentKeys) > 0 {
			report.DocumentLabeledCases++
		}
		if len(tc.RelevantDocumentIDs) > 0 {
			docs := make(map[int64]struct{}, len(tc.RelevantDocumentIDs))
			for _, id := range tc.RelevantDocumentIDs {
				docs[id] = struct{}{}
			}
			for _, id := range result.RetrievedDocIDs {
				if _, ok := docs[id]; ok {
					result.DocumentHit = true
					break
				}
			}
		}

		if len(tc.RelevantDocumentKeys) > 0 {
			report.DocumentKeyLabeledCases++
			result.DocumentKeyHits, result.DocumentRecallAt10, result.DocumentMRRAt10 =
				documentKeyMetrics(retrieval, tc.RelevantDocumentKeys)
			if len(result.DocumentKeyHits) > 0 {
				result.DocumentHit = true
			}
			docRecallSum += result.DocumentRecallAt10
			docMRRSum += result.DocumentMRRAt10
		}

		if len(tc.RelevantDocumentIDs) > 0 || len(tc.RelevantDocumentKeys) > 0 {
			documentEvaluationCases++
			if result.DocumentHit {
				documentHitCases++
			}
		}

		if tc.ExpectedNoAnswer {
			report.NoAnswerCases++
			if result.NoAnswerCorrect {
				report.NoAnswerAccuracy++
			}
		}

		if tc.ExpectedIntent != "" {
			intentCases++
			result.ExpectedIntentHit = profile.Intent == tc.ExpectedIntent
			if result.ExpectedIntentHit {
				intentHits++
			}
		}

		report.Results = append(report.Results, result)
	}

	if report.ChunkLabeledCases > 0 {
		n := float64(report.ChunkLabeledCases)
		report.AvgRecallAt5 = chunkSums.RecallAt5 / n
		report.AvgRecallAt10 = chunkSums.RecallAt10 / n
		report.AvgRecallAt30 = chunkSums.RecallAt30 / n
		report.AvgPrecisionAt5 = chunkSums.PrecisionAt5 / n
		report.AvgMRRAt10 = chunkSums.MRRAt10 / n
		report.AvgNDCGAt10 = chunkSums.NDCGAt10 / n
	}
	if documentEvaluationCases > 0 {
		report.DocumentHitRate = float64(documentHitCases) / float64(documentEvaluationCases)
	}
	if report.DocumentKeyLabeledCases > 0 {
		report.AvgDocumentRecallAt10 = docRecallSum / float64(report.DocumentKeyLabeledCases)
		report.AvgDocumentMRRAt10 = docMRRSum / float64(report.DocumentKeyLabeledCases)
	}
	if report.NoAnswerCases > 0 {
		report.NoAnswerAccuracy /= float64(report.NoAnswerCases)
	}
	if intentCases > 0 {
		report.IntentAccuracy = float64(intentHits) / float64(intentCases)
	}
	return report
}

// ChunkKey 返回跨模块稳定的片段键。
func ChunkKey(documentID int64, chunkIndex int) string {
	return fmt.Sprintf("%d:%d", documentID, chunkIndex)
}

// NormalizeDocumentKey 把路径、文件名或标题转成可比较的 slug。
func NormalizeDocumentKey(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = filepath.Base(value)
	if ext := filepath.Ext(value); ext != "" {
		value = strings.TrimSuffix(value, ext)
	}
	value = strings.ToLower(value)
	value = strings.NewReplacer("_", "-", " ", "-", "/", "-", "\\", "-").Replace(value)
	value = strings.Trim(value, "-")
	return value
}

func documentKeyMetrics(retrieval *KnowledgeRetrieval, expected []string) ([]string, float64, float64) {
	if retrieval == nil || len(expected) == 0 {
		return nil, 0, 0
	}
	matched := make(map[string]struct{})
	firstRank := 0
	for rank, chunk := range retrieval.Chunks {
		for _, key := range expected {
			if documentMatchesKey(chunk, key) {
				matched[key] = struct{}{}
				if firstRank == 0 {
					firstRank = rank + 1
				}
			}
		}
	}
	hits := make([]string, 0, len(matched))
	for key := range matched {
		hits = append(hits, key)
	}
	recall := float64(len(matched)) / float64(len(expected))
	mrr := 0.0
	if firstRank > 0 {
		mrr = 1.0 / float64(firstRank)
	}
	return hits, recall, mrr
}

func documentMatchesKey(chunk RetrievedChunk, expected string) bool {
	target := NormalizeDocumentKey(expected)
	if target == "" {
		return false
	}
	pathKey := NormalizeDocumentKey(chunk.DocumentPath)
	titleKey := NormalizeDocumentKey(chunk.DocumentTitle)
	if pathKey == target || titleKey == target {
		return true
	}
	// 兼容 expected 是不带扩展名的文件名，而 DocumentPath 是相对/绝对路径的情况。
	return strings.Contains(strings.ToLower(chunk.DocumentPath), strings.ToLower(expected)) ||
		strings.Contains(pathKey, target) || strings.Contains(titleKey, target)
}

func recallAtK(retrieved []string, relevant map[string]struct{}, k int) float64 {
	if len(relevant) == 0 {
		return 0
	}
	hits := 0
	limit := minInt(k, len(retrieved))
	for i := 0; i < limit; i++ {
		if _, ok := relevant[retrieved[i]]; ok {
			hits++
		}
	}
	return float64(hits) / float64(len(relevant))
}

func precisionAtK(retrieved []string, relevant map[string]struct{}, k int) float64 {
	limit := minInt(k, len(retrieved))
	if limit == 0 {
		return 0
	}
	hits := 0
	for i := 0; i < limit; i++ {
		if _, ok := relevant[retrieved[i]]; ok {
			hits++
		}
	}
	return float64(hits) / float64(limit)
}

func mrrAtK(retrieved []string, relevant map[string]struct{}, k int) float64 {
	limit := minInt(k, len(retrieved))
	for i := 0; i < limit; i++ {
		if _, ok := relevant[retrieved[i]]; ok {
			return 1.0 / float64(i+1)
		}
	}
	return 0
}

func ndcgAtK(retrieved []string, relevant map[string]struct{}, k int) float64 {
	limit := minInt(k, len(retrieved))
	dcg := 0.0
	for i := 0; i < limit; i++ {
		if _, ok := relevant[retrieved[i]]; ok {
			dcg += 1.0 / math.Log2(float64(i+2))
		}
	}
	idcg := 0.0
	idealHits := minInt(k, len(relevant))
	for i := 0; i < idealHits; i++ {
		idcg += 1.0 / math.Log2(float64(i+2))
	}
	if idcg == 0 {
		return 0
	}
	return dcg / idcg
}
