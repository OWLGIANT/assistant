package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerLLMKeyRoutes 注册 BYOK 模型端点管理路由。
func registerLLMKeyRoutes(authed *gin.RouterGroup, h *handlers.LLMKeyHandler) {
	authed.GET("/llm-keys", h.List)
	authed.POST("/llm-keys", h.Create)
	authed.DELETE("/llm-keys/:id", h.Delete)
}
