package handlers

import (
	"net/http"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/internal/version"
	"github.com/gin-gonic/gin"
)

// HealthHandler 健康检查处理器。
type HealthHandler struct {
	store *store.Store
	cfg   *config.Settings
}

// NewHealthHandler 创建健康检查处理器。
func NewHealthHandler(st *store.Store, cfg *config.Settings) *HealthHandler {
	return &HealthHandler{store: st, cfg: cfg}
}

// Health 健康检查接口（对齐 Python：status + environment）
// @Summary 健康检查
// @Description 检查服务健康状态和运行环境
// @Tags 系统
// @Produce json
// @Success 200 {object} map[string]string "status: 状态, environment: 环境"
// @Router /health [get]
func (h *HealthHandler) Health(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"status":      "ok",
		"environment": h.cfg.AppEnv,
	})
}

// Ping ping 接口
// @Summary Ping测试
// @Description 测试服务是否响应
// @Tags 系统
// @Produce json
// @Success 200 {object} map[string]string "message: pong"
// @Router /api/v1/ping [get]
func (h *HealthHandler) Ping(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"message": "pong"})
}

// Version 返回后端版本与 git 信息，供前端左上角展示
// @Summary 获取版本信息
// @Description 获取后端服务的版本号和Git提交信息
// @Tags 系统
// @Produce json
// @Success 200 {object} version.Info
// @Router /api/v1/version [get]
func (h *HealthHandler) Version(c *gin.Context) {
	info := version.Get()
	c.JSON(http.StatusOK, info)
}

// Root 根路由
// @Summary 根路径信息
// @Description 返回服务基本信息和文档链接
// @Tags 系统
// @Produce json
// @Success 200 {object} map[string]string "name: 服务名称, version: 版本号, docs: 文档路径"
// @Router / [get]
func (h *HealthHandler) Root(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"name":    h.cfg.AppName,
		"version": version.Get().Version,
		"docs":    "/docs",
	})
}
