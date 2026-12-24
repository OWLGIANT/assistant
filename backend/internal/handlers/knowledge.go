package handlers

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/services"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/gin-gonic/gin"
)

// KnowledgeHandler 知识库处理器。
type KnowledgeHandler struct {
	svc *services.KnowledgeService
}

// NewKnowledgeHandler 创建知识库处理器。
func NewKnowledgeHandler(st *store.Store, cfg *config.Settings) *KnowledgeHandler {
	return &KnowledgeHandler{svc: services.NewKnowledgeService(st, cfg)}
}

// ListBases 列出可见知识库
// @Summary 获取知识库列表
// @Description 获取用户可见的所有知识库
// @Tags 知识库
// @Produce json
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "items: 知识库列表"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/knowledge/bases [get]
func (h *KnowledgeHandler) ListBases(c *gin.Context) {
	items, err := h.svc.ListBases(c.Query("user_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	if items == nil {
		items = []*store.KnowledgeBaseSummary{}
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

// CreateBase 创建知识库
// @Summary 创建知识库
// @Description 创建新的知识库
// @Tags 知识库
// @Accept json
// @Produce json
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "知识库信息"
// @Success 201 {object} map[string]interface{} "创建的知识库信息"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/knowledge/bases [post]
func (h *KnowledgeHandler) CreateBase(c *gin.Context) {
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	item, err := h.svc.CreateBase(c.Query("user_id"), body)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, item)
}

// UpdateBase 更新知识库
// @Summary 更新知识库
// @Description 更新指定知识库的信息
// @Tags 知识库
// @Accept json
// @Produce json
// @Param knowledge_base_id path int true "知识库ID"
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "更新信息"
// @Success 200 {object} map[string]interface{} "更新后的知识库信息"
// @Failure 400 {object} map[string]string "知识库ID无效"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/knowledge/bases/{knowledge_base_id} [patch]
func (h *KnowledgeHandler) UpdateBase(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("knowledge_base_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的知识库 ID"})
		return
	}
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	item, err := h.svc.UpdateBase(id, c.Query("user_id"), body)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, item)
}

// DeleteBase 删除知识库
// @Summary 删除知识库
// @Description 删除指定的知识库
// @Tags 知识库
// @Produce json
// @Param knowledge_base_id path int true "知识库ID"
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]string "message: 删除成功消息"
// @Failure 400 {object} map[string]string "知识库ID无效"
// @Failure 404 {object} map[string]string "知识库不存在"
// @Router /api/v1/knowledge/bases/{knowledge_base_id} [delete]
func (h *KnowledgeHandler) DeleteBase(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("knowledge_base_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的知识库 ID"})
		return
	}
	message, err := h.svc.DeleteBase(id, c.Query("user_id"))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": message})
}

// BindSessionKBs 整体替换会话绑定
// @Summary 绑定会话知识库
// @Description 为指定会话绑定知识库列表
// @Tags 知识库
// @Accept json
// @Produce json
// @Param session_id path string true "会话ID"
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "knowledge_base_ids: 知识库ID列表"
// @Success 200 {object} map[string]interface{} "knowledge_base_ids: 绑定的知识库ID列表"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/knowledge/sessions/{session_id}/knowledge-bases [put]
func (h *KnowledgeHandler) BindSessionKBs(c *gin.Context) {
	ids, err := h.readBindingRequest(c)
	if err != nil {
		return
	}
	result, err := h.svc.BindSessionKBs(c.Param("session_id"), c.Query("user_id"), ids)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"knowledge_base_ids": result})
}

// GetSessionKBs 读取会话绑定
// @Summary 获取会话绑定的知识库
// @Description 获取指定会话绑定的知识库列表
// @Tags 知识库
// @Produce json
// @Param session_id path string true "会话ID"
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "knowledge_base_ids: 知识库ID列表"
// @Router /api/v1/knowledge/sessions/{session_id}/knowledge-bases [get]
func (h *KnowledgeHandler) GetSessionKBs(c *gin.Context) {
	ids, err := h.svc.GetSessionKBs(c.Param("session_id"), c.Query("user_id"))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"knowledge_base_ids": ids})
}

// BindAgentKBs 设置 Agent 默认绑定
// @Summary 绑定Agent知识库
// @Description 为指定Agent设置默认绑定的知识库列表
// @Tags 知识库
// @Accept json
// @Produce json
// @Param agent_id path string true "Agent ID"
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "knowledge_base_ids: 知识库ID列表"
// @Success 200 {object} map[string]interface{} "knowledge_base_ids: 绑定的知识库ID列表"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/knowledge/agents/{agent_id}/knowledge-bases [put]
func (h *KnowledgeHandler) BindAgentKBs(c *gin.Context) {
	ids, err := h.readBindingRequest(c)
	if err != nil {
		return
	}
	result, err := h.svc.BindAgentKBs(c.Param("agent_id"), c.Query("user_id"), ids)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"knowledge_base_ids": result})
}

