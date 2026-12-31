package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
)

func TestReindexPendingPreservesReadyDocuments(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		var req struct{ Input []string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		var data []map[string]interface{}
		for i := range req.Input {
			data = append(data, map[string]interface{}{"index": i, "embedding": []float32{1, 0}})
		}
		if err := json.NewEncoder(w).Encode(map[string]interface{}{"data": data}); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	cfg := &config.Settings{DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "pending.db"),
		EmbeddingBaseURL: srv.URL, EmbeddingAPIKey: "test", EmbeddingModel: "test", EmbeddingDimensions: 2,
		EmbeddingTimeout: 5, KnowledgeChunkSize: 700, KnowledgeMinChunkChars: 1}
	db, err := store.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.InitDB(); err != nil {
		t.Fatal(err)
	}
	kb, err := db.CreateKnowledgeBase("owner", "资料", "", "private", true)
	if err != nil {
		t.Fatal(err)
	}
	var ids []int64
	for i, status := range []string{store.DocStatusQueued, store.DocStatusFailed, store.DocStatusReady} {
		id, err := db.UpsertKnowledgeDocument(&models.KnowledgeDocument{KnowledgeBaseID: kb.ID, Path: string(rune('a'+i)) + ".md",
			Title: "标题", CleanedText: "资料正文", EmbeddingModel: "test", Status: status, Revision: 9})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	if err := reindexPending(cfg, []string{"--limit", "1"}); err != nil {
		t.Fatal(err)
	}
	first, err := db.GetKnowledgeDocument(ids[0])
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.GetKnowledgeDocument(ids[1])
	if err != nil {
		t.Fatal(err)
	}
	if first.Status != store.DocStatusQueued || second.Status != store.DocStatusReady {
		t.Fatal("应优先且仅恢复一份失败文档")
	}
	if err := reindexPending(cfg, []string{"--limit", "100"}); err != nil {
		t.Fatal(err)
	}
	ready, err := db.GetKnowledgeDocument(ids[2])
	if err != nil || ready.Revision != 9 {
		t.Fatalf("已就绪文档被重建: %+v %v", ready, err)
	}
	legacy, err := db.UpsertKnowledgeDocument(&models.KnowledgeDocument{KnowledgeBaseID: kb.ID, Path: "legacy.md", Title: "旧模型文档", CleanedText: "资料正文", Status: store.DocStatusReady, EmbeddingModel: "legacy", Revision: 9})
	if err != nil {
		t.Fatal(err)
	}
	if err := reindexPending(cfg, []string{"--limit", "100", "--include-outdated"}); err != nil {
		t.Fatal(err)
	}
	migrated, err := db.GetKnowledgeDocument(legacy)
	if err != nil || migrated.EmbeddingModel != cfg.EmbeddingModel || migrated.Revision != 10 {
		t.Fatalf("迁移失败: %+v %v", migrated, err)
	}
	if calls.Load() != 3 {
		t.Fatalf("调用次数异常: %d", calls.Load())
	}
}
