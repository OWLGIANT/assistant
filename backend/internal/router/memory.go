package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerMemoryRoutes 注册长期记忆管理路由。
func registerMemoryRoutes(authed *gin.RouterGroup, h *handlers.MemoryHandler) {
	// 记忆列表和管理
	authed.GET("/memories", h.List)
	authed.POST("/memories", h.Create)
	authed.GET("/memories/stats", h.GetStats)       // 注意：必须在 :id 路由之前
	authed.PATCH("/memories/:id", h.Update)
	authed.DELETE("/memories/:id", h.Delete)

	// 用户画像管理
	authed.GET("/profile", h.GetProfile)
	authed.PUT("/profile", h.UpdateProfile)
}
