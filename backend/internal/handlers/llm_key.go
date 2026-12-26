package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// LLMKeyHandler 用户自带模型端点（BYOK）处理器。
// 明文 API Key 只在创建请求出现一次，落库前加密，响应只回传末四位。
type LLMKeyHandler struct {
	store *store.Store
	cfg   *config.Settings
}

// NewLLMKeyHandler 创建 BYOK 处理器。
func NewLLMKeyHandler(st *store.Store, cfg *config.Settings) *LLMKeyHandler {
	return &LLMKeyHandler{store: st, cfg: cfg}
}

// List 列出当前用户的模型端点配置。
// @Summary 模型端点列表
// @Tags 模型
// @Router /api/v1/llm-keys [get]
func (h *LLMKeyHandler) List(c *gin.Context) {
	rows, err := h.store.ListUserLLMKeys(CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "secret_configured": h.cfg.AppSecret != ""})
}

// Create 新增端点配置。
// @Summary 新增模型端点
// @Tags 模型
// @Router /api/v1/llm-keys [post]
func (h *LLMKeyHandler) Create(c *gin.Context) {
	var body struct {
		Name    string `json:"name" binding:"required"`
		BaseURL string `json:"base_url" binding:"required"`
		APIKey  string `json:"api_key" binding:"required"`
		Model   string `json:"model" binding:"required"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "name、base_url、api_key、model 均不能为空"})
		return
	}
	baseURL := strings.TrimSpace(body.BaseURL)
	if !strings.HasPrefix(baseURL, "https://") && !strings.HasPrefix(baseURL, "http://") {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "base_url 必须以 http(s):// 开头"})
		return
	}
	apiKey := strings.TrimSpace(body.APIKey)
	if apiKey == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "api_key 不能为空"})
		return
	}
	if h.cfg.AppSecret == "" {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "服务端未配置 APP_SECRET，无法加密保存 API Key"})
		return
	}

	row := &models.UserLLMKey{
		UserID:  CurrentUserID(c),
		Name:    strings.TrimSpace(body.Name),
		BaseURL: baseURL,
		Model:   strings.TrimSpace(body.Model),
	}
	created, err := h.store.CreateUserLLMKey(row)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	// 密钥派生需要记录 ID，因此先落库再加密补写。
	cipherText, err := services.EncryptLLMKey(h.cfg.AppSecret, created.ID, apiKey)
	if err != nil {
		_, _ = h.store.DeleteUserLLMKey(created.ID, created.UserID)
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if err := h.store.SetUserLLMKeyCipher(created.ID, created.UserID, cipherText, services.LLMKeyLast4(apiKey)); err != nil {
		_, _ = h.store.DeleteUserLLMKey(created.ID, created.UserID)
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	created.APIKeyCipher = ""
	created.KeyLast4 = services.LLMKeyLast4(apiKey)
	c.JSON(http.StatusOK, created)
}

// Delete 删除端点配置。
// @Summary 删除模型端点
// @Tags 模型
// @Router /api/v1/llm-keys/{id} [delete]
func (h *LLMKeyHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的 ID"})
		return
	}
	ok, err := h.store.DeleteUserLLMKey(id, CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "配置不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
