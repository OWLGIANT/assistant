package middleware

import (
	"fmt"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

// RequestIDMiddleware 为每个请求生成唯一的 Request ID
func RequestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		// 尝试从请求头获取 Request ID，如果没有则生成新的
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = uuid.New().String()
		}

		// 设置到响应头和上下文
		c.Writer.Header().Set("X-Request-ID", requestID)
		c.Set("request_id", requestID)

		// 记录请求开始时间
		startTime := time.Now()

		// 处理请求
		c.Next()

		// 计算请求耗时
		duration := time.Since(startTime)

		// 记录访问日志
		logAccess(c, requestID, duration)
	}
}

func logAccess(c *gin.Context, requestID string, duration time.Duration) {
	// 简单的访问日志，可以根据需要扩展
	statusCode := c.Writer.Status()
	method := c.Request.Method
	path := c.Request.URL.Path
	clientIP := c.ClientIP()

	// 使用 gin 的日志格式
	if statusCode >= 500 {
		gin.DefaultErrorWriter.Write([]byte(formatLog("ERROR", requestID, method, path, statusCode, duration, clientIP)))
	} else if statusCode >= 400 {
		gin.DefaultErrorWriter.Write([]byte(formatLog("WARN", requestID, method, path, statusCode, duration, clientIP)))
	} else {
		gin.DefaultWriter.Write([]byte(formatLog("INFO", requestID, method, path, statusCode, duration, clientIP)))
	}
}

func formatLog(level, requestID, method, path string, status int, duration time.Duration, ip string) string {
	return fmt.Sprintf("[%s] request_id=%s method=%s path=%s status=%d duration=%s ip=%s\n",
		level, requestID, method, path, status, duration.String(), ip)
}
