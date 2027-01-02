// Package llm 提供 Rerank（打分）功能。
//
// ## 知识库检索的完整流程
//
// 检索流程分为四个阶段：召回 → 打分 → 排序 → 过滤
//
//   1. 召回（Recall）- 从海量文档中快速找出候选集
//      - 方法：Embedding 向量检索（余弦相似度）
//      - 输入：用户查询
//      - 输出：Top 100-200 个候选文档
//      - 实现：embedding.go 中的 EmbeddingClient
//
//   2. 打分（Scoring）- 对候选文档精确打分 ← Rerank 在这里
//      - 方法：Rerank 模型直接预测查询和文档的相关性
//      - 输入：查询 + 候选文档列表
//      - 输出：每个文档的相关性分数
//      - 实现：本文件的 RerankClient
//
//   3. 排序（Ranking）- 按分数从高到低排列
//      - 方法：直接按 Rerank 返回的分数排序
//      - 输出：排序后的文档列表
//
//   4. 过滤（Filtering）- 应用业务规则筛选
//      - 方法：分数阈值、去重、权限过滤等
//      - 输出：最终返回给用户的 Top N 结果
//
// ## 什么是 Rerank？
//
// Rerank（重排序/精排）是检索流程中的**打分**阶段，用于对召回的候选文档进行精确的相关性打分。
//
// ## 为什么需要召回 + 打分两阶段？
//
// 知识库可能有成千上万条文档，不可能对所有文档都用 Rerank 精确打分（太慢、成本太高）。
// 因此采用"快速召回 + 精确打分"的策略：
//
//   阶段 1：召回（Embedding 向量检索）
//     - 目标：从 10 万条文档中快速找出 Top 100-200 候选
//     - 方法：把查询和文档都转成向量，计算余弦相似度
//     - 特点：速度快（毫秒级），召回率高，但精度中等
//     - 实现：embedding.go 中的 EmbeddingClient
//
//   阶段 2：打分（Rerank 精确评分）
//     - 目标：对 100-200 个候选文档精确打分
//     - 方法：把"查询+文档"拼接后输入模型，直接预测相关性分数
//     - 特点：速度慢（秒级），精度高
//     - 实现：本文件的 RerankClient
//
// ## Embedding（召回）vs Rerank（打分）的区别
//
//   | 维度       | Embedding（召回）              | Rerank（打分）                    |
//   |----------|------------------------------|--------------------------------|
//   | 检索阶段    | 第 1 阶段：召回                 | 第 2 阶段：打分                    |
//   | 输入方式    | 分别计算查询向量和文档向量          | 把查询和文档拼接成一个文本输入          |
//   | 计算方式    | 余弦相似度（向量点积）             | 交叉编码器模型（Transformer 交互）    |
//   | 速度       | 快（毫秒级）                    | 慢（每个文档都要过一次模型）           |
//   | 精度       | 中等（无法捕捉查询和文档的深层交互）  | 高（模型直接判断相关性）             |
//   | 适用规模    | 百万级                        | 百级                            |
//
// ## 完整检索流程示例
//
//   用户查询："深度学习的反向传播算法原理"
//
//   阶段 1: 召回（Embedding）
//     查询向量 = Embed("深度学习的反向传播算法原理")
//     → [0.12, -0.34, 0.56, ..., 0.89]  // 1024 维向量
//
//     从向量数据库中找出余弦相似度最高的 100 条文档：
//     - 文档 42: "反向传播算法详解" (相似度 0.89)
//     - 文档 157: "神经网络训练方法" (相似度 0.85)
//     - 文档 893: "梯度下降与优化器" (相似度 0.82)
//     - ... (共 100 条候选)
//
//   阶段 2: 打分（Rerank）
//     输入: query="深度学习的反向传播算法原理"
//           documents=[文档42, 文档157, ..., 文档893]  // 100 条候选
//
//     Rerank 模型对每条文档精确打分：
//     - 拼接: "查询: 深度学习的反向传播算法原理\n文档: 反向传播算法详解..."
//     - 模型输出: 相关性分数 0.95
//
//     打分结果：
//     - 文档 42: 0.95
//     - 文档 893: 0.91
//     - 文档 157: 0.88
//     - ...
//
//   阶段 3: 排序
//     按 Rerank 分数降序排列：
//     1. 文档 42 (0.95)
//     2. 文档 893 (0.91)
//     3. 文档 157 (0.88)
//     ...
//
//   阶段 4: 过滤
//     - 应用分数阈值（如 score > 0.7）
//     - 去重（同一文档只保留一次）
//     - 权限过滤（用户无权访问的文档剔除）
//     - 返回 Top 10
//
//   注意：Rerank 的排序可能和 Embedding 的排序不同！
//   Embedding 只看向量相似度，Rerank 能理解查询和文档的真实语义相关性。
//
// ## 为什么不直接用 Rerank 对所有文档打分？
//
//   假设知识库有 10 万条文档：
//   - 只用 Embedding 召回: 10 万次向量比较（快，但精度不够）
//   - 只用 Rerank 打分: 10 万次模型推理（太慢，可能需要几分钟）
//   - 召回 + 打分: 10 万次向量比较 + 100 次模型推理（又快又准）
//
// ## 本文件实现
//
// RerankClient 封装了 Rerank API 调用，负责检索流程中的**打分**阶段：
//   - Rerank(query, documents, topN) - 对候选文档精确打分
//   - 返回 []RerankResult - 包含文档索引和相关性分数
//
// 典型用法（完整四阶段）：
//   // 阶段 1: 召回
//   embeddingClient := NewEmbeddingClient(cfg)
//   queryVec, _ := embeddingClient.Embed(ctx, userQuery)
//   candidates := vectorDB.Search(queryVec, 100)  // 召回 100 个候选
//
//   // 阶段 2: 打分
//   rerankClient := NewRerankClient(cfg)
//   scored, _ := rerankClient.Rerank(ctx, userQuery, candidates, 0)
//   // scored[i].Index = 文档在 candidates 中的位置
//   // scored[i].Score = 相关性分数（越高越相关）
//
//   // 阶段 3: 排序（Rerank API 已经按分数降序返回，可跳过）
//
//   // 阶段 4: 过滤
//   var filtered []Document
//   for _, result := range scored {
//       if result.Score > 0.7 {  // 分数阈值
//           doc := candidates[result.Index]
//           if hasPermission(user, doc) {  // 权限过滤
//               filtered = append(filtered, doc)
//           }
//       }
//       if len(filtered) >= 10 {  // Top N
//           break
//       }
//   }
package llm

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
)

