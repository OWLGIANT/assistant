package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerHealthRoutes 注册根路由健康检查（对齐 Python，不带 API 前缀）。
func registerHealthRoutes(router *gin.Engine, h *handlers.HealthHandler) {
	router.GET("/", h.Root)
	router.GET("/health", h.Health)
	router.GET("/api/status", h.Health)
	router.HEAD("/api/status", h.Health)
}

// registerHealthV1Routes 注册 v1 健康检查路由。
func registerHealthV1Routes(v1 *gin.RouterGroup, h *handlers.HealthHandler) {
	v1.GET("/ping", h.Ping)
	v1.GET("/version", h.Version)
}
