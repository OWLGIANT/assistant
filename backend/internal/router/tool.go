package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerToolRoutes 注册工具配置相关路由。
func registerToolRoutes(v1 *gin.RouterGroup, h *handlers.ToolHandler) {
	v1.GET("/tools", h.GetConfig)
	v1.PATCH("/tools/config", h.UpdateConfig)
	v1.DELETE("/tools/config", h.ResetConfig)
}
