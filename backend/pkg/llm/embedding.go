package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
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
}

// NewEmbeddingClient 创建 Embedding 客户端
func NewEmbeddingClient(cfg *config.Settings) *EmbeddingClient {
	baseURL := cfg.EmbeddingBaseURL
	apiKey := cfg.EmbeddingAPIKey

	// 如果未配置，使用 LLM 配置
	if baseURL == "" {
		baseURL = cfg.LLMBaseURL
	}
	if apiKey == "" {
		apiKey = cfg.LLMAPIKey
	}

	configured := baseURL != "" && apiKey != "" && cfg.EmbeddingModel != ""

	return &EmbeddingClient{
		baseURL:    baseURL,
		apiKey:     apiKey,
		model:      cfg.EmbeddingModel,
		dimensions: cfg.EmbeddingDimensions,
		timeout:    time.Duration(cfg.EmbeddingTimeout * float64(time.Second)),
		client: &http.Client{
			Timeout: time.Duration(cfg.EmbeddingTimeout * float64(time.Second)),
		},
		configured: configured,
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

// EmbedBatch 批量生成向量
func (c *EmbeddingClient) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	if !c.configured {
		return nil, fmt.Errorf("embedding client not configured")
	}

	if len(texts) == 0 {
		return [][]float32{}, nil
	}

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

	// 按 index 排序结果
	result := make([][]float32, len(texts))
	for _, data := range apiResp.Data {
		if data.Index < len(result) {
			result[data.Index] = data.Embedding
		}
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