// GetAgentKBs 读取 Agent 默认绑定
// @Summary 获取Agent绑定的知识库
// @Description 获取指定Agent默认绑定的知识库列表
// @Tags 知识库
// @Produce json
// @Param agent_id path string true "Agent ID"
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "knowledge_base_ids: 知识库ID列表"
// @Router /api/v1/knowledge/agents/{agent_id}/knowledge-bases [get]
func (h *KnowledgeHandler) GetAgentKBs(c *gin.Context) {
	ids, err := h.svc.GetAgentKBs(c.Param("agent_id"), c.Query("user_id"))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"knowledge_base_ids": ids})
}

func (h *KnowledgeHandler) readBindingRequest(c *gin.Context) ([]int64, error) {
	var body struct {
		KnowledgeBaseIDs []int64 `json:"knowledge_base_ids"`
	}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return nil, err
	}
	return body.KnowledgeBaseIDs, nil
}

// GetIngestDefaults 获取默认切分参数
// @Summary 获取摄入默认参数
// @Description 获取文档摄入的默认切分参数配置
// @Tags 知识库
// @Produce json
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "摄入默认参数"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/knowledge/ingest-defaults [get]
func (h *KnowledgeHandler) GetIngestDefaults(c *gin.Context) {
	out, err := h.svc.GetIngestDefaults(c.Query("user_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// SaveIngestDefaults 保存默认切分参数
// @Summary 保存摄入默认参数
// @Description 保存文档摄入的默认切分参数配置
// @Tags 知识库
// @Accept json
// @Produce json
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "摄入参数配置"
// @Success 200 {object} map[string]interface{} "保存后的参数"
// @Failure 422 {object} map[string]string "参数错误"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/knowledge/ingest-defaults [put]
func (h *KnowledgeHandler) SaveIngestDefaults(c *gin.Context) {
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	out, err := h.svc.SaveIngestDefaults(c.Query("user_id"), body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// GetRAGSettings 读取检索策略
// @Summary 获取RAG设置
// @Description 获取检索增强生成(RAG)的策略配置
// @Tags 知识库
// @Produce json
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "RAG策略配置"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/knowledge/rag-settings [get]
func (h *KnowledgeHandler) GetRAGSettings(c *gin.Context) {
	out, err := h.svc.GetRAGSettings(c.Query("user_id"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// SaveRAGSettings 保存检索策略
// @Summary 保存RAG设置
// @Description 保存检索增强生成(RAG)的策略配置
// @Tags 知识库
// @Accept json
// @Produce json
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "RAG策略配置"
// @Success 200 {object} map[string]interface{} "保存后的配置"
// @Failure 422 {object} map[string]string "参数错误"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/knowledge/rag-settings [put]
func (h *KnowledgeHandler) SaveRAGSettings(c *gin.Context) {
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	out, err := h.svc.SaveRAGSettings(c.Query("user_id"), body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// GetRuntimeInfo 查看 Embedding 模型与维度
// @Summary 获取运行时信息
// @Description 获取Embedding模型名称和向量维度信息
// @Tags 知识库
// @Produce json
// @Success 200 {object} map[string]interface{} "model: 模型名称, dimension: 向量维度"
// @Router /api/v1/knowledge/runtime-info [get]
func (h *KnowledgeHandler) GetRuntimeInfo(c *gin.Context) {
	c.JSON(http.StatusOK, h.svc.GetRuntimeInfo())
}

// ListDocuments 列出文档
// @Summary 获取文档列表
// @Description 获取知识库文档列表，支持按知识库ID筛选
// @Tags 知识库
// @Produce json
// @Param user_id query string false "用户ID"
// @Param knowledge_base_id query int false "知识库ID"
// @Success 200 {object} map[string]interface{} "items: 文档列表, total: 总数, ready: 就绪数, failed: 失败数"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/knowledge/documents [get]
func (h *KnowledgeHandler) ListDocuments(c *gin.Context) {
	var kbID *int64
	if v := c.Query("knowledge_base_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			kbID = &id
		}
	}
	items, ready, failed, err := h.svc.ListDocuments(c.Query("user_id"), kbID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items), "ready": ready, "failed": failed})
}

// UploadDocuments 上传文档（multipart files 字段）并排队索引
// @Summary 上传文档
// @Description 上传文档文件到知识库并自动进行索引处理
// @Tags 知识库
// @Accept multipart/form-data
// @Produce json
// @Param user_id query string false "用户ID"
// @Param knowledge_base_id formData int true "知识库ID"
// @Param files formData file true "文档文件（支持多个）"
// @Success 200 {object} map[string]interface{} "uploaded: 上传成功数, failed: 失败数, documents: 文档列表"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/knowledge/documents/upload [post]
func (h *KnowledgeHandler) UploadDocuments(c *gin.Context) {
	form, err := c.MultipartForm()
	if err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "files 字段缺失"})
		return
	}
	files := form.File["files"]
	if len(files) == 0 {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "files 字段缺失"})
		return
	}
	var kbID int64
	if v := c.PostForm("knowledge_base_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": "无效的知识库 ID"})
			return
		}
		kbID = id
	} else {
		id, err := h.svc.EnsureDefaultKB(c.PostForm("user_id"))
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
			return
		}
		kbID = id
	}
	overrides := map[string]interface{}{}
	for _, key := range []string{"chunk_size", "chunk_overlap", "min_chunk_chars", "heading_level"} {
		if v := c.PostForm(key); v != "" {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				overrides[key] = f
			}
		}
	}
	for _, key := range []string{"faq_mode", "contextual_enrichment"} {
		if v := c.PostForm(key); v != "" {
			overrides[key] = v == "true"
		}
	}

	accepted, items, rejected, err := h.svc.UploadDocuments(files, kbID, overrides)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}

	// 异步建立索引（对齐 BackgroundTasks 行为）。
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		for _, item := range items {
			if id, ok := item["id"].(int64); ok {
				_ = h.svc.IndexDocument(ctx, id)
			}
		}
	}()

	c.JSON(http.StatusAccepted, gin.H{"items": items, "rejected": rejected, "accepted": accepted})
}

