package tool

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
)

func TestHybridSemanticDiscovery(t *testing.T) {
	t.Setenv("BOCHA_API_KEY", "test")
	RegisterBuiltin(nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Input []string }
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Error(err)
			return
		}
		var data []map[string]any
		for i, text := range req.Input {
			if text == "带伞" {
				t.Error("重复向量化")
			}
			v := []float32{0, 1}
			if strings.HasPrefix(text, "web_search ") {
				v = []float32{1, 0}
			}
			data = append(data, map[string]any{"index": i, "embedding": v})
		}
		json.NewEncoder(w).Encode(map[string]any{"data": data})
	}))
	defer srv.Close()
	cfg := &config.Settings{EmbeddingBaseURL: srv.URL, EmbeddingAPIKey: "test", EmbeddingModel: "test"}
	p := NewPolicy()
	search := func() []ToolSpec { return p.Hybrid(context.Background(), cfg, "带伞", []float32{1, 0}) }
	if got := search(); len(got) == 0 || got[0].Name != "web_search" {
		t.Fatalf("语义召回失败: %v", got)
	}
	p.Overrides[[2]string{"tool", "web_search"}] = false
	for _, spec := range search() {
		if spec.Name == "web_search" {
			t.Fatal("返回停用工具")
		}
	}
}
