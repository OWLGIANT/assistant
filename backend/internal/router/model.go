package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerModelRoutes 注册模型供应商 / 模型条目管理路由。
// 入参必须是挂载了 middleware.RequireAuth 的路由组。
func registerModelRoutes(authed *gin.RouterGroup, h *handlers.ModelHandler) {
	authed.GET("/models/providers", h.List)
	authed.POST("/models/providers", h.CreateProvider)
	authed.PUT("/models/providers/:id", h.UpdateProvider)
	authed.DELETE("/models/providers/:id", h.DeleteProvider)
	authed.POST("/models/providers/:id/models", h.CreateModel)
	authed.PUT("/models/configs/:id", h.UpdateModel)
	authed.DELETE("/models/configs/:id", h.DeleteModel)
	authed.GET("/models/enabled", h.ListEnabled)
	authed.POST("/models/configs/:id/test", h.TestModelConfig)
	authed.POST("/models/test", h.TestProvider)
}
