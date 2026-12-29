package handlers

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/gin-gonic/gin"
)

// EvaluationHandler 测评处理器：测评集管理、测评任务创建与查询。
type EvaluationHandler struct {
	svc *services.EvaluationService
}

// NewEvaluationHandler 创建测评处理器。
func NewEvaluationHandler(svc *services.EvaluationService) *EvaluationHandler {
	return &EvaluationHandler{svc: svc}
}

// ==================== Dataset APIs ====================

// UploadDataset 上传测评集
// POST /v1/evaluation/datasets
// @Summary 上传测评集
// @Description 上传JSONL格式的测评数据集
// @Tags 测评
// @Accept multipart/form-data
// @Produce json
// @Param file formData file true "JSONL文件"
// @Param name formData string true "测评集名称"
// @Param description formData string false "描述"
// @Param knowledge_base_id formData int false "关联知识库ID"
// @Success 200 {object} services.UploadDatasetResponse
// @Failure 400 {object} map[string]string
// @Failure 422 {object} map[string]string
// @Router /api/v1/evaluation/datasets [post]
func (h *EvaluationHandler) UploadDataset(c *gin.Context) {
	// 1. 获取文件
	file, err := c.FormFile("file")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少文件参数"})
		return
	}

	// 2. 获取其他参数
	name := c.PostForm("name")
	description := c.PostForm("description")
	userID := c.PostForm("user_id")

	// 3. 验证必填字段
	if name == "" || userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少必需参数 name 或 user_id"})
		return
	}

	// 4. 验证文件大小（< 10MB）
	if file.Size > 10*1024*1024 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "文件大小超过10MB限制"})
		return
	}

	// 5. 验证文件扩展名
	if !strings.HasSuffix(strings.ToLower(file.Filename), ".jsonl") {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "仅支持 .jsonl 文件"})
		return
	}

	// 6. 保存临时文件
	tempFile, err := os.CreateTemp("", "eval-upload-*.jsonl")
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "创建临时文件失败"})
		return
	}
	tempPath := tempFile.Name()
	tempFile.Close()

	if err := c.SaveUploadedFile(file, tempPath); err != nil {
		os.Remove(tempPath)
		c.JSON(http.StatusInternalServerError, gin.H{"detail": "保存上传文件失败"})
		return
	}

	// 7. 解析 knowledge_base_id（可选）
	var knowledgeBaseID *int64
	if kbIDStr := c.PostForm("knowledge_base_id"); kbIDStr != "" {
		kbID, err := strconv.ParseInt(kbIDStr, 10, 64)
		if err != nil {
			os.Remove(tempPath)
			c.JSON(http.StatusBadRequest, gin.H{"detail": "knowledge_base_id 格式错误"})
			return
		}
		knowledgeBaseID = &kbID
	}

	// 8. 调用 service 层
	req := &services.UploadDatasetRequest{
		UserID:          userID,
		Name:            name,
		Description:     description,
		FileName:        file.Filename,
		FilePath:        tempPath,
		KnowledgeBaseID: knowledgeBaseID,
	}

	result, err := h.svc.UploadDataset(c.Request.Context(), req)
	if err != nil {
		os.Remove(tempPath)
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 9. 返回结果
	c.JSON(http.StatusOK, result)
}

// ListDatasets 列出测评集
// GET /v1/evaluation/datasets
// @Summary 列出测评集
// @Description 获取用户的测评数据集列表
// @Tags 测评
// @Produce json
// @Param user_id query string true "用户ID"
// @Param knowledge_base_id query int false "知识库ID"
// @Param limit query int false "分页大小" default(20)
// @Param offset query int false "偏移量" default(0)
// @Success 200 {object} services.ListDatasetsResponse
// @Failure 400 {object} map[string]string
// @Router /api/v1/evaluation/datasets [get]
func (h *EvaluationHandler) ListDatasets(c *gin.Context) {
	// 1. 解析查询参数
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少必需参数 user_id"})
		return
	}

	// 2. 解析可选参数
	var knowledgeBaseID *int64
	if kbIDStr := c.Query("knowledge_base_id"); kbIDStr != "" {
		kbID, err := strconv.ParseInt(kbIDStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "knowledge_base_id 格式错误"})
			return
		}
		knowledgeBaseID = &kbID
	}

	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	// 3. 调用 service 层
	req := &services.ListDatasetsRequest{
		UserID:          userID,
		KnowledgeBaseID: knowledgeBaseID,
		Limit:           limit,
		Offset:          offset,
	}

	result, err := h.svc.ListDatasets(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 4. 返回结果
	c.JSON(http.StatusOK, result)
}

