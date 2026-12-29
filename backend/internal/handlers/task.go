package handlers

import (
	"fmt"
	"net/http"

	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/gin-gonic/gin"
)

// TaskHandler 任务处理器（统一代码任务模型）
type TaskHandler struct {
	taskService *services.TaskService
}

// NewTaskHandler 创建任务处理器
func NewTaskHandler(taskService *services.TaskService) *TaskHandler {
	return &TaskHandler{taskService: taskService}
}

// GetTemplates 获取任务模板列表
// GET /api/v1/tasks/templates
func (h *TaskHandler) GetTemplates(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"categories": h.taskService.GetTemplates(c.Request.Context())})
}

// GenerateTask 大模型根据需求生成代码，创建草稿任务
// POST /api/v1/tasks/generate
func (h *TaskHandler) GenerateTask(c *gin.Context) {
	var req services.GenerateTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	task, err := h.taskService.GenerateTask(c.Request.Context(), CurrentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, task)
}

// ConfirmTask 确认草稿任务，进入执行队列
// POST /api/v1/tasks/:id/confirm
func (h *TaskHandler) ConfirmTask(c *gin.Context) {
	task, err := h.taskService.ConfirmTask(c.Request.Context(), c.Param("id"), CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, task)
}

// PreflightTask 在隔离 sandbox 里运行草稿代码并返回标准输出、错误输出和退出状态。
func (h *TaskHandler) PreflightTask(c *gin.Context) {
	result, err := h.taskService.PreflightTask(c.Request.Context(), c.Param("id"), CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, result)
}

// UpdateTaskCode 修改草稿任务的代码
// PUT /api/v1/tasks/:id/code
func (h *TaskHandler) UpdateTaskCode(c *gin.Context) {
	var req services.UpdateCodeRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	if err := h.taskService.UpdateTaskCode(c.Request.Context(), c.Param("id"), CurrentUserID(c), req.Code); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "代码已更新"})
}

// FixTask 失败后让大模型修复代码，生成新草稿
// POST /api/v1/tasks/:id/fix
func (h *TaskHandler) FixTask(c *gin.Context) {
	task, err := h.taskService.FixTask(c.Request.Context(), c.Param("id"), CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, task)
}

// CreateTask 用户直接提交代码创建任务
// POST /api/v1/tasks
func (h *TaskHandler) CreateTask(c *gin.Context) {
	var req services.CreateCodeTaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	task, err := h.taskService.CreateCodeTask(c.Request.Context(), CurrentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, task)
}

// GetTask 获取任务详情
// GET /api/v1/tasks/:id
func (h *TaskHandler) GetTask(c *gin.Context) {
	task, err := h.taskService.GetTask(c.Request.Context(), c.Param("id"), CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, task)
}

// ListTasks 获取任务列表
// GET /api/v1/tasks
func (h *TaskHandler) ListTasks(c *gin.Context) {
	var req services.ListTasksRequest
	if err := c.ShouldBindQuery(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误: " + err.Error()})
		return
	}

	resp, err := h.taskService.ListTasks(c.Request.Context(), CurrentUserID(c), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, resp)
}

// CancelTask 取消任务
// POST /api/v1/tasks/:id/cancel
func (h *TaskHandler) CancelTask(c *gin.Context) {
	if err := h.taskService.CancelTask(c.Request.Context(), c.Param("id"), CurrentUserID(c)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "任务已取消"})
}

// RetryTask 重试任务
// POST /api/v1/tasks/:id/retry
func (h *TaskHandler) RetryTask(c *gin.Context) {
	if err := h.taskService.RetryTask(c.Request.Context(), c.Param("id"), CurrentUserID(c)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "任务已重试"})
}

// DeleteTask 删除任务
// DELETE /api/v1/tasks/:id
func (h *TaskHandler) DeleteTask(c *gin.Context) {
	if err := h.taskService.DeleteTask(c.Request.Context(), c.Param("id"), CurrentUserID(c)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "任务已删除"})
}

// EnableTask 启用定时任务
// POST /api/v1/tasks/:id/enable
func (h *TaskHandler) EnableTask(c *gin.Context) {
	h.setTaskEnabled(c, true)
}

// DisableTask 停用定时任务
// POST /api/v1/tasks/:id/disable
func (h *TaskHandler) DisableTask(c *gin.Context) {
	h.setTaskEnabled(c, false)
}

// setTaskEnabled 启用/停用定时任务的公共逻辑
func (h *TaskHandler) setTaskEnabled(c *gin.Context, enabled bool) {
	if err := h.taskService.SetTaskEnabled(c.Request.Context(), c.Param("id"), CurrentUserID(c), enabled); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	action := "启用"
	if !enabled {
		action = "停用"
	}
	c.JSON(http.StatusOK, gin.H{"message": fmt.Sprintf("定时任务已%s", action)})
}

// GetTaskStats 获取任务统计
// GET /api/v1/tasks/stats
func (h *TaskHandler) GetTaskStats(c *gin.Context) {
	stats, err := h.taskService.GetTaskStats(c.Request.Context(), CurrentUserID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, stats)
}
