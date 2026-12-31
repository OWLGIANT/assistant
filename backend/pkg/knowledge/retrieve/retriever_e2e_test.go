package retrieve

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/pgvector/pgvector-go"
)

// newFakeEmbeddingServer 启动假 Embedding 服务（OpenAI /embeddings 格式）。
// 语义约定：包含 "Go" 的文本映射为向量 [1,0,0,0]，其余为 [0,1,0,0]，
// 使"Go 语义"的查询与 Go 文档片段相似度为 1、与其他片段相似度为 0。
func newFakeEmbeddingServer(t *testing.T) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var req struct {
			Input []string `json:"input"`
			Model string   `json:"model"`
		}
		if err := json.Unmarshal(body, &req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		data := make([]map[string]interface{}, 0, len(req.Input))
		for _, text := range req.Input {
			var vec []float32
			if strings.Contains(text, "Go") {
				vec = []float32{1, 0, 0, 0}
			} else {
				vec = []float32{0, 1, 0, 0}
			}
			data = append(data, map[string]interface{}{"embedding": vec, "index": len(data)})
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data, "model": "test-embed"})
	}))
	t.Cleanup(srv.Close)
	return srv
}

func newTestRetriever(t *testing.T) (*Retriever, *store.Store, int64) {
	t.Helper()
	srv := newFakeEmbeddingServer(t)
	cfg := &config.Settings{
		AppName:     "test",
		APIV1Prefix: "/api/v1",
		DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "test.db"),

		KnowledgeEnabled:            true,
		KnowledgeTopK:               2,
		KnowledgeCandidateK:         8,
		KnowledgeHybridEnabled:      true,
		KnowledgeKeywordCandidateK:  8,
		KnowledgeKeywordMinCoverage: 0.1,
		KnowledgeGraphEnabled:       false,
		KnowledgeRRFK:               60,
		KnowledgeRerankEnabled:      false,
		KnowledgeParentChildEnabled: false,

		EmbeddingBaseURL:    srv.URL,
		EmbeddingAPIKey:     "test-key",
		EmbeddingModel:      "test-embed",
		EmbeddingDimensions: 4,
	}
	db, err := store.NewStore(cfg)
	if err != nil {
		t.Fatalf("创建测试存储失败: %v", err)
	}
	if err := db.InitDB(); err != nil {
		t.Fatalf("初始化表结构失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })

	kb, err := db.CreateKnowledgeBase("user-1", "测试知识库", "", "private", true)
	if err != nil {
		t.Fatalf("创建知识库失败: %v", err)
	}
	doc := &models.KnowledgeDocument{
		KnowledgeBaseID: kb.ID, Path: "docs/go.md", Title: "Go 指南",
		SourceFormat: "md", Status: "queued", EmbeddingModel: "test-embed", ContentHash: "hash-go",
	}
	chunks := []store.NewKnowledgeChunk{
		{ChunkIndex: 0, Content: "Go 语言快速上手指南", Section: "入门", SearchTokens: "go 语言 快速 上手 指南",
			Embedding: pgvector.NewVector([]float32{1, 0, 0, 0})},
		{ChunkIndex: 1, Content: "Python 基础语法教程", Section: "基础", SearchTokens: "python 基础 语法 教程",
			Embedding: pgvector.NewVector([]float32{0, 1, 0, 0})},
	}
	if _, err := db.ReplaceKnowledgeDocument(doc, chunks, nil); err != nil {
		t.Fatalf("写入文档与片段失败: %v", err)
	}
	return NewRetriever(db, cfg), db, kb.ID
}

// TestRetrieveKnowledgeHits 语义相关的查询命中 Go 片段并排在首位。
func TestRetrieveKnowledgeHits(t *testing.T) {
	r, _, kbID := newTestRetriever(t)

	result := r.RetrieveKnowledge(context.Background(), "Go 语言怎么上手", "user-1", []int64{kbID})
	if result.Status != StatusHits {
		t.Fatalf("状态 = %s, 期望 hits（错误信息: %s）", result.Status, result.ErrorMessage)
	}
	if len(result.Chunks) == 0 {
		t.Fatal("应返回至少一个片段")
	}
	if got := result.Chunks[0].Content; got != "Go 语言快速上手指南" {
		t.Fatalf("首位片段 = %q, 期望 Go 片段（全部: %v）", got, chunkContents(result.Chunks))
	}
	// 相关片段相似度 1，应高于 0。
	if result.Chunks[0].Score <= 0 {
		t.Fatalf("首位片段分数应大于 0: %v", result.Chunks[0].Score)
	}
}

// TestRetrieveKnowledgeRanking 查询另一语义时命中的片段排序正确；
// 语义无关的片段在向量和关键词两个通道都不进候选集，属正常过滤行为。
func TestRetrieveKnowledgeRanking(t *testing.T) {
	r, _, kbID := newTestRetriever(t)

	result := r.RetrieveKnowledge(context.Background(), "Python 怎么学", "user-1", []int64{kbID})
	if result.Status != StatusHits {
		t.Fatalf("状态 = %s, 期望 hits（错误信息: %s）", result.Status, result.ErrorMessage)
	}
	if len(result.Chunks) == 0 {
		t.Fatal("应返回至少一个片段")
	}
	if got := result.Chunks[0].Content; got != "Python 基础语法教程" {
		t.Fatalf("首位片段 = %q, 期望 Python 片段", got)
	}
}

// TestRetrieveKnowledgeDisabled 空知识库列表或空白查询直接返回 disabled。
func TestRetrieveKnowledgeDisabled(t *testing.T) {
	r, _, _ := newTestRetriever(t)

	if got := r.RetrieveKnowledge(context.Background(), "任意", "user-1", []int64{}); got.Status != StatusDisabled {
		t.Fatalf("空列表状态 = %s, 期望 disabled", got.Status)
	}
	if got := r.RetrieveKnowledge(context.Background(), "  ", "user-1", []int64{1}); got.Status != StatusDisabled {
		t.Fatalf("空白查询状态 = %s, 期望 disabled", got.Status)
	}
}

// TestRetrieveKnowledgeOwnership 其他用户看不到私有知识库的内容。
func TestRetrieveKnowledgeOwnership(t *testing.T) {
	r, _, kbID := newTestRetriever(t)

	result := r.RetrieveKnowledge(context.Background(), "Go 语言怎么上手", "user-2", []int64{kbID})
	if result.Status == StatusHits && len(result.Chunks) > 0 {
		t.Fatalf("user-2 不应命中 user-1 的私有知识库, 但返回了 %d 个片段", len(result.Chunks))
	}
}

func chunkContents(chunks []RetrievedChunk) []string {
	out := make([]string, 0, len(chunks))
	for _, c := range chunks {
		out = append(out, c.Content)
	}
	return out
}

func TestAutomaticHybridScope(t *testing.T) {
	r, _, id := newTestRetriever(t)
	opts := RetrievalOverrides{QueryVector: []float32{1, 0, 0, 0}, IncludeTrace: true}
	got := r.RetrieveKnowledgeWithOverrides(context.Background(), "Go 语言", "user-1", nil, opts)
	if len(got.Chunks) == 0 || got.Chunks[0].KnowledgeBaseID != id || got.Pipeline.VectorCandidates == 0 || got.Pipeline.KeywordCandidates == 0 {
		t.Fatalf("自动混合检索失败: %+v", got)
	}
	other := r.RetrieveKnowledgeWithOverrides(context.Background(), "Go 语言", "user-2", nil, opts)
	if other.Status != StatusEmpty {
		t.Fatalf("私有库越权: %+v", other)
	}
}

func TestMetadataAcrossLanes(t *testing.T) {
	r, db, id := newTestRetriever(t)
	doc, err := db.GetKnowledgeDocumentByPath("docs/go.md", &id)
	if err != nil {
		t.Fatal(err)
	}
	_, err = db.UpdateKnowledgeDocumentMetadata(doc.ID, map[string]any{"attributes": `{"部门":"研发_1"}`, "valid_from": "2024-01-01", "valid_until": "2025-01-01"})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		date, department string
		hits             bool
	}{{"2024-06-01", "研发_1", true}, {"2024-06-01", "研发%", false}, {"2026-01-01", "研发_1", false}} {
		filter := &MetadataFilter{Attributes: map[string]string{"部门": tc.department}, AsOf: tc.date}
		result := r.RetrieveKnowledgeWithOverrides(context.Background(), "Go 语言", "user-1", nil, RetrievalOverrides{MetadataFilter: filter, QueryVector: []float32{1, 0, 0, 0}})
		if (len(result.Chunks) > 0) != tc.hits {
			t.Fatalf("%v: %+v", tc, result)
		}
		for _, user := range []string{"user-1", "user-2"} {
			overview, count, e := db.ResearchDocuments(context.Background(), user, nil, StoreFilter(filter), "overview", "Python", 1)
			if e != nil || int(count) != len(overview) || len(overview) > 0 && !strings.Contains(overview[0].CleanedText, "Python") {
				t.Fatalf("概览 %v %v %d", overview, e, count)
			}
			list, total, err := db.ResearchDocuments(context.Background(), user, nil, StoreFilter(filter), "catalog", "go", 1)
			if err != nil || (len(list) > 0) != (tc.hits && user == "user-1") || int(total) != len(list) {
				t.Fatalf("%s %v %v %d", user, tc, err, total)
			}
		}
	}
}

func TestHopReplayStopsAtMissingEvidence(t *testing.T) {
	cases, err := LoadEvaluationCasesJSONL(strings.NewReader(`{"query":"负责人是谁","hops":[{"query":"部门","keys":["1:0"]},{"query":"上级","keys":["2:0"]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, missing := range []bool{false, true} {
		calls := 0
		got := RunRetrievalEvaluation(context.Background(), cases, func(ctx context.Context, q string) (*KnowledgeRetrieval, error) {
			calls++
			if missing {
				return &KnowledgeRetrieval{Status: StatusNoMatch}, nil
			}
			return &KnowledgeRetrieval{Status: StatusHits, Chunks: []RetrievedChunk{{DocumentID: int64(calls)}}}, nil
		})
		if (missing && calls != 1) || (!missing && calls != 2) || got.Results[0].HopHits[1] == missing {
			t.Fatal(got)
		}
	}
}
