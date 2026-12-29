package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/gin-gonic/gin"
	"github.com/pgvector/pgvector-go"
	"gorm.io/datatypes"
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

	// 组装前端期望的增强字段：importance_score（旧数据默认 50）、source、decay_status
	items := make([]memoryItemResponse, 0, len(rows))
	for i := range rows {
		row := rows[i]
		if row.ImportanceScore <= 0 {
			row.ImportanceScore = 50
		}
		items = append(items, memoryItemResponse{
			UserMemory:  row,
			Source:      sourceFor(row.SourceKind),
			DecayStatus: decayStatusFor(row.Status),
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

// memoryItemResponse 记忆列表项：内嵌原始字段并附加前端展示字段。
type memoryItemResponse struct {
	models.UserMemory
	Source      string `json:"source"`       // user_asserted | auto_extracted
	DecayStatus string `json:"decay_status"` // active | decaying | expired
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

// ---------- 用户画像相关 API ----------

// GetProfile 获取用户画像。
// @Summary 获取用户画像
// @Tags 记忆
// @Router /api/v1/profile [get]
func (h *MemoryHandler) GetProfile(c *gin.Context) {
	userID := CurrentUserID(c)

	row, err := h.store.GetUserProfile(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 无画像记录时返回空画像
	if row == nil {
		c.JSON(http.StatusOK, gin.H{
			"user_id":     userID,
			"role":        "",
			"skills":      []string{},
			"preferences": []string{},
			"background":  "",
		})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"user_id":     row.UserID,
		"role":        row.Role,
		"skills":      decodeStringList(row.Skills),
		"preferences": decodeStringList(row.Preferences),
		"background":  row.Background,
		"updated_at":  row.UpdatedAt,
	})
}

// UpdateProfile 更新用户画像（按 user_id 幂等保存）。
// @Summary 更新用户画像
// @Tags 记忆
// @Router /api/v1/profile [put]
func (h *MemoryHandler) UpdateProfile(c *gin.Context) {
	userID := CurrentUserID(c)

	var body struct {
		Role        string   `json:"role"`
		Skills      []string `json:"skills"`
		Preferences []string `json:"preferences"`
		Background  string   `json:"background"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的请求数据"})
		return
	}

	skillsJSON, _ := json.Marshal(body.Skills)
	prefJSON, _ := json.Marshal(body.Preferences)

	profile := &models.UserProfile{
		UserID:      userID,
		Role:        body.Role,
		Skills:      datatypes.JSON(skillsJSON),
		Preferences: datatypes.JSON(prefJSON),
		Background:  body.Background,
	}
	if err := h.store.UpsertUserProfile(profile); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	row, err := h.store.GetUserProfile(userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"user_id":     userID,
		"role":        row.Role,
		"skills":      decodeStringList(row.Skills),
		"preferences": decodeStringList(row.Preferences),
		"background":  row.Background,
		"updated_at":  row.UpdatedAt,
	})
}

// ---------- 记忆统计 API ----------

// GetStats 获取记忆统计数据。
// @Summary 获取记忆统计
// @Tags 记忆
// @Router /api/v1/memories/stats [get]
func (h *MemoryHandler) GetStats(c *gin.Context) {
	userID := CurrentUserID(c)

	// 本周起始：本周一 00:00（本地时区）
	now := time.Now()
	weekday := int(now.Weekday())
	if weekday == 0 {
		weekday = 7
	}
	weekStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location()).
		AddDate(0, 0, -(weekday - 1))

	stats, err := h.store.GetMemoryStats(userID, weekStart)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}

// ---------- 响应字段增强 ----------

// decayStatusFor 根据记忆状态推导衰减状态：失效记忆标记为已过期。
func decayStatusFor(status string) string {
	switch status {
	case "retracted", "superseded":
		return "expired"
	case "tentative":
		return "decaying"
	default:
		return "active"
	}
}

// sourceFor 将后端 source_kind 映射为前端来源：assistant_derived → auto_extracted。
func sourceFor(sourceKind string) string {
	if sourceKind == "assistant_derived" {
		return "auto_extracted"
	}
	return sourceKind
}

// decodeStringList 解析 JSON 字符串数组；空值或解析失败返回空数组。
func decodeStringList(raw []byte) []string {
	var list []string
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &list); err != nil {
			return []string{}
		}
	}
	if list == nil {
		list = []string{}
	}
	return list
}
