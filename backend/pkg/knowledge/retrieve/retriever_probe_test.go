package retrieve

import (
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
)

// TestProbeCandidateScores 导出每条评测查询在终选前的候选分数分布，
// 用于离线扫描无答案兜底门槛。仅当设置 PROBE_OUT 环境变量时执行。
func TestProbeCandidateScores(t *testing.T) {
	out := os.Getenv("PROBE_OUT")
	if out == "" {
		t.Skip("PROBE_OUT not set")
	}
	file, err := os.Open(os.Getenv("PROBE_CASES"))
	if err != nil {
		t.Fatalf("open cases: %v", err)
	}
	defer file.Close()
	cases, err := LoadEvaluationCasesJSONL(file)
	if err != nil {
		t.Fatalf("load cases: %v", err)
	}

	cfg := config.LoadSettings()
	db, err := store.NewStore(cfg)
	if err != nil {
		t.Fatalf("store: %v", err)
	}
	defer db.Close()
	r := NewRetriever(db, cfg)

	userID := os.Getenv("PROBE_USER")
	type cand struct {
		Doc        string   `json:"doc"`
		ChunkIndex int      `json:"chunk_index"`
		Similarity float64  `json:"similarity"`
		RRF        float64  `json:"rrf"`
		Rerank     *float64 `json:"rerank,omitempty"`
		Channels   string   `json:"channels"`
	}
	type row struct {
		Query      string   `json:"query"`
		NoAnswer   bool     `json:"no_answer"`
		Expected   []string `json:"expected"`
		Status     string   `json:"status"`
		Candidates []cand   `json:"candidates"`
	}

	f, err := os.Create(out)
	if err != nil {
		t.Fatalf("create out: %v", err)
	}
	defer f.Close()
	enc := json.NewEncoder(f)

	// PROBE_SKIP：跳过前 N 条（配合已有输出文件做断点续跑）。
	skip := 0
	if v := os.Getenv("PROBE_SKIP"); v != "" {
		fmt.Sscanf(v, "%d", &skip)
	}
	for i, tc := range cases {
		if i < skip {
			continue
		}
		rec := row{Query: tc.Query, NoAnswer: tc.ExpectedNoAnswer, Expected: tc.RelevantDocumentKeys}
		kbIDs, err := db.ListSearchableKnowledgeBaseIDs(userID)
		if err != nil || len(kbIDs) == 0 {
			rec.Status = "no_scope"
			_ = enc.Encode(rec)
			continue
		}
		prep, failure := r.prepareRetrieval(tc.Query, userID, kbIDs, RetrievalOverrides{})
		if failure != nil {
			rec.Status = string(failure.Status)
			_ = enc.Encode(rec)
			continue
		}
		qv, failure := r.vectorizeQuery(t.Context(), tc.Query, prep, kbIDs)
		if failure != nil {
			rec.Status = string(failure.Status)
			_ = enc.Encode(rec)
			continue
		}
		rows := r.searchHybrid(t.Context(), tc.Query, qv, kbIDs, RetrievalOverrides{}, prep)
		if os.Getenv("PROBE_RERANK") == "1" {
			rows = r.rerankCandidates(t.Context(), tc.Query, rows, prep)
		}
		rec.Status = "ok"
		for _, c := range rows {
			doc := NormalizeDocumentKey(c.DocumentPath)
			if doc == "" {
				doc = NormalizeDocumentKey(c.Title)
			}
			channels := ""
			for _, ch := range c.RecallChannels {
				channels += ch + ","
			}
			rec.Candidates = append(rec.Candidates, cand{
				Doc: doc, ChunkIndex: c.ChunkIndex,
				Similarity: c.Similarity, RRF: c.RRFScore, Rerank: c.RerankScore, Channels: channels,
			})
		}
		_ = enc.Encode(rec)
	}
}