func (h *KnowledgeHandler) kbStoreEnsure(userID string) (int64, error) {
	return h.ensureKB(userID)
}

// ensureKB 委托 store 建默认库。
func (h *KnowledgeHandler) ensureKB(userID string) (int64, error) {
	return h.svc.EnsureDefaultKB(userID)
}

// GetDocument 查询文档详情
// @Summary 获取文档详情
// @Description 根据文档ID获取文档的详细信息
// @Tags 知识库
// @Produce json
// @Param document_id path int true "文档ID"
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "文档详细信息"
// @Failure 400 {object} map[string]string "文档ID无效"
// @Failure 404 {object} map[string]string "文档不存在"
// @Router /api/v1/knowledge/documents/{document_id} [get]
func (h *KnowledgeHandler) GetDocument(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("document_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的文档 ID"})
		return
	}
	detail, err := h.svc.GetDocumentDetail(id, c.Query("user_id"))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, detail)
}

// UpdateDocument 保存校对稿并重新索引
// @Summary 更新文档
// @Description 更新文档内容并自动重新索引
// @Tags 知识库
// @Accept json
// @Produce json
// @Param document_id path int true "文档ID"
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "更新内容"
// @Success 200 {object} map[string]interface{} "更新后的文档信息"
// @Failure 400 {object} map[string]string "文档ID无效"
// @Failure 404 {object} map[string]string "文档不存在"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/knowledge/documents/{document_id} [put]
func (h *KnowledgeHandler) UpdateDocument(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("document_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的文档 ID"})
		return
	}
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	item, err := h.svc.UpdateDocument(id, c.Query("user_id"), body)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		_ = h.svc.IndexDocument(ctx, id)
	}()
	c.JSON(http.StatusOK, item)
}

// UpdateDocumentMetadata 更新来源元数据
// @Summary 更新文档元数据
// @Description 更新文档的元数据信息（不重新索引）
// @Tags 知识库
// @Accept json
// @Produce json
// @Param document_id path int true "文档ID"
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "元数据"
// @Success 200 {object} map[string]interface{} "更新后的文档信息"
// @Failure 400 {object} map[string]string "文档ID无效"
// @Failure 404 {object} map[string]string "文档不存在"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/knowledge/documents/{document_id}/metadata [patch]
func (h *KnowledgeHandler) UpdateDocumentMetadata(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("document_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的文档 ID"})
		return
	}
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	item, err := h.svc.UpdateDocumentMetadata(id, c.Query("user_id"), body)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, item)
}

