package handlers

import (
	"net/http"

	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// ToolHandler 工具配置处理器。
type ToolHandler struct {
	store *store.Store
}

// NewToolHandler 创建工具处理器。
func NewToolHandler(st *store.Store) *ToolHandler {
	return &ToolHandler{store: st}
}

// GetConfig 查询工具与 MCP 配置
// @Summary 获取工具配置
// @Description 获取用户的工具和MCP配置信息
// @Tags 工具
// @Produce json
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "工具配置信息"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/tools [get]
func (h *ToolHandler) GetConfig(c *gin.Context) {
	out, err := services.GetToolConfig(h.store, c.Query("user_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// UpdateConfigRequest 更新工具配置请求
type UpdateConfigRequest struct {
	UserID  string                      `json:"user_id"`  // 用户ID
	Changes []services.ToolConfigChange `json:"changes"`  // 配置变更列表
}

// UpdateConfig 更新工具开关
// @Summary 更新工具配置
// @Description 更新用户的工具开关配置
// @Tags 工具
// @Accept json
// @Produce json
// @Param request body UpdateConfigRequest true "配置更新请求"
// @Success 200 {object} map[string]interface{} "更新后的配置"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/tools/config [patch]
func (h *ToolHandler) UpdateConfig(c *gin.Context) {
	var body UpdateConfigRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	out, err := services.UpdateToolConfig(h.store, body.UserID, body.Changes)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// ResetConfig 恢复默认工具配置
// @Summary 重置工具配置
// @Description 将用户的工具配置恢复为默认设置
// @Tags 工具
// @Produce json
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "重置后的配置"
// @Router /api/v1/tools/config [delete]
func (h *ToolHandler) ResetConfig(c *gin.Context) {
	out, err := services.ResetToolConfig(h.store, c.Query("user_id"))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}
