package handlers

import (
	"encoding/json"
	"io"
	"net/http"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/services/question"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// ChatHandler 聊天处理器。
type ChatHandler struct {
	svc *services.ChatService
}

// NewChatHandler 创建聊天处理器。
func NewChatHandler(st *store.Store, cfg *config.Settings) *ChatHandler {
	svc, err := services.NewChatService(st, cfg)
	if err != nil {
		return &ChatHandler{svc: nil}
	}
	return &ChatHandler{svc: svc}
}

// ChatRunRequest 聊天请求（对齐 Python ChatRunRequest）
type ChatRunRequest struct {
	Message          string  `json:"message"`            // 用户消息内容
	SessionID        string  `json:"session_id"`         // 会话ID（可选，新会话留空）
	UserID           string  `json:"user_id"`            // 用户ID
	AgentID          string  `json:"agent_id"`           // Agent ID（默认：llm）
	KnowledgeBaseIDs []int64 `json:"knowledge_base_ids"` // 知识库ID列表
	Stream           bool    `json:"stream"`             // 是否流式输出
}

// Run 新对话（SSE 流式或非流式）
// @Summary 运行聊天对话
// @Description 发送消息并获取AI回复，支持SSE流式输出和普通响应两种模式
// @Tags 聊天
// @Accept json
// @Produce json
// @Produce text/event-stream
// @Param request body ChatRunRequest true "聊天请求"
// @Success 200 {object} map[string]interface{} "run_id: 运行ID, session_id: 会话ID, content: 回复内容, status: 状态, citations: 引用列表"
// @Failure 422 {object} map[string]string "参数错误"
// @Failure 503 {object} map[string]string "LLM未配置"
// @Router /api/v1/chat/run [post]
func (h *ChatHandler) Run(c *gin.Context) {
	if h.svc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "LLM 未配置"})
		return
	}
	var req ChatRunRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	if req.Message == "" {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "message 不能为空"})
		return
	}
	if req.AgentID == "" {
		req.AgentID = "llm"
	}

	// 流式：先校验会话归属，HTTP 错误在读取流之前返回。
	if req.Stream {
		ch, err := h.svc.StreamChat(c.Request.Context(), toServiceReq(req))
		if err != nil {
			c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
			return
		}
		c.Header("Content-Type", "text/event-stream")
		c.Header("Cache-Control", "no-cache")
		c.Header("X-Accel-Buffering", "no")
		c.Status(http.StatusOK)
		for event := range ch {
			_, _ = c.Writer.WriteString(event.Marshal())
			c.Writer.Flush()
		}
		return
	}

	out, err := h.svc.ChatOnce(c.Request.Context(), toServiceReq(req))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// AnswerRequest 答题请求（对齐 QuestionAnswer）
type AnswerRequest struct {
	SelectedValues []string `json:"selected_values"` // 选中的选项值列表
	CustomText     string   `json:"custom_text"`     // 自定义文本输入
	Skipped        bool     `json:"skipped"`         // 是否跳过该问题
}

// AnswerQuestion 回答 Agent 的结构化问题并续跑（SSE）
// @Summary 回答问题并继续对话
// @Description 回答Agent提出的结构化问题，并以SSE流式方式继续对话
// @Tags 聊天
// @Accept json
// @Produce text/event-stream
// @Param question_id path string true "问题ID"
// @Param request body AnswerRequest true "答题请求"
// @Success 200 {string} string "SSE事件流"
// @Failure 404 {object} map[string]string "问题不存在"
// @Failure 422 {object} map[string]string "参数错误"
// @Failure 503 {object} map[string]string "LLM未配置"
// @Router /api/v1/chat/questions/{question_id}/answer [post]
func (h *ChatHandler) AnswerQuestion(c *gin.Context) {
	if h.svc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "LLM 未配置"})
		return
	}
	questionID := c.Param("question_id")
	var req AnswerRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	answer := &question.QuestionAnswer{
		SelectedValues: req.SelectedValues,
		CustomText:     req.CustomText,
		Skipped:        req.Skipped,
	}
	rc, err := h.svc.PrepareAnswer(questionID, answer)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	ch, err := h.svc.ResumeAnswerStream(c.Request.Context(), rc)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	for event := range ch {
		_, _ = c.Writer.WriteString(event.Marshal())
		c.Writer.Flush()
	}
}

