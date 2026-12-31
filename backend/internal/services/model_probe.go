package services

import (
	"context"
	"fmt"
	"time"

	"github.com/OWLGIANT/assistant/pkg/llm"
)

// 模型连接探测：对指定协议端点发一次最小真实请求，验证 BaseURL / Key / 模型 ID 可用。
// 对齐 Trae/ZCode 的"添加模型后测试连接"体验，失败时透传服务商原始错误。

// SupportedProtocol 判断协议是否受支持。
func SupportedProtocol(protocol string) bool {
	switch protocol {
	case "openai", "anthropic", "gemini":
		return true
	default:
		return false
	}
}

// ProbeModelResult 探测结果。
type ProbeModelResult struct {
	OK       bool   `json:"ok"`
	Model    string `json:"model,omitempty"`
	Reply    string `json:"reply,omitempty"`
	Usage    *llm.Usage `json:"usage,omitempty"`
	Error    string `json:"error,omitempty"`
	Duration int64  `json:"duration_ms"`
}

// ProbeModel 对指定配置发一次最小请求（max_tokens 限制在 16，控制探测成本）。
// timeout 建议不超过 30 秒。
func ProbeModel(protocol, baseURL, apiKey, modelID string, maxOutput int, timeout time.Duration) ProbeModelResult {
	if maxOutput <= 0 || maxOutput > 64 {
		maxOutput = 16
	}
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()

	client, err := llm.NewProtocolClient(protocol, llm.Config{
		Provider: protocol,
		Model:    modelID,
		APIKey:   apiKey,
		BaseURL:  baseURL,
		Timeout:  timeout,
	})
	if err != nil {
		return ProbeModelResult{OK: false, Error: err.Error(), Duration: time.Since(start).Milliseconds()}
	}
	defer client.Close()

	resp, err := client.Invoke(ctx, llm.Request{
		Messages:  []llm.Message{{Role: llm.RoleUser, Content: "ping"}},
		MaxTokens: maxOutput,
	})
	if err != nil {
		return ProbeModelResult{OK: false, Error: err.Error(), Duration: time.Since(start).Milliseconds()}
	}
	return ProbeModelResult{
		OK:       true,
		Model:    resp.Model,
		Reply:    resp.Content,
		Usage:    &resp.Usage,
		Duration: time.Since(start).Milliseconds(),
	}
}

// FormatProbeError 生成给用户看的错误摘要（保留服务商原始报错）。
func FormatProbeError(result ProbeModelResult) string {
	if result.Error == "" {
		return ""
	}
	return fmt.Sprintf("测试失败（%d ms）：%s", result.Duration, result.Error)
}