// DeleteDataset 删除测评集
// DELETE /v1/evaluation/datasets/:id
// @Summary 删除测评集
// @Description 删除指定的测评数据集
// @Tags 测评
// @Produce json
// @Param id path int true "测评集ID"
// @Param user_id query string true "用户ID"
// @Success 204 "删除成功"
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/evaluation/datasets/{id} [delete]
func (h *EvaluationHandler) DeleteDataset(c *gin.Context) {
	// 1. 解析路径参数
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的测评集ID"})
		return
	}

	// 2. 解析查询参数
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少必需参数 user_id"})
		return
	}

	// 3. 调用 service 层
	if err := h.svc.DeleteDataset(c.Request.Context(), id, userID); err != nil {
		if strings.Contains(err.Error(), "无权") {
			c.JSON(http.StatusForbidden, gin.H{"detail": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "获取测评集失败") {
			c.JSON(http.StatusNotFound, gin.H{"detail": "测评集不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 4. 返回 204 No Content
	c.Status(http.StatusNoContent)
}

// DownloadDataset 下载测评集
// GET /v1/evaluation/datasets/:id/download
// @Summary 下载测评集
// @Description 下载测评集的JSONL文件
// @Tags 测评
// @Produce application/x-ndjson
// @Param id path int true "测评集ID"
// @Param user_id query string true "用户ID"
// @Success 200 {file} binary
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/evaluation/datasets/{id}/download [get]
func (h *EvaluationHandler) DownloadDataset(c *gin.Context) {
	// 1. 解析路径参数
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的测评集ID"})
		return
	}

	// 2. 解析查询参数
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少必需参数 user_id"})
		return
	}

	// 3. 调用 service 层获取文件路径
	filePath, err := h.svc.DownloadDataset(c.Request.Context(), id, userID)
	if err != nil {
		if strings.Contains(err.Error(), "无权") {
			c.JSON(http.StatusForbidden, gin.H{"detail": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "获取测评集失败") {
			c.JSON(http.StatusNotFound, gin.H{"detail": "测评集不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 4. 检查文件是否存在
	if _, err := os.Stat(filePath); os.IsNotExist(err) {
		c.JSON(http.StatusNotFound, gin.H{"detail": "文件不存在"})
		return
	}

	// 5. 返回文件
	c.Header("Content-Type", "application/x-ndjson")
	c.Header("Content-Disposition", "attachment; filename=dataset.jsonl")
	c.File(filePath)
}

// ==================== Run APIs ====================

// CreateRun 创建测评任务
// POST /v1/evaluation/runs
// @Summary 创建测评任务
// @Description 创建新的测评任务（异步执行）
// @Tags 测评
// @Accept json
// @Produce json
// @Param request body services.CreateRunRequest true "创建请求"
// @Success 200 {object} services.CreateRunResponse
// @Failure 400 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/evaluation/runs [post]
func (h *EvaluationHandler) CreateRun(c *gin.Context) {
	// 1. 解析 JSON body
	var body struct {
		UserID          string                 `json:"user_id" binding:"required"`
		DatasetID       int64                  `json:"dataset_id" binding:"required"`
		KnowledgeBaseID int64                  `json:"knowledge_base_id" binding:"required"`
		ConfigOverride  map[string]interface{} `json:"config_override"`
	}

	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求参数错误: " + err.Error()})
		return
	}

	// 2. 调用 service 层
	req := &services.CreateRunRequest{
		UserID:          body.UserID,
		DatasetID:       body.DatasetID,
		KnowledgeBaseID: body.KnowledgeBaseID,
		ConfigOverride:  body.ConfigOverride,
	}

	result, err := h.svc.CreateRun(c.Request.Context(), req)
	if err != nil {
		if strings.Contains(err.Error(), "无权") {
			c.JSON(http.StatusForbidden, gin.H{"detail": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "获取测评集失败") {
			c.JSON(http.StatusNotFound, gin.H{"detail": "测评集不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 3. 返回结果
	c.JSON(http.StatusOK, result)
}

// ListRuns 列出测评任务
// GET /v1/evaluation/runs
// @Summary 列出测评任务
// @Description 获取测评任务列表
// @Tags 测评
// @Produce json
// @Param user_id query string true "用户ID"
// @Param dataset_id query int false "测评集ID"
// @Param knowledge_base_id query int false "知识库ID"
// @Param status query string false "状态" Enums(pending, running, completed, failed)
// @Param limit query int false "分页大小" default(20)
// @Param offset query int false "偏移量" default(0)
// @Success 200 {object} services.ListRunsResponse
// @Failure 400 {object} map[string]string
// @Router /api/v1/evaluation/runs [get]
func (h *EvaluationHandler) ListRuns(c *gin.Context) {
	// 1. 解析查询参数
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少必需参数 user_id"})
		return
	}

	// 2. 解析可选参数
	var datasetID *int64
	if dsIDStr := c.Query("dataset_id"); dsIDStr != "" {
		dsID, err := strconv.ParseInt(dsIDStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "dataset_id 格式错误"})
			return
		}
		datasetID = &dsID
	}

	var knowledgeBaseID *int64
	if kbIDStr := c.Query("knowledge_base_id"); kbIDStr != "" {
		kbID, err := strconv.ParseInt(kbIDStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"detail": "knowledge_base_id 格式错误"})
			return
		}
		knowledgeBaseID = &kbID
	}

	status := c.Query("status")
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))

	// 3. 调用 service 层
	req := &services.ListRunsRequest{
		UserID:          userID,
		DatasetID:       datasetID,
		KnowledgeBaseID: knowledgeBaseID,
		Status:          status,
		Limit:           limit,
		Offset:          offset,
	}

	result, err := h.svc.ListRuns(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 4. 返回结果
	c.JSON(http.StatusOK, result)
}

// GetRun 获取测评任务详情
// GET /v1/evaluation/runs/:id
// @Summary 获取测评任务详情
// @Description 获取测评任务的完整信息（包含报告和详细结果）
// @Tags 测评
// @Produce json
// @Param id path int true "测评任务ID"
// @Param user_id query string true "用户ID"
// @Success 200 {object} services.GetRunResponse
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/evaluation/runs/{id} [get]
func (h *EvaluationHandler) GetRun(c *gin.Context) {
	// 1. 解析路径参数
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的测评任务ID"})
		return
	}

	// 2. 解析查询参数
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少必需参数 user_id"})
		return
	}

	// 3. 调用 service 层
	result, err := h.svc.GetRun(c.Request.Context(), id, userID)
	if err != nil {
		if strings.Contains(err.Error(), "无权") {
			c.JSON(http.StatusForbidden, gin.H{"detail": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "获取测评任务失败") {
			c.JSON(http.StatusNotFound, gin.H{"detail": "测评任务不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 4. 返回结果
	c.JSON(http.StatusOK, result)
}

// CancelRun 取消测评任务
// POST /v1/evaluation/runs/:id/cancel
// @Summary 取消测评任务
// @Description 取消正在执行的测评任务
// @Tags 测评
// @Accept json
// @Produce json
// @Param id path int true "测评任务ID"
// @Param request body map[string]string true "请求体（user_id）"
// @Success 200 {object} map[string]string
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/evaluation/runs/{id}/cancel [post]
func (h *EvaluationHandler) CancelRun(c *gin.Context) {
	// 1. 解析路径参数
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的测评任务ID"})
		return
	}

	// 2. 解析 JSON body
	var body struct {
		UserID string `json:"user_id" binding:"required"`
	}

	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "请求参数错误: " + err.Error()})
		return
	}

	// 3. 调用 service 层
	if err := h.svc.CancelRun(c.Request.Context(), id, body.UserID); err != nil {
		if strings.Contains(err.Error(), "无权") {
			c.JSON(http.StatusForbidden, gin.H{"detail": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "获取测评任务失败") {
			c.JSON(http.StatusNotFound, gin.H{"detail": "测评任务不存在"})
			return
		}
		if strings.Contains(err.Error(), "无法取消") {
			c.JSON(http.StatusBadRequest, gin.H{"detail": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 4. 返回成功
	c.JSON(http.StatusOK, gin.H{"message": "任务取消成功"})
}

// DeleteRun 删除测评任务
// DELETE /v1/evaluation/runs/:id
// @Summary 删除测评任务
// @Description 删除指定的测评任务
// @Tags 测评
// @Produce json
// @Param id path int true "测评任务ID"
// @Param user_id query string true "用户ID"
// @Success 204 "删除成功"
// @Failure 400 {object} map[string]string
// @Failure 403 {object} map[string]string
// @Failure 404 {object} map[string]string
// @Router /api/v1/evaluation/runs/{id} [delete]
func (h *EvaluationHandler) DeleteRun(c *gin.Context) {
	// 1. 解析路径参数
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的测评任务ID"})
		return
	}

	// 2. 解析查询参数
	userID := c.Query("user_id")
	if userID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "缺少必需参数 user_id"})
		return
	}

	// 3. 调用 service 层
	if err := h.svc.DeleteRun(c.Request.Context(), id, userID); err != nil {
		if strings.Contains(err.Error(), "无权") {
			c.JSON(http.StatusForbidden, gin.H{"detail": err.Error()})
			return
		}
		if strings.Contains(err.Error(), "获取测评任务失败") {
			c.JSON(http.StatusNotFound, gin.H{"detail": "测评任务不存在"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 4. 返回 204 No Content
	c.Status(http.StatusNoContent)
}
