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

// ExecutionHandler 执行记录处理器
type ExecutionHandler struct {
	store *store.Store
	cfg   *config.Settings
}

// NewExecutionHandler 创建执行记录处理器
func NewExecutionHandler(st *store.Store, cfg *config.Settings) *ExecutionHandler {
	return &ExecutionHandler{
		store: st,
		cfg:   cfg,
	}
}

// ListExecutions 查询执行记录列表
// @Summary 执行记录列表
// @Description 查询执行记录列表，支持筛选、分页、搜索
// @Tags 执行记录
// @Produce json
// @Param type query string false "执行类型：llm_call, background_task, workflow, tool_call"
// @Param status query string false "执行状态：pending, claimed, running, completed, failed, timeout, cancelled"
// @Param session_id query string false "会话 ID"
// @Param from query string false "开始时间（ISO 8601）"
// @Param to query string false "结束时间（ISO 8601）"
// @Param search query string false "搜索关键词（模型、agent）"
// @Param page query int false "页码（从 1 开始，默认 1）"
// @Param limit query int false "每页数量（默认 20，最大 100）"
// @Success 200 {object} map[string]interface{} "items: 执行记录数组, total: 总数, page: 当前页, limit: 每页数量"
// @Failure 400 {object} map[string]string "参数错误"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/executions [get]
func (h *ExecutionHandler) ListExecutions(c *gin.Context) {
	userID := CurrentUserID(c)

	// 解析查询参数
	params := store.ExecutionListParams{
		UserID: userID,
	}

	// 类型筛选
	if execType := c.Query("type"); execType != "" {
		params.Type = models.ExecutionType(execType)
	}

	// 状态筛选
	if status := c.Query("status"); status != "" {
		params.Status = models.ExecutionStatus(status)
	}

	// 会话筛选
	if sessionID := c.Query("session_id"); sessionID != "" {
		params.SessionID = sessionID
	}

	// 时间范围
	if fromStr := c.Query("from"); fromStr != "" {
		if fromTime, err := time.Parse(time.RFC3339, fromStr); err == nil {
			params.FromTime = &fromTime
		}
	}
	if toStr := c.Query("to"); toStr != "" {
		if toTime, err := time.Parse(time.RFC3339, toStr); err == nil {
			params.ToTime = &toTime
		}
	}

	// 搜索
	params.Search = c.Query("search")

	// 分页
	if page, err := strconv.Atoi(c.Query("page")); err == nil && page > 0 {
		params.Page = page
	} else {
		params.Page = 1
	}

	if limit, err := strconv.Atoi(c.Query("limit")); err == nil && limit > 0 {
		params.Limit = limit
		if params.Limit > 100 {
			params.Limit = 100
		}
	} else {
		params.Limit = 20
	}

	// 查询
	executions, total, err := h.store.ListExecutions(c.Request.Context(), params)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"items": executions,
		"total": total,
		"page":  params.Page,
		"limit": params.Limit,
	})
}

// GetExecution 查询执行记录详情
// @Summary 执行记录详情
// @Description 根据 execution_id 查询执行记录详情
// @Tags 执行记录
// @Produce json
// @Param execution_id path string true "执行 ID"
// @Success 200 {object} models.ExecutionRecord
// @Failure 404 {object} map[string]string "记录不存在"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/executions/{execution_id} [get]
func (h *ExecutionHandler) GetExecution(c *gin.Context) {
	executionID := c.Param("execution_id")
	if executionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "execution_id 不能为空"})
		return
	}

	execution, err := h.store.GetExecutionByID(c.Request.Context(), executionID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"detail": "执行记录不存在"})
		return
	}

	// 权限检查：只能查询自己的记录
	userID := CurrentUserID(c)
	if execution.UserID != userID {
		c.JSON(http.StatusForbidden, gin.H{"detail": "无权访问此记录"})
		return
	}

	c.JSON(http.StatusOK, execution)
}

// GetStats 获取执行统计数据
// @Summary 执行统计
// @Description 获取执行记录的统计数据（总数、token、成本等）
// @Tags 执行记录
// @Produce json
// @Param from query string false "开始时间（ISO 8601）"
// @Param to query string false "结束时间（ISO 8601）"
// @Success 200 {object} store.ExecutionStats
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/executions/stats [get]
func (h *ExecutionHandler) GetStats(c *gin.Context) {
	userID := CurrentUserID(c)

	var fromTime, toTime *time.Time

	// 解析时间范围
	if fromStr := c.Query("from"); fromStr != "" {
		if t, err := time.Parse(time.RFC3339, fromStr); err == nil {
			fromTime = &t
		}
	}
	if toStr := c.Query("to"); toStr != "" {
		if t, err := time.Parse(time.RFC3339, toStr); err == nil {
			toTime = &t
		}
	}

	// 如果没有指定时间范围，默认查询最近 30 天
	if fromTime == nil && toTime == nil {
		now := time.Now().UTC()
		from := now.AddDate(0, 0, -30)
		fromTime = &from
		toTime = &now
	}

	stats, err := h.store.GetExecutionStats(c.Request.Context(), userID, fromTime, toTime)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	c.JSON(http.StatusOK, stats)
}

// GetDailyStats 获取按天统计数据
// @Summary 按天统计
// @Description 获取最近 N 天的执行记录统计数据
// @Tags 执行记录
// @Produce json
// @Param days query int false "统计天数（默认 7，最大 90）"
// @Success 200 {object} map[string]interface{} "items: 按天统计数组"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/executions/daily [get]
func (h *ExecutionHandler) GetDailyStats(c *gin.Context) {
	userID := CurrentUserID(c)

	days := 7
	if d, err := strconv.Atoi(c.Query("days")); err == nil && d > 0 {
		days = d
	}
	if days > 90 {
		days = 90
	}

	stats, err := h.store.GetDailyStats(c.Request.Context(), userID, days)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	if stats == nil {
		stats = []store.DailyStats{}
	}

	c.JSON(http.StatusOK, gin.H{
		"items": stats,
		"days":  days,
	})
}

// GetExecutionTypes 获取所有执行类型的元数据
// @Summary 执行类型列表
// @Description 获取所有支持的执行类型及其元数据
// @Tags 执行记录
// @Produce json
// @Success 200 {object} map[string]interface{} "items: 执行类型数组"
// @Router /api/v1/executions/types [get]
func (h *ExecutionHandler) GetExecutionTypes(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"items": models.AllExecutionTypes,
	})
}
