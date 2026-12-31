package services

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/tool"
)

func TestResearchFlow(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct{ Input []string }
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		var data []map[string]any
		for i, input := range request.Input {
			v := []float32{1, 0}
			if strings.Contains(input, "上级") {
				v = []float32{0, 1}
			}
			data = append(data, map[string]any{"embedding": v, "index": i})
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"data": data}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	dir := t.TempDir()
	cfg := &config.Settings{DatabaseURL: "sqlite://" + filepath.Join(dir, "test.db"), KnowledgeEnabled: true, KnowledgeTopK: 1, KnowledgeCandidateK: 8, KnowledgeHybridEnabled: true, KnowledgeKeywordCandidateK: 8, KnowledgeRRFK: 60, EmbeddingBaseURL: server.URL, EmbeddingAPIKey: "test", EmbeddingModel: "test", EmbeddingDimensions: 2, KnowledgeChunkSize: 512, KnowledgeMinChunkChars: 1}
	db, err := store.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.InitDB(); err != nil {
		t.Fatal(err)
	}
	kb, err := db.CreateKnowledgeBase("u", "组织", "", "private", true)
	if err != nil {
		t.Fatal(err)
	}
	ks := NewKnowledgeService(db, cfg)
	var keys []string
	for i, text := range []string{"张三所属部门是研发二部。", "研发二部的上级是技术中心。"} {
		id, err := db.UpsertKnowledgeDocument(&models.KnowledgeDocument{KnowledgeBaseID: kb.ID, Title: fmt.Sprintf("资料%d", i), Path: fmt.Sprintf("%d.md", i), CleanedText: text, EmbeddingModel: "test"})
		if err != nil {
			t.Fatal(err)
		}
		if err := ks.IndexDocument(ctx, id); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, fmt.Sprintf("%d:0", id))
	}
	first := ks.retriever.RetrieveKnowledge(ctx, "张三所属部门", "u", nil)
	if len(first.Chunks) != 1 || !strings.Contains(first.Chunks[0].Content, "张三") {
		t.Fatalf("首跳失败: %+v", first)
	}
	chat := &ChatService{store: db, cfg: cfg, retriever: ks.retriever}
	p := tool.NewPolicy()
	chat.startSearch(p, "u", []int64{kb.ID}, "张三所属部门", first, 500, 3, nil)
	var state researchState
	if err := json.Unmarshal(p.SaveResearch(), &state); err != nil {
		t.Fatal(err)
	}
	resumed := tool.NewPolicy()
	chat.attachSearch(resumed, "u", state)
	answer, refs, _ := resumed.KnowledgeSearch(ctx, map[string]any{"query": "研发二部上级"})
	if !strings.Contains(answer, "技术中心") || len(refs) != 1 {
		t.Fatalf("补查失败: %s %v", answer, refs)
	}
	path := filepath.Join(dir, "questions.jsonl")
	content := fmt.Sprintf(`{"query":"张三部门的上级","hops":[{"query":"张三所属部门","keys":["%s"]},{"query":"研发二部上级","keys":["%s"]}]}`, keys[0], keys[1])
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	ds := &store.EvaluationDataset{UserID: "u", KnowledgeBaseID: &kb.ID, CaseCount: 1, Name: "测评", FilePath: path}
	if err := db.CreateDataset(ctx, ds); err != nil {
		t.Fatal(err)
	}
	run := &store.EvaluationRun{UserID: "u", DatasetID: ds.ID, KnowledgeBaseID: &kb.ID, ConfigSnapshot: []byte(`{"top_k":1}`), TotalCases: 1}
	if err := db.CreateRun(ctx, run); err != nil {
		t.Fatal(err)
	}
	svc := NewEvaluationService(db, cfg, ks)
	svc.executeRun(ctx, run.ID)
	report, err := svc.GetRun(ctx, run.ID, "u")
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Results) != 1 || string(report.Results[0].HopHits) != "[true,true]" {
		t.Fatalf("%+v %v", report.Run, report.Results)
	}
}
