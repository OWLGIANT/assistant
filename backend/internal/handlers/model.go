package handlers

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// ModelHandler 模型供应商 / 模型条目管理处理器（对齐 Trae/ZCode 的模型管理面板）。
// 明文 API Key 只在创建/更新请求出现一次，落库前加密，响应只回传末四位。
type ModelHandler struct {
	store *store.Store
	cfg   *config.Settings
}

// NewModelHandler 创建模型管理处理器。
func NewModelHandler(st *store.Store, cfg *config.Settings) *ModelHandler {
	return &ModelHandler{store: st, cfg: cfg}
}

// providerWithModels 供应商及其模型条目（列表接口的响应结构）。
type providerWithModels struct {
	models.ModelProvider
	Models []models.ModelConfig `json:"models"`
}

func trimString(v string) string { return strings.TrimSpace(v) }

func validateProtocol(protocol string) bool { return services.SupportedProtocol(protocol) }

// saveProviderCipher 先落库再加密补写密文；失败时回滚删除。
func (h *ModelHandler) saveProviderCipher(created *models.ModelProvider, apiKey string) error {
	cipherText, err := services.EncryptLLMKey(h.cfg.AppSecret, created.ID, apiKey)
	if err != nil {
		_, _ = h.store.DeleteModelProvider(created.ID, created.UserID)
		return err
	}
	if err := h.store.SetModelProviderCipher(created.ID, created.UserID, cipherText, services.LLMKeyLast4(apiKey)); err != nil {
		_, _ = h.store.DeleteModelProvider(created.ID, created.UserID)
		return err
	}
	created.KeyLast4 = services.LLMKeyLast4(apiKey)
	return nil
}

// List 列出当前用户的供应商及各自模型条目。
// @Summary 模型供应商列表
// @Tags 模型管理
// @Router /api/v1/models/providers [get]
func (h *ModelHandler) List(c *gin.Context) {
	userID := CurrentUserID(c)
	providers, err := h.store.ListModelProviders(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	items := make([]providerWithModels, 0, len(providers))
	for _, p := range providers {
		models_, err := h.store.ListModelConfigsByProvider(p.ID, userID)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
			return
		}
		if models_ == nil {
			models_ = []models.ModelConfig{}
		}
		items = append(items, providerWithModels{ModelProvider: p, Models: models_})
	}
	c.JSON(http.StatusOK, gin.H{
		"items":           items,
		"secret_configured": h.cfg.AppSecret != "",
	})
}

type providerInput struct {
	Name     string  `json:"name" binding:"required"`
	Protocol string  `json:"protocol" binding:"required"`
	BaseURL  string  `json:"base_url" binding:"required"`
	APIKey   string  `json:"api_key"` // 更新时留空表示沿用原 Key
	Enabled  *bool   `json:"enabled"`
}

func (h *ModelHandler) validateProviderInput(body *providerInput) (string, bool) {
	if !validateProtocol(body.Protocol) {
		return "protocol 仅支持 openai / anthropic / gemini", false
	}
	baseURL := trimString(body.BaseURL)
	if !strings.HasPrefix(baseURL, "https://") && !strings.HasPrefix(baseURL, "http://") {
		return "base_url 必须以 http(s):// 开头", false
	}
	return "", true
}

// CreateProvider 新增供应商。
// @Summary 新增模型供应商
// @Tags 模型管理
// @Router /api/v1/models/providers [post]
func (h *ModelHandler) CreateProvider(c *gin.Context) {
	var body providerInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "name、protocol、base_url 不能为空"})
		return
	}
	if msg, ok := h.validateProviderInput(&body); !ok {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": msg})
		return
	}
	apiKey := trimString(body.APIKey)
	if apiKey == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "api_key 不能为空"})
		return
	}
	if h.cfg.AppSecret == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "服务端未配置 APP_SECRET，无法加密保存 API Key"})
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	row := &models.ModelProvider{
		UserID:   CurrentUserID(c),
		Name:     trimString(body.Name),
		Protocol: body.Protocol,
		BaseURL:  trimString(body.BaseURL),
		Enabled:  enabled,
	}
	created, err := h.store.CreateModelProvider(row)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	// 密钥派生需要记录 ID，先落库再加密补写；失败回滚。
	if err := h.saveProviderCipher(created, apiKey); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, created)
}

