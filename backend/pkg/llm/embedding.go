package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
)

// EmbeddingClient Embedding 客户端
type EmbeddingClient struct {
	baseURL    string
	apiKey     string
	model      string
	dimensions int
	timeout    time.Duration
	client     *http.Client
	configured bool
	batchSize  int
}

// NewEmbeddingClient 创建 Embedding 客户端
func NewEmbeddingClient(cfg *config.Settings) *EmbeddingClient {
	baseURL := strings.TrimSpace(cfg.EmbeddingBaseURL)
	apiKey := cfg.EmbeddingAPIKey
	provider := strings.ToLower(strings.TrimSpace(cfg.EmbeddingProvider))
	if provider == "" {
		provider = "openai_compatible"
	}
	batchSize := cfg.EmbeddingBatchSize
	timeout := cfg.EmbeddingTimeout
	if provider == "ollama" {
		if baseURL == "" {
			baseURL = "http://127.0.0.1:11434/v1"
		}
		if parsed, err := url.Parse(baseURL); err == nil {
			switch strings.TrimRight(parsed.Path, "/") {
			case "", "/api":
				parsed.Path = "/v1"
			}
			baseURL = parsed.String()
		}
		// Ollama 自托管接口使用占位值，绝不借用云端 LLM 密钥。
		if apiKey == "" {
			apiKey = "ollama"
		}
		if batchSize <= 0 {
			batchSize = 8
		}
		if timeout <= 0 {
			timeout = 120
		}
	} else {
		if baseURL == "" {
			baseURL = cfg.LLMBaseURL
		}
		if apiKey == "" {
			apiKey = cfg.LLMAPIKey
		}
		if batchSize <= 0 {
			batchSize = 32
		}
		if timeout <= 0 {
			timeout = 20
		}
	}
	parsed, parseErr := url.Parse(baseURL)
	validURL := parseErr == nil && parsed.Host != "" && (parsed.Scheme == "http" || parsed.Scheme == "https") && parsed.User == nil
	configured := validURL && apiKey != "" && cfg.EmbeddingModel != "" && (provider == "ollama" || provider == "openai_compatible")

	return &EmbeddingClient{
		baseURL:    baseURL,
		apiKey:     apiKey,
		model:      cfg.EmbeddingModel,
		dimensions: cfg.EmbeddingDimensions,
		timeout:    time.Duration(timeout * float64(time.Second)),
		client: &http.Client{
			Timeout: time.Duration(timeout * float64(time.Second)),
		},
		configured: configured,
		batchSize:  batchSize,
	}
}

type embeddingRequest struct {
	Input interface{} `json:"input"` // string 或 []string
	Model string      `json:"model"`
	// 不传 dimensions：与 Python 端一致，BAAI 等固定维度模型不支持自定义维度，
	// 返回维度是否匹配由本地校验（EmbedBatch 后比对）。
}

type embeddingResponse struct {
	Data []struct {
		Embedding []float32 `json:"embedding"`
		Index     int       `json:"index"`
	} `json:"data"`
	Model string `json:"model"`
	Usage struct {
		PromptTokens int `json:"prompt_tokens"`
		TotalTokens  int `json:"total_tokens"`
	} `json:"usage"`
}

// IsConfigured 检查是否已配置
func (c *EmbeddingClient) IsConfigured() bool {
	return c.configured
}

// Embed 生成单个文本的向量
func (c *EmbeddingClient) Embed(ctx context.Context, text string) ([]float32, error) {
	if !c.configured {
		return nil, fmt.Errorf("embedding client not configured")
	}

	vectors, err := c.EmbedBatch(ctx, []string{text})
	if err != nil {
		return nil, err
	}
	if len(vectors) == 0 {
		return nil, fmt.Errorf("no embedding returned")
	}
	return vectors[0], nil
}

