package handlers

import (
	"net/http"
	"strconv"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// UsageHandler 用量统计处理器。
type UsageHandler struct {
	store *store.Store
	cfg   *config.Settings
}

// NewUsageHandler 创建用量统计处理器。
func NewUsageHandler(st *store.Store, cfg *config.Settings) *UsageHandler {
	return &UsageHandler{store: st, cfg: cfg}
}

// GetSummary 返回当前用户的逐日用量与今日配额状态。
// @Summary 用量统计
// @Description 返回最近 N 天的逐日 token 用量、今日用量与每日限额
// @Tags 用量
// @Produce json
// @Param days query int false "统计天数（默认 7，上限 90）"
// @Success 200 {object} map[string]interface{}
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/usage/summary [get]
func (h *UsageHandler) GetSummary(c *gin.Context) {
	userID := CurrentUserID(c)

	days := 7
	if v, err := strconv.Atoi(c.Query("days")); err == nil && v > 0 {
		days = v
	}
	if days > 90 {
		days = 90
	}

	series, err := h.store.UsageDailySeries(userID, days)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if series == nil {
		series = []store.UsageDayRow{}
	}

	todayStart := time.Now().UTC().Truncate(24 * time.Hour)
	todayTokens, err := h.store.SumUsageTokensSince(userID, todayStart)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	limit := h.cfg.UsageDailyTokenLimit
	c.JSON(http.StatusOK, gin.H{
		"daily":         series,
		"today_tokens":  todayTokens,
		"daily_limit":   limit,
		"quota_enabled": limit > 0,
	})
}

// GetRecords 返回当前用户最近 N 次模型调用记录。
// @Summary 调用记录
// @Description 返回最近 N 次模型调用的明细（模型、token、步数、时间）
// @Tags 用量
// @Produce json
// @Param limit query int false "条数（默认 50，上限 200）"
// @Success 200 {object} map[string]interface{}
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/usage/records [get]
func (h *UsageHandler) GetRecords(c *gin.Context) {
	userID := CurrentUserID(c)

	limit := 50
	if v, err := strconv.Atoi(c.Query("limit")); err == nil && v > 0 {
		limit = v
	}
	if limit > 200 {
		limit = 200
	}

	rows, err := h.store.ListUsageRecords(userID, limit)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if rows == nil {
		rows = []models.UsageRow{}
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": len(rows)})
}