// UpdateProvider 更新供应商；api_key 留空表示沿用原 Key。
// @Summary 更新模型供应商
// @Tags 模型管理
// @Router /api/v1/models/providers/{id} [put]
func (h *ModelHandler) UpdateProvider(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的 ID"})
		return
	}
	userID := CurrentUserID(c)
	existing, err := h.store.GetModelProvider(id, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if existing == nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": "供应商不存在"})
		return
	}
	var body providerInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "name、protocol、base_url 不能为空"})
		return
	}
	if msg, ok := h.validateProviderInput(&body); !ok {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": msg})
		return
	}
	fields := map[string]interface{}{
		"name":     trimString(body.Name),
		"protocol": body.Protocol,
		"base_url": trimString(body.BaseURL),
	}
	if body.Enabled != nil {
		fields["enabled"] = *body.Enabled
	}
	if err := h.store.UpdateModelProvider(id, userID, fields); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	// 提供了新 Key 才轮换密文。
	if apiKey := trimString(body.APIKey); apiKey != "" {
		if err := h.saveProviderCipher(existing, apiKey); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
			return
		}
	}
	updated, _ := h.store.GetModelProvider(id, userID)
	c.JSON(http.StatusOK, updated)
}

// DeleteProvider 删除供应商及其全部模型条目。
// @Summary 删除模型供应商
// @Tags 模型管理
// @Router /api/v1/models/providers/{id} [delete]
func (h *ModelHandler) DeleteProvider(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的 ID"})
		return
	}
	ok, err := h.store.DeleteModelProvider(id, CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "供应商不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

type modelInput struct {
	ModelID       string   `json:"model_id" binding:"required"`
	DisplayName   string   `json:"display_name"`
	MaxContext    int      `json:"max_context"`
	MaxOutput     int      `json:"max_output"`
	SupportsImage *bool    `json:"supports_image"`
	Temperature   *float64 `json:"temperature"`
	Enabled       *bool    `json:"enabled"`
	SortOrder     *int     `json:"sort_order"`
}

// CreateModel 在供应商下新增模型条目。
// @Summary 新增模型条目
// @Tags 模型管理
// @Router /api/v1/models/providers/{id}/models [post]
func (h *ModelHandler) CreateModel(c *gin.Context) {
	providerID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的 ID"})
		return
	}
	userID := CurrentUserID(c)
	provider, err := h.store.GetModelProvider(providerID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if provider == nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": "供应商不存在"})
		return
	}
	var body modelInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "model_id 不能为空"})
		return
	}
	displayName := trimString(body.DisplayName)
	if displayName == "" {
		displayName = trimString(body.ModelID)
	}
	row := &models.ModelConfig{
		ProviderID:  providerID,
		UserID:      userID,
		ModelID:     trimString(body.ModelID),
		DisplayName: displayName,
		MaxContext:  body.MaxContext,
		MaxOutput:   body.MaxOutput,
		Temperature: 0.7,
		Enabled:     true,
	}
	if row.MaxContext <= 0 {
		row.MaxContext = 128000
	}
	if row.MaxOutput <= 0 {
		row.MaxOutput = 4096
	}
	if body.SupportsImage != nil {
		row.SupportsImage = *body.SupportsImage
	}
	if body.Temperature != nil {
		row.Temperature = *body.Temperature
	}
	if body.Enabled != nil {
		row.Enabled = *body.Enabled
	}
	if body.SortOrder != nil {
		row.SortOrder = *body.SortOrder
	}
	created, err := h.store.CreateModelConfig(row)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, created)
}

// UpdateModel 更新模型条目。
// @Summary 更新模型条目
// @Tags 模型管理
// @Router /api/v1/models/configs/{id} [put]
func (h *ModelHandler) UpdateModel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的 ID"})
		return
	}
	userID := CurrentUserID(c)
	existing, err := h.store.GetModelConfig(id, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if existing == nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": "模型不存在"})
		return
	}
	var body modelInput
	_ = c.ShouldBindJSON(&body)
	fields := map[string]interface{}{}
	if v := trimString(body.ModelID); v != "" {
		fields["model_id"] = v
	}
	if v := trimString(body.DisplayName); v != "" {
		fields["display_name"] = v
	}
	if body.MaxContext > 0 {
		fields["max_context"] = body.MaxContext
	}
	if body.MaxOutput > 0 {
		fields["max_output"] = body.MaxOutput
	}
	if body.SupportsImage != nil {
		fields["supports_image"] = *body.SupportsImage
	}
	if body.Temperature != nil {
		fields["temperature"] = *body.Temperature
	}
	if body.Enabled != nil {
		fields["enabled"] = *body.Enabled
	}
	if body.SortOrder != nil {
		fields["sort_order"] = *body.SortOrder
	}
	if err := h.store.UpdateModelConfig(id, userID, fields); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	updated, _ := h.store.GetModelConfig(id, userID)
	c.JSON(http.StatusOK, updated)
}

