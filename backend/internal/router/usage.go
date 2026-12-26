package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerUsageRoutes 注册用量统计路由。
func registerUsageRoutes(authed *gin.RouterGroup, h *handlers.UsageHandler) {
	authed.GET("/usage/summary", h.GetSummary)
	authed.GET("/usage/records", h.GetRecords)
}