// RerankClient 打分客户端，用于对召回的候选文档进行精确的相关性打分。
// 在检索流程的第 2 阶段（打分），Rerank 模型对候选文档逐个评分，输出每个文档的相关性分数。
type RerankClient struct {
	baseURL string        // API 端点地址
	apiKey  string        // 认证密钥
	model   string        // Rerank 模型名称
	timeout time.Duration // 请求超时时间
	client  *http.Client  // HTTP 客户端
}

// NewRerankClient 创建 Rerank 客户端，从配置中读取默认设置。
func NewRerankClient(cfg *config.Settings) *RerankClient {
	if cfg == nil {
		return NewRerankClientWithSettings(nil, "", "", 20)
	}
	return NewRerankClientWithSettings(cfg, cfg.RerankBaseURL, cfg.RerankModel, cfg.RerankTimeout)
}

// NewRerankClientWithSettings 创建 Rerank 客户端，允许用户级检索设置覆盖环境配置。
// 配置优先级：用户传入 > cfg.Rerank* > cfg.Embedding* > cfg.LLM*（逐级降级）。
// Ollama 只提供 Embedding/对话接口，不支持 /rerank，因此不把 Embedding 地址回退给精排，
// 避免每次检索都向 Ollama 发一个必 404 的请求再白等一次失败。
func NewRerankClientWithSettings(cfg *config.Settings, baseURL, model string, timeoutSeconds float64) *RerankClient {
	resolvedBaseURL := strings.TrimSpace(baseURL)
	apiKey := ""
	if cfg != nil {
		if resolvedBaseURL == "" {
			resolvedBaseURL = cfg.RerankBaseURL
		}
		provider := strings.ToLower(strings.TrimSpace(cfg.EmbeddingProvider))
		if resolvedBaseURL == "" && provider != "ollama" {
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

// rerankRequest Rerank API 请求格式。
type rerankRequest struct {
	Model     string   `json:"model"`           // Rerank 模型名称
	Query     string   `json:"query"`           // 用户查询文本
	Documents []string `json:"documents"`       // 待打分的候选文档列表
	TopN      int      `json:"top_n,omitempty"` // 返回前 N 个结果（0 表示全部）
}

// rerankResponse Rerank API 响应格式。
type rerankResponse struct {
	Results []struct {
		Index          int     `json:"index"`           // 文档在输入列表中的索引
		RelevanceScore float64 `json:"relevance_score"` // 相关性分数（越高越相关）
	} `json:"results"`
	Model string `json:"model"` // 实际使用的模型名
}

// RerankResult 单个文档的打分结果。
type RerankResult struct {
	Index int     // 文档在原始列表中的索引
	Score float64 // 相关性分数
}

// Configured 表示精排服务地址与密钥均已具备，可跳过无效请求。
func (c *RerankClient) Configured() bool {
	return c != nil && strings.TrimSpace(c.baseURL) != "" && strings.TrimSpace(c.apiKey) != ""
}

// Rerank 对候选文档进行精确打分，返回按分数降序排列的结果。
// query: 用户查询文本；documents: 候选文档列表；topN: 返回前 N 个结果（0 表示返回全部）。
// 返回结果已按 Score 降序排列（API 保证），调用方可直接用于排序和过滤阶段。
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

// Close 关闭客户端，释放空闲连接。
func (c *RerankClient) Close() error {
	c.client.CloseIdleConnections()
	return nil
}
