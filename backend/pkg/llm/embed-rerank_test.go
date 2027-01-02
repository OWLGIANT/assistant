package llm

import (
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
)

func TestRerankClientDoesNotReuseOllamaEmbeddingEndpoint(t *testing.T) {
	cfg := &config.Settings{
		EmbeddingProvider: "ollama",
		EmbeddingBaseURL:  "http://172.19.0.4:11434/v1",
		EmbeddingAPIKey:   "ollama",
	}
	if NewRerankClientWithSettings(cfg, "", "", 20).Configured() {
		t.Fatal("Ollama 不支持 /rerank，不应把 Embedding 地址当作精排端点")
	}

	explicit := NewRerankClientWithSettings(cfg, "http://127.0.0.1:8899", "", 20)
	if !explicit.Configured() {
		t.Fatal("显式配置精排地址后应可用")
	}
}

func TestRerankClientFallsBackToNonOllamaEmbeddingEndpoint(t *testing.T) {
	cfg := &config.Settings{
		EmbeddingProvider: "openai_compatible",
		EmbeddingBaseURL:  "https://api.example.com/v1",
		EmbeddingAPIKey:   "test-key",
	}
	if !NewRerankClientWithSettings(cfg, "", "", 20).Configured() {
		t.Fatal("兼容 OpenAI 的 Embedding 服务仍应支持复用端点做精排")
	}
}
