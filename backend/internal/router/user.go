package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerUserRoutes 注册无需登录即可访问的用户路由：配置、发码、注册、登录。
func registerUserRoutes(v1 *gin.RouterGroup, h *handlers.UserHandler) {
	v1.GET("/user/config", h.UserConfig)
	v1.POST("/user/email/code", h.SendEmailCode)
	v1.POST("/user/register", h.Register)
	v1.POST("/user/login", h.Login)
}

// registerAccountRoutes 注册当前登录用户自己的账号路由。
// 入参必须是挂载了 middleware.RequireAuth 的路由组。
func registerAccountRoutes(authed *gin.RouterGroup, h *handlers.UserHandler) {
	authed.GET("/user/me", h.GetMe)
	authed.PATCH("/user/me", h.UpdateMe)
	authed.DELETE("/user/me", h.DeleteMe)
	authed.POST("/user/logout", h.Logout)
	authed.GET("/user/notifications", h.Notifications)
	authed.GET("/user/notifications/unread", h.UnreadNotifications)
	authed.POST("/user/notifications/read", h.ReadNotifications)
}
