package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerMemoryRoutes 注册长期记忆管理路由。
func registerMemoryRoutes(authed *gin.RouterGroup, h *handlers.MemoryHandler) {
	authed.GET("/memories", h.List)
	authed.POST("/memories", h.Create)
	authed.PATCH("/memories/:id", h.Update)
	authed.DELETE("/memories/:id", h.Delete)
}
