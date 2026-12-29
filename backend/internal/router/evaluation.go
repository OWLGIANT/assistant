package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerEvaluationRoutes 注册测评相关路由。
func registerEvaluationRoutes(authed *gin.RouterGroup, h *handlers.EvaluationHandler) {
	eval := authed.Group("/evaluation")
	{
		// Datasets
		eval.POST("/datasets", h.UploadDataset)
		eval.GET("/datasets", h.ListDatasets)
		eval.DELETE("/datasets/:id", h.DeleteDataset)
		eval.GET("/datasets/:id/download", h.DownloadDataset)

		// Runs
		eval.POST("/runs", h.CreateRun)
		eval.GET("/runs", h.ListRuns)
		eval.GET("/runs/:id", h.GetRun)
		eval.POST("/runs/:id/cancel", h.CancelRun)
		eval.DELETE("/runs/:id", h.DeleteRun)
	}
}
