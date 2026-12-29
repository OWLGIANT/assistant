package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// RegisterTaskRoutes 注册任务相关路由
func RegisterTaskRoutes(r *gin.RouterGroup, taskHandler *handlers.TaskHandler) {
	tasks := r.Group("/tasks")
	{
		// 注意：/tasks/templates 在 router.go 中注册为公开路由（原 /tasks/types），
		// 此处不再重复注册

		// 任务统计
		tasks.GET("/stats", taskHandler.GetTaskStats)

		// 大模型生成任务
		tasks.POST("/generate", taskHandler.GenerateTask)

		// 任务 CRUD（POST 直接提交代码创建，跳过生成）
		tasks.POST("", taskHandler.CreateTask)
		tasks.GET("", taskHandler.ListTasks)
		tasks.GET("/:id", taskHandler.GetTask)
		tasks.DELETE("/:id", taskHandler.DeleteTask)

		// 草稿确认与代码修改
		tasks.POST("/:id/confirm", taskHandler.ConfirmTask)
		tasks.POST("/:id/preflight", taskHandler.PreflightTask)
		tasks.PUT("/:id/code", taskHandler.UpdateTaskCode)

		// 任务操作
		tasks.POST("/:id/cancel", taskHandler.CancelTask)
		tasks.POST("/:id/retry", taskHandler.RetryTask)
		tasks.POST("/:id/fix", taskHandler.FixTask)
		tasks.POST("/:id/enable", taskHandler.EnableTask)
		tasks.POST("/:id/disable", taskHandler.DisableTask)
	}
}
