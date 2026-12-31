// Package router 路由注册与中间件配置。
package router

import (
	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/OWLGIANT/assistant/internal/middleware"
	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-contrib/cors"
	"github.com/gin-gonic/gin"
)

// Setup 初始化路由并返回 Gin Engine。
func Setup(cfg *config.Settings, db *store.Store) *gin.Engine {
	router := gin.Default()

	// 全局中间件
	router.Use(middleware.RequestIDMiddleware())
	router.Use(cors.New(cors.Config{
		AllowOrigins:     cfg.CORSOrigins,
		AllowMethods:     []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowHeaders:     []string{"Origin", "Content-Type", "Accept", "Authorization", "X-Request-ID"},
		ExposeHeaders:    []string{"Content-Length", "X-Request-ID"},
		AllowCredentials: true,
	}))

	// 初始化各 Service
	knowledgeService := services.NewKnowledgeService(db, cfg)
	evaluationService := services.NewEvaluationService(db, cfg, knowledgeService)
	taskService := services.NewTaskService(db, cfg)

	// 初始化各 Handler
	healthHandler := handlers.NewHealthHandler(db, cfg)
	userHandler := handlers.NewUserHandler(db, cfg)
	chatHandler := handlers.NewChatHandler(db, cfg)
	knowledgeHandler := handlers.NewKnowledgeHandler(db, cfg)
	toolHandler := handlers.NewToolHandler(db)
	traceHandler := handlers.NewTraceHandler(db)
	usageHandler := handlers.NewUsageHandler(db, cfg)
	memoryHandler := handlers.NewMemoryHandler(db, cfg)
	llmKeyHandler := handlers.NewLLMKeyHandler(db, cfg)
	modelHandler := handlers.NewModelHandler(db, cfg)
	executionHandler := handlers.NewExecutionHandler(db, cfg)
	taskHandler := handlers.NewTaskHandler(taskService)
	evaluationHandler := handlers.NewEvaluationHandler(evaluationService)

	// 根路由与健康检查（不带前缀，对齐 Python）
	registerHealthRoutes(router, healthHandler)

	// API v1 路由组
	v1 := router.Group(cfg.APIV1Prefix)
	{
		registerHealthV1Routes(v1, healthHandler)
		registerUserRoutes(v1, userHandler)

		// 任务模板查询（公开，不需要认证）
		v1.GET("/tasks/templates", taskHandler.GetTemplates)

		// 以下接口必须携带登录令牌，用户身份只从令牌解析。
		authed := v1.Group("", middleware.RequireAuth(db))
		registerAccountRoutes(authed, userHandler)
		registerChatRoutes(authed, chatHandler)
		registerKnowledgeRoutes(authed, knowledgeHandler)
		registerToolRoutes(authed, toolHandler)
		registerTraceRoutes(authed, traceHandler)
		registerUsageRoutes(authed, usageHandler)
		registerMemoryRoutes(authed, memoryHandler)
		registerLLMKeyRoutes(authed, llmKeyHandler)
		registerModelRoutes(authed, modelHandler)
		registerExecutionRoutes(authed, executionHandler)
		RegisterTaskRoutes(authed, taskHandler)
		registerEvaluationRoutes(authed, evaluationHandler)
	}

	return router
}