// MaxInputRunes 为已知 BERT 模型提供保守的输入预算，预留特殊 Token 空间。
// 未知模型不推测其上下文窗口，继续使用调用方的切分设置。
func (c *EmbeddingClient) MaxInputRunes() int {
	switch c.model {
	case "BAAI/bge-large-zh-v1.5", "BAAI/bge-large-en-v1.5":
		return 480
	case "bge-m3", "bge-m3:latest", "BAAI/bge-m3", "Pro/BAAI/bge-m3":
		return 2000
	default:
		return 0
	}
}

// EmbedBatch 分批生成向量，批内排序后按原输入顺序合并。
func (c *EmbeddingClient) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if !c.configured {
		return nil, fmt.Errorf("embedding client not configured")
	}
	batchSize := c.batchSize
	if batchSize <= 0 {
		batchSize = 32
	}
	const batchDelay = 1 * time.Second // 批次之间延迟 1 秒，避免触发 RPM 限制
	result := make([][]float32, 0, len(texts))
	for start := 0; start < len(texts); start += batchSize {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		end := start + batchSize
		if end > len(texts) {
			end = len(texts)
		}
		for i := start; i < end; i++ {
			if strings.TrimSpace(texts[i]) == "" {
				return nil, fmt.Errorf("embedding input %d is empty", i+1)
			}
		}
		vectors, err := c.embedBatch(ctx, texts[start:end])
		if err != nil {
			return nil, fmt.Errorf("embedding inputs %d-%d: %w", start+1, end, err)
		}
		result = append(result, vectors...)

		// 在批次之间添加延迟（除了最后一批）
		if end < len(texts) {
			select {
			case <-time.After(batchDelay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return result, nil
}

// embedBatch 发送单批并校验返回数量、索引与维度。
func (c *EmbeddingClient) embedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	req := embeddingRequest{
		Input: texts,
		Model: c.model,
	}

	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	endpoint := strings.TrimSuffix(c.baseURL, "/") + "/embeddings"
	httpReq, err := http.NewRequestWithContext(ctx, "POST", endpoint, strings.NewReader(string(reqBody)))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("embedding API error: %s", readHTTPErrorBody(resp))
	}

	var apiResp embeddingResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	if len(apiResp.Data) != len(texts) {
		return nil, fmt.Errorf("embedding count mismatch: got %d, want %d", len(apiResp.Data), len(texts))
	}
	// 按 index 排序结果
	result := make([][]float32, len(texts))
	for _, data := range apiResp.Data {
		if data.Index < 0 || data.Index >= len(result) || result[data.Index] != nil || len(data.Embedding) == 0 {
			return nil, fmt.Errorf("invalid embedding at index %d", data.Index)
		}
		if c.dimensions > 0 && len(data.Embedding) != c.dimensions {
			return nil, fmt.Errorf("embedding dimension mismatch: got %d, want %d", len(data.Embedding), c.dimensions)
		}
		result[data.Index] = data.Embedding
	}

	return result, nil
}

// Close 关闭客户端
func (c *EmbeddingClient) Close() error {
	c.client.CloseIdleConnections()
	return nil
}

// CosineSimilarity 计算余弦相似度
func CosineSimilarity(a, b []float32) float64 {
	if len(a) != len(b) {
		return 0
	}

	var dotProduct, normA, normB float64
	for i := range a {
		dotProduct += float64(a[i]) * float64(b[i])
		normA += float64(a[i]) * float64(a[i])
		normB += float64(b[i]) * float64(b[i])
	}

	if normA == 0 || normB == 0 {
		return 0
	}

	return dotProduct / (math.Sqrt(normA) * math.Sqrt(normB))
}

// readHTTPErrorBody 读取 HTTP 错误响应体并格式化为错误消息（包内共享工具函数）。
func readHTTPErrorBody(resp *http.Response) string {
	if resp == nil {
		return "empty response"
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return fmt.Sprintf("status %d; read response body failed: %v", resp.StatusCode, err)
	}
	message := strings.TrimSpace(string(body))
	if message == "" {
		return fmt.Sprintf("status %d", resp.StatusCode)
	}
	runes := []rune(message)
	if len(runes) > 800 {
		message = string(runes[:800]) + "…"
	}
	return fmt.Sprintf("status %d: %s", resp.StatusCode, message)
}