// RetryDocument 重新索引失败文档
// @Summary 重试文档索引
// @Description 对失败的文档重新进行索引处理
// @Tags 知识库
// @Produce json
// @Param document_id path int true "文档ID"
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "message: 提示消息, document: 文档信息"
// @Failure 400 {object} map[string]string "文档ID无效"
// @Failure 404 {object} map[string]string "文档不存在"
// @Router /api/v1/knowledge/documents/{document_id}/retry [post]
func (h *KnowledgeHandler) RetryDocument(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("document_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的文档 ID"})
		return
	}
	item, err := h.svc.RetryDocument(id, c.Query("user_id"))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		_ = h.svc.IndexDocument(ctx, id)
	}()
	c.JSON(http.StatusOK, gin.H{"message": "已加入索引队列", "document": item})
}

// DeleteDocument 删除文档
// @Summary 删除文档
// @Description 删除指定文档及其索引
// @Tags 知识库
// @Produce json
// @Param document_id path int true "文档ID"
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]string "message: 删除成功消息"
// @Failure 400 {object} map[string]string "文档ID无效"
// @Failure 404 {object} map[string]string "文档不存在"
// @Router /api/v1/knowledge/documents/{document_id} [delete]
func (h *KnowledgeHandler) DeleteDocument(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("document_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的文档 ID"})
		return
	}
	if err := h.svc.DeleteDocument(id, c.Query("user_id")); err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "文档及索引已删除"})
}

// ReloadDocumentSource 从源文件重新解析
// @Summary 重新加载文档源
// @Description 从源文件重新解析文档内容并重新索引
// @Tags 知识库
// @Produce json
// @Param document_id path int true "文档ID"
// @Param user_id query string false "用户ID"
// @Success 200 {object} map[string]interface{} "message: 提示消息, document: 文档信息"
// @Failure 400 {object} map[string]string "文档ID无效"
// @Failure 404 {object} map[string]string "文档不存在或源文件不存在"
// @Router /api/v1/knowledge/documents/{document_id}/reload-source [post]
func (h *KnowledgeHandler) ReloadDocumentSource(c *gin.Context) {
	id, err := strconv.ParseInt(c.Param("document_id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"detail": "无效的文档 ID"})
		return
	}
	item, err := h.svc.ReloadDocumentSource(id, c.Query("user_id"))
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		defer cancel()
		_ = h.svc.IndexDocument(ctx, id)
	}()
	c.JSON(http.StatusOK, gin.H{"message": "已从源文件重新解析并加入索引队列", "document": item})
}

// TestRetrieval 检索测试
// @Summary 测试知识检索
// @Description 测试知识库检索功能，返回检索结果
// @Tags 知识库
// @Accept json
// @Produce json
// @Param user_id query string false "用户ID"
// @Param request body map[string]interface{} true "检索测试参数"
// @Success 200 {object} map[string]interface{} "检索结果"
// @Failure 422 {object} map[string]string "参数错误"
// @Router /api/v1/knowledge/retrieve-test [post]
func (h *KnowledgeHandler) TestRetrieval(c *gin.Context) {
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	out, err := h.svc.TestRetrieval(c.Query("user_id"), body)
	if err != nil {
		c.JSON(services.HTTPStatus(err), gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// IngestPreview 切分试跑
// @Summary 预览文档切分
// @Description 预览文档切分效果，不实际保存
// @Tags 知识库
// @Accept json
// @Produce json
// @Param request body map[string]interface{} true "text: 文本内容, 切分参数"
// @Success 200 {object} map[string]interface{} "切分结果预览"
// @Failure 422 {object} map[string]string "参数错误"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/knowledge/ingest-preview [post]
func (h *KnowledgeHandler) IngestPreview(c *gin.Context) {
	var body map[string]interface{}
	if err := c.ShouldBindJSON(&body); err != nil {
		c.JSON(http.StatusUnprocessableEntity, gin.H{"detail": err.Error()})
		return
	}
	text, _ := body["text"].(string)
	out, err := h.svc.IngestPreview(text, body)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, out)
}

// ListAuditLogs 查看最近管理记录
// @Summary 获取审计日志
// @Description 获取知识库管理操作的审计日志
// @Tags 知识库
// @Produce json
// @Param user_id query string false "用户ID"
// @Param knowledge_base_id query int false "知识库ID"
// @Param limit query int false "返回数量限制，默认50"
// @Success 200 {object} map[string]interface{} "items: 日志列表"
// @Failure 500 {object} map[string]string "服务器错误"
// @Router /api/v1/knowledge/audit-logs [get]
func (h *KnowledgeHandler) ListAuditLogs(c *gin.Context) {
	limit := 50
	if v := c.Query("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	var kbID *int64
	if v := c.Query("knowledge_base_id"); v != "" {
		id, err := strconv.ParseInt(v, 10, 64)
		if err == nil {
			kbID = &id
		}
	}
	items, err := h.svc.ListAuditLogs(limit, c.Query("user_id"), kbID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"detail": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}
