package middleware

import (
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/auth"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// 请求上下文中的键名，handlers 层通过 CurrentUserID 等函数读取。
const (
	CtxUserID    = "auth_user_id"
	CtxTokenHash = "auth_token_hash"
)

// RequireAuth 校验 Authorization: Bearer <token>，并把用户 ID 写入请求上下文。
//
// 请求里的 user_id 查询参数、表单字段一律不作为身份来源；未登录或登录过期统一返回 401。
func RequireAuth(st *store.Store) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw, ok := bearerToken(c.GetHeader("Authorization"))
		if !ok {
			abortUnauthorized(c)
			return
		}
		hash := auth.HashToken(raw)
		userID, ok := st.UserIDBySessionToken(hash, time.Now().UTC())
		if !ok {
			abortUnauthorized(c)
			return
		}
		c.Set(CtxUserID, userID)
		c.Set(CtxTokenHash, hash)
		c.Next()
	}
}

// bearerToken 从 Authorization 头中取出 Bearer 令牌。
func bearerToken(header string) (string, bool) {
	parts := strings.SplitN(header, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", false
	}
	token := strings.TrimSpace(parts[1])
	return token, token != ""
}

func abortUnauthorized(c *gin.Context) {
	c.AbortWithStatusJSON(401, gin.H{"code": "UNAUTHORIZED", "detail": "未登录或登录已过期，请重新登录"})
}
