package router

import (
	"github.com/OWLGIANT/assistant/internal/handlers"
	"github.com/gin-gonic/gin"
)

// registerKnowledgeRoutes 注册知识库相关路由。
func registerKnowledgeRoutes(v1 *gin.RouterGroup, h *handlers.KnowledgeHandler) {
	kb := v1.Group("/knowledge")
	{
		// 知识库 CRUD
		kb.GET("/bases", h.ListBases)
		kb.POST("/bases", h.CreateBase)
		kb.PATCH("/bases/:knowledge_base_id", h.UpdateBase)
		kb.DELETE("/bases/:knowledge_base_id", h.DeleteBase)

		// 会话-知识库绑定
		kb.PUT("/sessions/:session_id/knowledge-bases", h.BindSessionKBs)
		kb.GET("/sessions/:session_id/knowledge-bases", h.GetSessionKBs)

		// Agent-知识库绑定
		kb.GET("/agents/:agent_id/knowledge-bases", h.GetAgentKBs)
		kb.PUT("/agents/:agent_id/knowledge-bases", h.BindAgentKBs)

		// 配置管理
		kb.GET("/ingest-defaults", h.GetIngestDefaults)
		kb.PUT("/ingest-defaults", h.SaveIngestDefaults)
		kb.GET("/rag-settings", h.GetRAGSettings)
		kb.PUT("/rag-settings", h.SaveRAGSettings)
		kb.GET("/runtime-info", h.GetRuntimeInfo)

		// 文档管理
		kb.GET("/documents", h.ListDocuments)
		kb.POST("/documents/upload", h.UploadDocuments)
		kb.GET("/documents/:document_id", h.GetDocument)
		kb.PUT("/documents/:document_id", h.UpdateDocument)
		kb.PATCH("/documents/:document_id/metadata", h.UpdateDocumentMetadata)
		kb.POST("/documents/:document_id/retry", h.RetryDocument)
		kb.DELETE("/documents/:document_id", h.DeleteDocument)
		kb.POST("/documents/:document_id/reload-source", h.ReloadDocumentSource)

		// 功能性接口
		kb.POST("/ingest-preview", h.IngestPreview)
		kb.POST("/retrieve-test", h.TestRetrieval)
		kb.GET("/audit-logs", h.ListAuditLogs)
	}
}
