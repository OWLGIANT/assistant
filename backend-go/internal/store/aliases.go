package store

import "github.com/OWLGIANT/assistant/internal/models"

// 模型别名：runner/services 层使用更短的本地名称。
type AgentTraceModel = models.AgentTrace
type UsageModel = models.UsageRow
type QuestionRunModel = models.QuestionRun
type ChatSessionModel = models.ChatSession
type ChatMessageModel = models.ChatMessage
type KnowledgeBaseModel = models.KnowledgeBase
type KnowledgeDocumentModel = models.KnowledgeDocument

type UserToolConfig = models.UserToolConfig