// ListSessions 查询用户会话
// @Summary 获取会话列表
// @Description 获取指定用户的所有聊天会话
// @Tags 聊天
// @Produce json
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "items: 会话列表"
// @Failure 500 {object} map[string]string "服务器错误"
// @Failure 503 {object} map[string]string "LLM未配置"
// @Router /api/v1/chat/sessions [get]
func (h *ChatHandler) ListSessions(c *gin.Context) {
	if h.svc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "LLM 未配置"})
		return
	}
	items, err := h.svc.ListSessions(c.Query("user_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// ListMessages 查询会话消息
// @Summary 获取会话消息列表
// @Description 获取指定会话的所有消息记录
// @Tags 聊天
// @Produce json
// @Param session_id path string true "会话ID"
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "session_id: 会话ID, items: 消息列表"
// @Failure 404 {object} map[string]string "会话不存在"
// @Failure 503 {object} map[string]string "LLM未配置"
// @Router /api/v1/chat/sessions/{session_id}/messages [get]
func (h *ChatHandler) ListMessages(c *gin.Context) {
	if h.svc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "LLM 未配置"})
		return
	}
	items, err := h.svc.ListMessages(c.Param("session_id"), c.Query("user_id"))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"session_id": c.Param("session_id"), "items": items})
}

// DeleteSessionsRequest 批量删除会话请求
type DeleteSessionsRequest struct {
	SessionIDs []string `json:"session_ids" binding:"required"` // 会话ID列表
	UserID     string   `json:"user_id"`                        // 用户ID
}

// DeleteSession 删除单个会话
// @Summary 删除单个会话
// @Description 删除指定会话及其所有消息，需校验用户归属
// @Tags 聊天
// @Produce json
// @Param session_id path string true "会话ID"
// @Param user_id query string true "用户ID"
// @Success 200 {object} map[string]bool "success: true"
// @Failure 404 {object} map[string]string "会话不存在"
// @Failure 503 {object} map[string]string "LLM未配置"
// @Router /api/v1/chat/sessions/{session_id} [delete]
func (h *ChatHandler) DeleteSession(c *gin.Context) {
	if h.svc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "LLM 未配置"})
		return
	}
	sessionID := c.Param("session_id")
	userID := c.Query("user_id")

	if userID == "" {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}

	success, err := h.svc.DeleteSession(sessionID, userID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if !success {
		c.JSON(http.StatusNotFound, gin.H{"detail": "会话不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true})
}

// DeleteSessionsBatch 批量删除会话
// @Summary 批量删除会话
// @Description 批量删除会话及其消息，只删除属于该用户的会话
// @Tags 聊天
// @Accept json
// @Produce json
// @Param request body DeleteSessionsRequest true "批量删除请求"
// @Success 200 {object} map[string]int64 "deleted_count: 实际删除数量"
// @Failure 400 {object} map[string]string "参数错误"
// @Failure 503 {object} map[string]string "LLM未配置"
// @Router /api/v1/chat/sessions/delete [post]
func (h *ChatHandler) DeleteSessionsBatch(c *gin.Context) {
	if h.svc == nil {
		c.JSON(http.StatusServiceUnavailable, gin.H{"detail": "LLM 未配置"})
		return
	}
	var req DeleteSessionsRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})
		return
	}

	deletedCount, err := h.svc.DeleteSessionsBatch(req.SessionIDs, req.UserID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"deleted_count": deletedCount})
}

func toServiceReq(req ChatRunRequest) services.ChatRequest {
	return services.ChatRequest{
		Message: req.Message, SessionID: req.SessionID, UserID: req.UserID,
		AgentID: req.AgentID, KnowledgeBaseIDs: req.KnowledgeBaseIDs, Stream: req.Stream,
	}
}

var _ = io.EOF
var _ = json.Marshal
