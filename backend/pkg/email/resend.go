// Package email 邮件发送客户端与模板：当前支持 Resend HTTP API。
// 密钥通过环境变量注入，不落配置文件；未配置时调用方应走降级路径。
package email

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// DefaultBaseURL Resend API 地址；国内服务器可配 HTTP 代理访问。
const DefaultBaseURL = "https://api.resend.com"

// SendRequest 一封待发送的邮件。
type SendRequest struct {
	From    string // 发件人，如 "Assistant <noreply@example.com>"
	To      string // 收件人邮箱
	Subject string // 主题
	HTML    string // HTML 正文（内联样式，不依赖外部资源）
}

// Client Resend 邮件客户端。
type Client struct {
	apiKey  string
	from    string
	baseURL string
	http    *http.Client
}

// NewClient 创建客户端；proxy 为空时直连。api-key 为空表示邮件功能未启用。
func NewClient(apiKey, from, proxy string) *Client {
	transport := http.DefaultTransport
	if proxy != "" {
		if proxyURL, err := url.Parse(proxy); err == nil {
			transport = &http.Transport{Proxy: http.ProxyURL(proxyURL)}
		}
	}
	return &Client{
		apiKey:  apiKey,
		from:    from,
		baseURL: DefaultBaseURL,
		http:    &http.Client{Timeout: 15 * time.Second, Transport: transport},
	}
}

// Enabled 邮件功能是否已配置（API Key 和发件人均需配置）。
func (c *Client) Enabled() bool {
	return c != nil && strings.TrimSpace(c.apiKey) != "" && strings.TrimSpace(c.from) != ""
}

// From 返回默认发件人。
func (c *Client) From() string { return c.from }

// Send 通过 Resend API 发送邮件。
func (c *Client) Send(ctx context.Context, req SendRequest) error {
	if !c.Enabled() {
		return fmt.Errorf("邮件服务未配置")
	}
	if req.From == "" {
		req.From = c.from
	}
	body, err := json.Marshal(map[string]string{
		"from":    req.From,
		"to":      req.To,
		"subject": req.Subject,
		"html":    req.HTML,
	})
	if err != nil {
		return fmt.Errorf("构造邮件请求失败: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/emails", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("构造邮件请求失败: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.apiKey)

	resp, err := c.http.Do(httpReq)
	if err != nil {
		return fmt.Errorf("发送邮件请求失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// 截断响应体，避免把超长内容塞进错误信息。
		detail, _ := io.ReadAll(io.LimitReader(resp.Body, 300))
		return fmt.Errorf("邮件服务返回 %d: %s", resp.StatusCode, string(detail))
	}
	return nil
}
