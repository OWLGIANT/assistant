package handlers

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/gin-gonic/gin"
	"github.com/pgvector/pgvector-go"
)

// memoryTypes 允许的记忆类型。
var memoryTypes = map[string]bool{"fact": true, "preference": true, "rule": true, "project": true}

// MemoryHandler 长期记忆管理处理器。
type MemoryHandler struct {
	store     *store.Store
	embClient *llm.EmbeddingClient
}

// NewMemoryHandler 创建长期记忆管理处理器。
func NewMemoryHandler(st *store.Store, cfg *config.Settings) *MemoryHandler {
	return &MemoryHandler{store: st, embClient: llm.NewEmbeddingClient(cfg)}
}

// List 分页列出当前用户的记忆。
// @Summary 记忆列表
// @Tags 记忆
// @Param offset query int false "偏移（默认 0）"
// @Param limit query int false "条数（默认 20，上限 100）"
// @Param sort query string false "排序字段：created_at|updated_at|content|memory_type"
// @Param order query string false "asc|desc"
// @Param status query string false "状态过滤（默认 active+tentative）"
// @Router /api/v1/memories [get]
func (h *MemoryHandler) List(c *gin.Context) {
	userID := CurrentUserID(c)
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}

	status := c.Query("status")
	rows, total, err := h.store.ListUserMemoriesPage(userID, offset, limit, c.Query("sort"), c.Query("order"), status)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": total})
}

// Create 新增一条用户记忆（来源标记 user_asserted）。
// @Summary 新增记忆
// @Tags 记忆
// @Router /api/v1/memories [post]
func (h *MemoryHandler) Create(c *gin.Context) {
	var body struct {
		Content    string `json:"content" binding:"required"`
		MemoryType string `json:"memory_type"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "content 不能为空"})
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "content 不能为空"})
		return
	}
	memoryType := body.MemoryType
	if !memoryTypes[memoryType] {
		memoryType = "fact"
	}

	var embedding *pgvector.Vector
	if h.embClient.IsConfigured() {
		vec, err := h.embClient.Embed(c.Request.Context(), content)
		if err == nil {
			v := pgvector.NewVector(vec)
			embedding = &v
		}
		// 向量化失败不阻断新增：记忆正文仍可用，仅影响召回。
	}

	row, err := h.store.AddUserMemory(CurrentUserID(c), content, memoryType, "user_asserted", "", nil, embedding)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, row)
}

// Update 编辑记忆正文或类型；正文变化时重新向量化。
// @Summary 编辑记忆
// @Tags 记忆
// @Router /api/v1/memories/{id} [patch]
func (h *MemoryHandler) Update(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的记忆 ID"})
		return
	}
	var body struct {
		Content    string `json:"content" binding:"required"`
		MemoryType string `json:"memory_type"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "content 不能为空"})
		return
	}
	content := strings.TrimSpace(body.Content)
	if content == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "content 不能为空"})
		return
	}
	memoryType := body.MemoryType
	if !memoryTypes[memoryType] {
		memoryType = "fact"
	}

	var embedding *pgvector.Vector
	if h.embClient.IsConfigured() {
		vec, embedErr := h.embClient.Embed(c.Request.Context(), content)
		if embedErr == nil {
			v := pgvector.NewVector(vec)
			embedding = &v
		}
	}

	userID := CurrentUserID(c)
	ok, err := h.store.UpdateUserMemory(id, userID, content, memoryType, embedding, nil, nil)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "记忆不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Delete 软删除（标记 retracted）。
// @Summary 删除记忆
// @Tags 记忆
// @Router /api/v1/memories/{id} [delete]
func (h *MemoryHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的记忆 ID"})
		return
	}
	ok, err := h.store.ForgetUserMemory(id, CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if !ok {
		c.JSON(http.StatusNotFound, gin.H{"detail": "记忆不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}
