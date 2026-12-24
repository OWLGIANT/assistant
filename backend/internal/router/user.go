package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerUserRoutes 注册用户相关路由。
func registerUserRoutes(v1 *gin.RouterGroup, h *handlers.UserHandler) {
	v1.POST("/user/register", h.Register)
	v1.POST("/user/login", h.Login)
	v1.GET("/user/:user_id", h.GetUser)
	v1.PATCH("/user/:user_id", h.UpdateUser)
	v1.DELETE("/user/:user_id", h.DeleteUser)
}
