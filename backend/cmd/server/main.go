package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/router"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/internal/version"
	"github.com/OWLGIANT/assistant/pkg/tool"
	"github.com/OWLGIANT/assistant/pkg/worker"
	"github.com/gin-gonic/gin"
)

// @title Assistant API
// @version 1.0
// @description AI 助手服务 API 文档
// @termsOfService http://swagger.io/terms/

// @contact.name API Support
// @contact.url https://github.com/OWLGIANT/assistant
// @contact.email support@example.com

// @license.name MIT
// @license.url https://opensource.org/licenses/MIT

// @host localhost:8080
// @BasePath /

// @schemes http https

// @securityDefinitions.apikey BearerAuth
// @in header
// @name Authorization
// @description Bearer token 认证，格式：Bearer {token}

func main() {
	cfg := config.LoadSettings()
	if len(os.Args) > 1 && os.Args[1] == "reindex-pending" {
		if err := reindexPending(cfg, os.Args[2:]); err != nil {
			log.Print(err)
			os.Exit(1)
		}
		return
	}
	log.Printf("Starting %s v%s in %s mode", cfg.AppName, version.Get().Version, cfg.AppEnv)

	if !cfg.Debug {
		gin.SetMode(gin.ReleaseMode)
	}

	// 注册内置工具（web_search/ask_user/sandbox_*）。
	tool.RegisterBuiltin(cfg)
	go tool.SyncCatalog(cfg)
	tool.SetProjectRoot(projectRoot())

	// 校验工具与服务展示元数据一致，防止幽灵工具流入管理台
	if err := tool.ValidateServiceMeta(); err != nil {
		log.Fatalf("工具注册表校验失败: %v", err)
	}

	db, err := store.NewStore(cfg)
	if err != nil {
		log.Fatalf("Failed to initialize database: %v", err)
	}
	defer db.Close()

	if err := db.InitDB(); err != nil {
		log.Fatalf("Failed to init database tables: %v", err)
	}
	if _, err := db.RecoverStaleKnowledgeDocuments(); err != nil {
		log.Printf("Warning: Failed to recover stale documents: %v", err)
	}
	if _, err := db.BackfillKnowledgeSearchTokens(); err != nil {
		log.Printf("Warning: Failed to backfill search tokens: %v", err)
	}

	r := router.Setup(cfg, db)

	// 启动 Worker Pool
	numWorkers := runtime.NumCPU()
	if numWorkers < 1 {
		numWorkers = 1
	}
	log.Printf("Starting %d workers...", numWorkers)

	workerPool := worker.NewWorkerPool(db, numWorkers)

	// 统一代码任务执行器：按任务 Runtime 路由到 Docker 沙箱或 K8s Job
	workerPool.SetDefaultExecutor(worker.NewCodeTaskExecutor(db))

	log.Println("Workers registered successfully")

	// 恢复上次进程退出时滞留在 running 状态的任务
	workerPool.RecoverStaleTasks()

	// 启动 Worker Pool（后台运行）
	workerCtx, workerCancel := context.WithCancel(context.Background())
	defer workerCancel()

	go func() {
		if err := workerPool.Start(workerCtx); err != nil && err != context.Canceled {
			log.Printf("Worker pool error: %v", err)
		}
	}()

	addr := ":" + cfg.Port
	log.Printf("Server listening on %s", addr)

	go func() {
		if err := r.Run(addr); err != nil {
			log.Fatalf("Failed to start server: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit
	log.Println("Shutting down server...")

	// 停止 Worker Pool
	log.Println("Stopping workers...")
	workerCancel()
	log.Println("Workers stopped")
}

func projectRoot() string {
	wd, err := os.Getwd()
	if err != nil {
		return "."
	}
	return wd
}
