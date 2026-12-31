package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerChatRoutes 注册聊天相关路由。
func registerChatRoutes(v1 *gin.RouterGroup, h *handlers.ChatHandler) {
	// 聊天运行
	v1.POST("/chat/run", h.Run)

	// 会话管理
	v1.GET("/chat/sessions/:session_id/state", h.State)
	v1.POST("/chat/sessions/:session_id/queue", h.Queue)
	v1.POST("/chat/sessions/:session_id/control", h.Control)
	v1.GET("/chat/sessions", h.ListSessions)
	v1.GET("/chat/sessions/:session_id/messages", h.ListMessages)
	v1.DELETE("/chat/sessions/:session_id", h.DeleteSession)
	v1.POST("/chat/sessions/delete", h.DeleteSessionsBatch)

	// 问答交互
	v1.POST("/chat/questions/:question_id/answer", h.AnswerQuestion)
}
