package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
)

func TestEmbeddingBatchLimitAndOrder(t *testing.T) {
	var sizes []int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		sizes = append(sizes, len(req.Input))
		if len(req.Input) > 32 {
			http.Error(w, "too many inputs", 400)
			return
		}
		data := make([]map[string]interface{}, 0, len(req.Input))
		for i := len(req.Input) - 1; i >= 0; i-- {
			n, err := strconv.Atoi(req.Input[i])
			if err != nil {
				t.Error(err)
				return
			}
			data = append(data, map[string]interface{}{"index": i, "embedding": []float32{float32(n), 1}})
		}
		if err := json.NewEncoder(w).Encode(map[string]interface{}{"data": data}); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()
	c := NewEmbeddingClient(&config.Settings{EmbeddingBaseURL: srv.URL, EmbeddingAPIKey: "test", EmbeddingModel: "test", EmbeddingDimensions: 2, EmbeddingTimeout: 5})
	texts := make([]string, 70)
	for i := range texts {
		texts[i] = strconv.Itoa(i)
	}
	vectors, err := c.EmbedBatch(context.Background(), texts)
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(sizes) != "[32 32 6]" {
		t.Fatalf("批次大小错误: %v", sizes)
	}
	for i, v := range vectors {
		if v[0] != float32(i) {
			t.Fatalf("顺序错误: %d %v", i, v)
		}
	}
}

func TestEmbeddingFailureDoesNotReturnPartialVectors(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 2 {
			http.Error(w, "test rejection", 400)
			return
		}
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
	c := NewEmbeddingClient(&config.Settings{EmbeddingBaseURL: srv.URL, EmbeddingAPIKey: "test", EmbeddingModel: "test", EmbeddingTimeout: 5})
	texts := make([]string, 33)
	for i := range texts {
		texts[i] = "text"
	}
	vectors, err := c.EmbedBatch(context.Background(), texts)
	if vectors != nil || err == nil || !strings.Contains(err.Error(), "33-33") {
		t.Fatalf("错误批次没有明确报错: %v %v", vectors, err)
	}
}

func TestEmbeddingValidatesDimensionsAndEmptyInput(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte("{\"data\":[{\"index\":0,\"embedding\":[1]}]}"))
	}))
	defer srv.Close()
	c := NewEmbeddingClient(&config.Settings{EmbeddingBaseURL: srv.URL, EmbeddingAPIKey: "test", EmbeddingModel: "test", EmbeddingDimensions: 2, EmbeddingTimeout: 5})
	if _, err := c.EmbedBatch(context.Background(), []string{" "}); err == nil || calls != 0 {
		t.Fatal("空文本不应发送请求")
	}
	if _, err := c.EmbedBatch(context.Background(), []string{"资料"}); err == nil || !strings.Contains(err.Error(), "dimension mismatch") {
		t.Fatalf("未校验维度: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := c.EmbedBatch(ctx, []string{"资料"}); err != context.Canceled {
		t.Fatalf("取消未生效: %v", err)
	}
}

func TestOllamaOpenAICompatibilityWithoutCloudKey(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/v1/embeddings" {
			t.Errorf("错误端点: %s", r.URL.Path)
		}
		if r.Header.Get("Authorization") != "Bearer ollama" {
			t.Error("不应借用云端 LLM 密钥")
		}
		var req struct {
			Input []string
			Model string
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		if len(req.Input) > 2 || req.Model != "bge-m3" {
			t.Error("Ollama 模型或批次设置错误")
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
	c := NewEmbeddingClient(&config.Settings{EmbeddingProvider: "ollama", EmbeddingBaseURL: srv.URL + "/api",
		EmbeddingModel: "bge-m3", EmbeddingDimensions: 2, EmbeddingBatchSize: 2, LLMAPIKey: "cloud-key-must-not-be-used"})
	if !c.IsConfigured() {
		t.Fatal("无云端密钥的 Ollama 应可用")
	}
	if _, err := c.EmbedBatch(context.Background(), []string{"中文一", "中文二", "中文三"}); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Fatalf("未使用配置批次: %d", calls)
	}
}
