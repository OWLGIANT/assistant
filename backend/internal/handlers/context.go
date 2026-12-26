package handlers

import (
	"github.com/OWLGIANT/assistant/internal/middleware"
	"github.com/gin-gonic/gin"
)

// CurrentUserID 返回当前登录用户的 ID。
// 只能在挂载了 middleware.RequireAuth 的路由中使用，身份唯一来源是登录令牌。
func CurrentUserID(c *gin.Context) string {
	return c.GetString(middleware.CtxUserID)
}

// CurrentTokenHash 返回当前请求所用登录令牌的哈希，用于登出时注销会话。
func CurrentTokenHash(c *gin.Context) string {
	return c.GetString(middleware.CtxTokenHash)
}
