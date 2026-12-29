package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerExecutionRoutes 注册执行记录路由
func registerExecutionRoutes(authed *gin.RouterGroup, h *handlers.ExecutionHandler) {
	executions := authed.Group("/executions")
	{
		executions.GET("", h.ListExecutions)              // 列表查询
		executions.GET("/stats", h.GetStats)              // 统计汇总
		executions.GET("/daily", h.GetDailyStats)         // 按天统计
		executions.GET("/types", h.GetExecutionTypes)     // 执行类型列表
		executions.GET("/:execution_id", h.GetExecution)  // 详情查询
	}
}
