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

// RerankClient Rerank 精排客户端
type RerankClient struct {
	baseURL string
	apiKey  string
	model   string
	timeout time.Duration
	client  *http.Client
}

// NewRerankClient 创建 Rerank 客户端
func NewRerankClient(cfg *config.Settings) *RerankClient {
	if cfg == nil {
		return NewRerankClientWithSettings(nil, "", "", 20)
	}
	return NewRerankClientWithSettings(cfg, cfg.RerankBaseURL, cfg.RerankModel, cfg.RerankTimeout)
}

// NewRerankClientWithSettings 允许检索设置中的用户级 base URL/model 覆盖环境配置。
func NewRerankClientWithSettings(cfg *config.Settings, baseURL, model string, timeoutSeconds float64) *RerankClient {
	resolvedBaseURL := strings.TrimSpace(baseURL)
	apiKey := ""
	if cfg != nil {
		if resolvedBaseURL == "" {
			resolvedBaseURL = cfg.RerankBaseURL
		}
		if resolvedBaseURL == "" {
			resolvedBaseURL = cfg.EmbeddingBaseURL
		}
		if strings.TrimSpace(model) == "" {
			model = cfg.RerankModel
		}
		apiKey = cfg.RerankAPIKey
		if apiKey == "" {
			apiKey = cfg.EmbeddingAPIKey
		}
		if apiKey == "" {
			apiKey = cfg.LLMAPIKey
		}
	}
	if timeoutSeconds <= 0 {
		timeoutSeconds = 20
	}
	timeout := time.Duration(timeoutSeconds * float64(time.Second))

	return &RerankClient{
		baseURL: strings.TrimRight(resolvedBaseURL, "/"),
		apiKey:  apiKey,
		model:   strings.TrimSpace(model),
		timeout: timeout,
		client:  &http.Client{Timeout: timeout},
	}
}

type rerankRequest struct {
	Model     string   `json:"model"`
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n,omitempty"`
}

type rerankResponse struct {
	Results []struct {
		Index          int     `json:"index"`
		RelevanceScore float64 `json:"relevance_score"`
	} `json:"results"`
	Model string `json:"model"`
}

// RerankResult Rerank 结果
type RerankResult struct {
	Index int
	Score float64
}

// Rerank 对候选文档进行精排
func (c *RerankClient) Rerank(ctx context.Context, query string, documents []string, topN int) ([]RerankResult, error) {
	if c.baseURL == "" || c.apiKey == "" {
		return nil, fmt.Errorf("rerank client not configured")
	}

	req := rerankRequest{
		Model:     c.model,
		Query:     query,
		Documents: documents,
		TopN:      topN,
	}

	reqBody, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal request: %w", err)
	}

	endpoint := strings.TrimSuffix(c.baseURL, "/") + "/rerank"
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
		return nil, fmt.Errorf("rerank API error: %s", readHTTPErrorBody(resp))
	}

	var apiResp rerankResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	results := make([]RerankResult, len(apiResp.Results))
	for i, r := range apiResp.Results {
		results[i] = RerankResult{
			Index: r.Index,
			Score: r.RelevanceScore,
		}
	}

	return results, nil
}

// Close 关闭客户端
func (c *RerankClient) Close() error {
	c.client.CloseIdleConnections()
	return nil
}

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
