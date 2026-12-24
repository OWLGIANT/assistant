package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerTraceRoutes 注册轨迹查询相关路由。
func registerTraceRoutes(v1 *gin.RouterGroup, h *handlers.TraceHandler) {
	v1.GET("/traces", h.ListTraces)
	v1.GET("/traces/:run_id", h.GetTrace)
}
