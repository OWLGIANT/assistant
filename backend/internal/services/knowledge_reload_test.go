package services

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
)

func TestSingleDocumentReload(t *testing.T) {
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
	defer server.Close()
	cfg := &config.Settings{DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "reload.db"), EmbeddingBaseURL: server.URL,
		EmbeddingAPIKey: "test", EmbeddingModel: "test", EmbeddingDimensions: 2, EmbeddingTimeout: 5,
		KnowledgeChunkSize: 512, KnowledgeMinChunkChars: 1}
	db, err := store.NewStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.InitDB(); err != nil {
		t.Fatal(err)
	}
	kb, err := db.CreateKnowledgeBase("owner", "资料", "", "public", true)
	if err != nil {
		t.Fatal(err)
	}
	first, err := db.UpsertKnowledgeDocument(&models.KnowledgeDocument{KnowledgeBaseID: kb.ID, Path: "one.md",
		Title: "旧标题", CleanedText: "人工校对稿", SourceContent: []byte("# 原始标题\n\n原始文档内容，供单文件重载使用。"),
		Status: store.DocStatusFailed, EmbeddingModel: "legacy-model"})
	if err != nil {
		t.Fatal(err)
	}
	second, err := db.UpsertKnowledgeDocument(&models.KnowledgeDocument{KnowledgeBaseID: kb.ID, Path: "two.md",
		Title: "第二份", CleanedText: "第二份保持原样", Status: store.DocStatusReady, EmbeddingModel: "test"})
	if err != nil {
		t.Fatal(err)
	}
	svc := NewKnowledgeService(db, cfg)
	if _, err := svc.ReloadDocumentSource(first, "other"); HTTPStatus(err) != 403 {
		t.Fatalf("应拒绝非所有者: %v", err)
	}
	result, err := svc.ReloadDocumentSource(first, "owner")
	if err != nil {
		t.Fatal(err)
	}
	if result["id"] != first || result["status"] != store.DocStatusQueued {
		t.Fatalf("重载结果异常: %+v", result)
	}
	before, err := db.GetKnowledgeDocument(first)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(before.CleanedText, "原始文档内容") {
		t.Fatalf("没有从原始文件解析: %s", before.CleanedText)
	}
	if err := svc.IndexDocument(context.Background(), first); err != nil {
		t.Fatal(err)
	}
	got, err := db.GetKnowledgeDocument(first)
	if err != nil || got.Status != store.DocStatusReady || got.ChunkCount < 1 {
		t.Fatalf("单文件索引失败: %+v %v", got, err)
	}
	if got.EmbeddingModel != cfg.EmbeddingModel {
		t.Fatalf("旧模型标签未更新: %s", got.EmbeddingModel)
	}
	indexed, err := db.ListKnowledgeChunks(first)
	if err != nil {
		t.Fatal(err)
	}
	for _, chunk := range indexed {
		if chunk.EmbeddingModel != cfg.EmbeddingModel {
			t.Fatal("片段被误标为旧模型")
		}
	}
	other, err := db.GetKnowledgeDocument(second)
	if err != nil || other.CleanedText != "第二份保持原样" || other.Status != store.DocStatusReady {
		t.Fatalf("影响了其他文件: %+v %v", other, err)
	}
	if calls.Load() != 1 {
		t.Fatalf("预期一次向量调用，得到 %d", calls.Load())
	}
	if _, err := svc.ReloadDocumentSource(second, "owner"); HTTPStatus(err) != 422 {
		t.Fatalf("无源文件应报错: %v", err)
	}

	if _, err := svc.RetryDocument(first, "owner"); err != nil {
		t.Fatal(err)
	}
	claimed, err := db.ClaimKnowledgeDocumentIndex(first)
	if err != nil || !claimed {
		t.Fatalf("领取失败: %v", err)
	}
	claimed, err = db.ClaimKnowledgeDocumentIndex(first)
	if err != nil || claimed {
		t.Fatalf("同文件重复领取: %v", err)
	}
	if _, err := svc.RetryDocument(first, "owner"); HTTPStatus(err) != 409 {
		t.Fatalf("应拒绝重复索引: %v", err)
	}
	if _, err := svc.ReloadDocumentSource(first, "owner"); HTTPStatus(err) != 409 {
		t.Fatalf("应拒绝处理中重载: %v", err)
	}
	if _, err := svc.UpdateDocument(first, "owner", map[string]interface{}{"title": "改稿", "cleaned_text": "不能覆盖正在处理的稿件"}); HTTPStatus(err) != 409 {
		t.Fatalf("应拒绝处理中改稿: %v", err)
	}
}

// TestLongDocumentEmbeddingLimits 模拟供应商同时限制单条输入与批次数量。
func TestLongDocumentEmbeddingLimits(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		var req struct{ Input []string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if len(req.Input) > 32 {
			http.Error(w, "batch too large", 400)
			return
		}
		var data []map[string]interface{}
		for i, text := range req.Input {
			if len([]rune(text)) > 480 {
				http.Error(w, "input too long", 400)
				return
			}
			data = append(data, map[string]interface{}{"index": i, "embedding": []float32{1, 0}})
		}
		if err := json.NewEncoder(w).Encode(map[string]interface{}{"data": data}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	cfg := &config.Settings{DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "long.db"), EmbeddingBaseURL: server.URL,
		EmbeddingAPIKey: "test", EmbeddingModel: "BAAI/bge-large-zh-v1.5", EmbeddingDimensions: 2, EmbeddingTimeout: 5,
		KnowledgeChunkSize: 700, KnowledgeMinChunkChars: 1}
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
	body := strings.Repeat("这是一段没有标点的中文内容", 2000) + "末尾必须完整保存"
	id, err := db.UpsertKnowledgeDocument(&models.KnowledgeDocument{KnowledgeBaseID: kb.ID, Path: "long.md",
		Title: strings.Repeat("文件标题", 100), CleanedText: body, Status: store.DocStatusQueued, EmbeddingModel: cfg.EmbeddingModel})
	if err != nil {
		t.Fatal(err)
	}
	if err := NewKnowledgeService(db, cfg).IndexDocument(context.Background(), id); err != nil {
		t.Fatal(err)
	}
	chunks, err := db.ListKnowledgeChunks(id)
	if err != nil {
		t.Fatal(err)
	}
	var saved strings.Builder
	for _, chunk := range chunks {
		saved.WriteString(chunk.Content)
	}
	if saved.String() != body {
		t.Fatal("长文档正文被截断或改变")
	}
	if requests.Load() < 2 {
		t.Fatal("未覆盖多批向量请求")
	}
	got, err := db.GetKnowledgeDocument(id)
	if err != nil || got.Status != store.DocStatusReady {
		t.Fatalf("长文档未就绪: %+v %v", got, err)
	}
}