// DeleteModel 删除模型条目。
// @Summary 删除模型条目
// @Tags 模型管理
// @Router /api/v1/models/configs/{id} [delete]
func (h *ModelHandler) DeleteModel(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的 ID"})
		return
	}
	ok, err := h.store.DeleteModelConfig(id, CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "模型不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// ListEnabled 聊天模型选择器数据源：全部启用的模型条目（带供应商协议信息）。
// @Summary 启用的模型列表
// @Tags 模型管理
// @Router /api/v1/models/enabled [get]
func (h *ModelHandler) ListEnabled(c *gin.Context) {
	userID := CurrentUserID(c)
	configs, err := h.store.ListEnabledModelConfigs(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	type enabledModel struct {
		models.ModelConfig
		Protocol string `json:"protocol"`
		Provider string `json:"provider"`
	}
	items := make([]enabledModel, 0, len(configs))
	for _, cfg := range configs {
		prov, err := h.store.GetModelProvider(cfg.ProviderID, userID)
		if err != nil || prov == nil || !prov.Enabled {
			continue // 供应商缺失或禁用时跳过
		}
		items = append(items, enabledModel{ModelConfig: cfg, Protocol: prov.Protocol, Provider: prov.Name})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// TestModelConfig 对已保存的模型条目发一次最小真实请求验证连通。
// @Summary 测试模型连接
// @Tags 模型管理
// @Router /api/v1/models/configs/{id}/test [post]
func (h *ModelHandler) TestModelConfig(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的 ID"})
		return
	}
	userID := CurrentUserID(c)
	cfgRow, err := h.store.GetModelConfig(id, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if cfgRow == nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": "模型不存在"})
		return
	}
	prov, err := h.store.GetModelProvider(cfgRow.ProviderID, userID)
	if err != nil || prov == nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": "模型所属供应商不存在"})
		return
	}
	apiKey, err := services.DecryptLLMKey(h.cfg.AppSecret, prov.ID, prov.APIKeyCipher)
	if err != nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "API Key 解密失败，请检查 APP_SECRET 配置或重新保存供应商"})
		return
	}
	result := services.ProbeModel(prov.Protocol, prov.BaseURL, apiKey, cfgRow.ModelID, 16, 30*time.Second)
	c.JSON(http.StatusOK, result)
}

// TestProviderInput 未保存配置的连通性测试（添加供应商面板里点"测试"用）。
type TestProviderInput struct {
	Protocol string `json:"protocol" binding:"required"`
	BaseURL  string `json:"base_url" binding:"required"`
	APIKey   string `json:"api_key"`
	ProviderID int64 `json:"provider_id"` // 已有供应商时可用其存储的 Key
	ModelID  string `json:"model_id" binding:"required"`
}

// TestProvider 对未保存的配置发探测请求；api_key 留空且 provider_id 提供时用已存 Key。
// @Summary 测试供应商连通
// @Tags 模型管理
// @Router /api/v1/models/test [post]
func (h *ModelHandler) TestProvider(c *gin.Context) {
	var body TestProviderInput
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "protocol、base_url、model_id 不能为空"})
		return
	}
	if !validateProtocol(body.Protocol) {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "protocol 仅支持 openai / anthropic / gemini"})
		return
	}
	apiKey := trimString(body.APIKey)
	if apiKey == "" && body.ProviderID != 0 {
		prov, err := h.store.GetModelProvider(body.ProviderID, CurrentUserID(c))
		if err != nil || prov == nil {
			c.JSON(http.StatusNotFound, gin.H{"detail": "供应商不存在"})
			return
		}
		key, err := services.DecryptLLMKey(h.cfg.AppSecret, prov.ID, prov.APIKeyCipher)
		if err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "API Key 解密失败"})
			return
		}
		apiKey = key
	}
	if apiKey == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "api_key 不能为空（或提供 provider_id 使用已保存的 Key）"})
		return
	}
	result := services.ProbeModel(body.Protocol, trimString(body.BaseURL), apiKey, trimString(body.ModelID), 16, 30*time.Second)
	c.JSON(http.StatusOK, result)
}
