package handlers

import (
	"encoding/json"
	"net/http"

	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// TraceHandler 链路追踪处理器。
type TraceHandler struct {
	store *store.Store
}

// NewTraceHandler 创建链路追踪处理器。
func NewTraceHandler(st *store.Store) *TraceHandler {
	return &TraceHandler{store: st}
}

// ListTraces 列出运行轨迹
// @Summary 获取轨迹列表
// @Description 获取用户的运行轨迹列表，支持按会话ID筛选
// @Tags 轨迹
// @Produce json
// @Param session_id query string false "会话ID"
// @Success 200 {object} map[string]interface{} "items: 轨迹列表, total: 总数"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/traces [get]
func (h *TraceHandler) ListTraces(c *gin.Context) {
	userID := CurrentUserID(c)
	var sessionID *string
	if v := c.Query("session_id"); v != "" {
		sessionID = &v
	}
	rows, err := h.store.ListAgentTraces(userID, sessionID, 50)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	items := make([]gin.H, 0, len(rows))
	for _, r := range rows {
		items = append(items, gin.H{
			"run_id":      r.RunID,
			"session_id":  r.SessionID,
			"question":    r.Question,
			"status":      r.Status,
			"steps_count": r.StepsCount,
			"tokens_in":   r.TokensIn,
			"tokens_out":  r.TokensOut,
			"duration_ms": r.DurationMs,
			"created_at":  r.CreatedAt,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

// GetTrace 查询单次运行轨迹
// @Summary 获取轨迹详情
// @Description 根据运行ID获取单次运行的详细轨迹信息
// @Tags 轨迹
// @Produce json
// @Param run_id path string true "运行ID"
// @Success 200 {object} map[string]interface{} "run_id: 运行ID, session_id: 会话ID, question: 问题, answer: 回答, status: 状态, steps: 步骤列表, tools: 工具列表, knowledge_citations: 知识库引用"
// @Failure 404 {object} map[string]string "轨迹不存在"
// @Router /api/v1/traces/{run_id} [get]
func (h *TraceHandler) GetTrace(c *gin.Context) {
	row, err := h.store.GetAgentTrace(c.Param("run_id"))
	if err != nil || row.UserID != CurrentUserID(c) {
		// 不是本人创建的轨迹一律按「不存在」处理，不泄露其是否存在。
		c.JSON(http.StatusNotFound, gin.H{"detail": "轨迹不存在"})
		return
	}
	var steps, tools, citations []interface{}
	_ = json.Unmarshal(row.Steps, &steps)
	_ = json.Unmarshal(row.Tools, &tools)
	_ = json.Unmarshal(row.KnowledgeCitations, &citations)
	if steps == nil {
		steps = []interface{}{}
	}
	if tools == nil {
		tools = []interface{}{}
	}
	if citations == nil {
		citations = []interface{}{}
	}
	c.JSON(http.StatusOK, gin.H{
		"run_id": row.RunID, "session_id": row.SessionID,
		"question": row.Question, "answer": row.Answer, "status": row.Status,
		"steps": steps, "tools": tools,
		"steps_count": row.StepsCount,
		"tokens_in":   row.TokensIn, "tokens_out": row.TokensOut,
		"duration_ms": row.DurationMs, "knowledge_citations": citations,
		"created_at": row.CreatedAt,
	})
}
