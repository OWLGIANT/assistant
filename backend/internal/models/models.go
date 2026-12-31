// Package models 定义与 Python 后端完全一致的数据库表模型。
//
// 生产 PostgreSQL 共 19 张表，本文件按 Python store 层的 ORM 模型逐一对应，
// 表名、列名、主键类型、JSON/向量列类型均保持一致，确保直接替换后能读写既有数据。
package models

import (
	"time"

	"github.com/pgvector/pgvector-go"
	"gorm.io/datatypes"
)

// 通用时间列：Python 端使用 DateTime(timezone=True)，PostgreSQL 为 timestamptz。
type utcTime = time.Time

// ---------- 用户域 ----------

// User 用户表，表名 user。
type User struct {
	ID                   string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	Email                string    `gorm:"type:varchar(255);uniqueIndex;not null" json:"email"`
	Password             string    `gorm:"type:varchar(128);not null" json:"-"`
	Lang                 string    `gorm:"type:varchar(8);default:'zh'" json:"lang"`
	Theme                string    `gorm:"type:varchar(12);not null;default:'system'" json:"theme"`
	SendKey              string    `gorm:"type:varchar(12);not null;default:'enter'" json:"send_key"`
	ContentSafetyEnabled bool      `gorm:"not null;default:true" json:"content_safety_enabled"`
	DefaultModelID       int64     `gorm:"not null;default:0" json:"default_model_id"`
	CreatedAt            time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt            time.Time `gorm:"not null" json:"updated_at"`
}

func (User) TableName() string { return "user" }

// Notification 用户站内消息，来源为真实业务事件。
type Notification struct {
	ID        int64      `gorm:"primaryKey" json:"id"`
	UserID    string     `gorm:"type:varchar(64);not null;index:idx_notification_unread" json:"-"`
	Kind      string     `gorm:"type:varchar(32);not null" json:"kind"`
	Subject   string     `gorm:"type:text" json:"subject"`
	TargetID  string     `gorm:"type:varchar(64)" json:"target_id,omitempty"`
	CreatedAt time.Time  `json:"created_at"`
	ReadAt    *time.Time `gorm:"index:idx_notification_unread" json:"read_at"`
}

// EmailVerification 跨实例共享一次性验证码、失败次数和发送时间。
type EmailVerification struct {
	Email     string `gorm:"type:varchar(255);primaryKey"`
	CodeHash  string `gorm:"type:varchar(128)"`
	SentAt    time.Time
	ExpiresAt time.Time
	Attempts  int
	History   []time.Time `gorm:"serializer:json"`
	Delivered bool
}

// ---------- 会话域 ----------

// ChatSession 会话表，表名 chat_sessions。
type ChatSession struct {
	QueuePaused              bool      `gorm:"not null;default:false" json:"queue_paused"`
	ID                       string    `gorm:"type:varchar(36);primaryKey" json:"id"`
	UserID                   string    `gorm:"type:varchar(64);index;not null" json:"user_id"`
	Title                    string    `gorm:"type:varchar(64);default:'新对话'" json:"title"`
	Summary                  string    `gorm:"type:text;default:''" json:"summary"`
	SummaryUntil             int64     `gorm:"default:0" json:"summary_until"`
	KnowledgeBasesConfigured bool      `gorm:"default:false" json:"knowledge_bases_configured"`
	ModelConfigID            int64     `gorm:"not null;default:0" json:"model_config_id"` // 会话当前使用的模型条目，0 表示系统默认
	CreatedAt                time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt                time.Time `gorm:"not null" json:"updated_at"`
}

func (ChatSession) TableName() string { return "chat_sessions" }

// QueuedPrompt 尚未发给模型的提问，保留入队时的端点和知识库选择。
type QueuedPrompt struct {
	ID               int64     `gorm:"primaryKey" json:"id"`
	SessionID        string    `gorm:"index;not null" json:"-"`
	UserID           string    `gorm:"not null" json:"-"`
	Message          string    `gorm:"type:text;not null" json:"message"`
	ProviderKeyID    int64     `json:"-"`
	ModelConfigID    int64     `json:"-"`
	DeepResearch     bool      `json:"deep_research"`
	KnowledgeAuto    bool      `json:"knowledge_auto"`
	KnowledgeBaseIDs []int64   `gorm:"serializer:json" json:"-"`
	CreatedAt        time.Time `json:"created_at"`
}

// ChatMessage 消息表，表名 chat_messages。
type ChatMessage struct {
	ID        int64          `gorm:"primaryKey;autoIncrement" json:"id"`
	SessionID string         `gorm:"type:varchar(36);index;not null" json:"session_id"`
	Role      string         `gorm:"type:varchar(16);not null" json:"role"`
	Content   string         `gorm:"type:text;default:''" json:"content"`
	ToolCalls datatypes.JSON `gorm:"type:json;default:'[]'" json:"tool_calls"`
	TokensIn  int            `gorm:"default:0" json:"tokens_in"`
	TokensOut int            `gorm:"default:0" json:"tokens_out"`
	CostUSD   float64        `gorm:"type:double precision;default:0" json:"cost_usd"`
	Citations datatypes.JSON `gorm:"type:json;default:'[]'" json:"citations"`
	CreatedAt time.Time      `gorm:"not null" json:"created_at"`
}

func (ChatMessage) TableName() string { return "chat_messages" }

// SessionMemory 会话语义记忆，表名 session_memory。
type SessionMemory struct {
	SessionID       string         `gorm:"type:varchar(36);primaryKey" json:"session_id"`
	Tags            datatypes.JSON `gorm:"type:json;default:'[]'" json:"tags"`
	ShortTermMemory string         `gorm:"type:text;default:''" json:"short_term_memory"`
	LongTermMemory  datatypes.JSON `gorm:"type:json;default:'[]'" json:"long_term_memory"`
	UpdatedAt       time.Time      `gorm:"not null" json:"updated_at"`
}

func (SessionMemory) TableName() string { return "session_memory" }

// MessageAnalysis 消息语义分析结果，表名 message_analyses。
type MessageAnalysis struct {
	MessageID         int64     `gorm:"primaryKey" json:"message_id"`
	NormalizedContent string    `gorm:"type:text;default:''" json:"normalized_content"`
	CreatedAt         time.Time `gorm:"not null" json:"created_at"`
}

func (MessageAnalysis) TableName() string { return "message_analyses" }

// ---------- 知识库域 ----------

// KnowledgeBase 知识库，表名 knowledge_bases；主键为自增整数。
type KnowledgeBase struct {
	GraphMode   string    `gorm:"default:inherit" json:"graph_mode"`
	ID          int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	OwnerID     string    `gorm:"type:varchar(64);index;not null" json:"owner_id"`
	Name        string    `gorm:"type:varchar(128);not null" json:"name"`
	Description string    `gorm:"type:varchar(512);default:''" json:"description"`
	Visibility  string    `gorm:"type:varchar(16);default:'private';index" json:"visibility"`
	Enabled     bool      `gorm:"default:true;index" json:"enabled"`
	CreatedAt   time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt   time.Time `gorm:"not null" json:"updated_at"`
}

func (KnowledgeBase) TableName() string { return "knowledge_bases" }

// ChatSessionKnowledgeBase 会话多库绑定，表名 chat_session_knowledge_bases。
type ChatSessionKnowledgeBase struct {
	SessionID       string    `gorm:"type:varchar(36);primaryKey" json:"session_id"`
	KnowledgeBaseID int64     `gorm:"primaryKey" json:"knowledge_base_id"`
	CreatedAt       time.Time `gorm:"not null" json:"created_at"`
}

func (ChatSessionKnowledgeBase) TableName() string { return "chat_session_knowledge_bases" }

// AgentKnowledgeBase 用户级 Agent 默认绑定，表名 agent_knowledge_bases。
type AgentKnowledgeBase struct {
	UserID          string    `gorm:"type:varchar(64);primaryKey" json:"user_id"`
	AgentID         string    `gorm:"type:varchar(64);primaryKey" json:"agent_id"`
	KnowledgeBaseID int64     `gorm:"primaryKey" json:"knowledge_base_id"`
	CreatedAt       time.Time `gorm:"not null" json:"created_at"`
}

func (AgentKnowledgeBase) TableName() string { return "agent_knowledge_bases" }

// KnowledgeDocument 知识文档，表名 knowledge_documents。
type KnowledgeDocument struct {
	Attributes           string     `gorm:"type:text" json:"attributes"`
	ValidFrom            string     `gorm:"type:varchar(10)" json:"valid_from"`
	ValidUntil           string     `gorm:"type:varchar(10)" json:"valid_until"`
	ID                   int64      `gorm:"primaryKey;autoIncrement" json:"id"`
	KnowledgeBaseID      int64      `gorm:"index;default:1" json:"knowledge_base_id"`
	Path                 string     `gorm:"type:varchar(512);index" json:"path"`
	Title                string     `gorm:"type:varchar(512);default:''" json:"title"`
	SourceFormat         string     `gorm:"type:varchar(16);default:'md'" json:"source_format"`
	Status               string     `gorm:"type:varchar(20);default:'queued';index" json:"status"`
	ContentHash          string     `gorm:"type:varchar(64)" json:"content_hash"`
	SourceContent        []byte     `gorm:"type:bytea" json:"-"`
	EmbeddingModel       string     `gorm:"type:varchar(128);default:''" json:"embedding_model"`
	Revision             int        `gorm:"default:0" json:"revision"`
	ChunkCount           int        `gorm:"default:0" json:"chunk_count"`
	RawText              string     `gorm:"type:text;default:''" json:"raw_text"`
	CleanedText          string     `gorm:"type:text;default:''" json:"cleaned_text"`
	ErrorMessage         string     `gorm:"type:text;default:''" json:"error_message"`
	IndexedAt            *time.Time `json:"indexed_at"`
	ChunkSize            int        `gorm:"default:0" json:"chunk_size"`
	ChunkOverlap         int        `gorm:"default:-1" json:"chunk_overlap"`
	MinChunkChars        int        `gorm:"default:-1" json:"min_chunk_chars"`
	HeadingLevel         int        `gorm:"default:6" json:"heading_level"`
	FAQMode              bool       `gorm:"default:false" json:"faq_mode"`
	ContextualEnrichment bool       `gorm:"default:false" json:"contextual_enrichment"`
	GameVersion          string     `gorm:"type:varchar(128);default:''" json:"game_version"`
	GamePlatform         string     `gorm:"type:varchar(128);default:''" json:"game_platform"`
	PublishedAt          *string    `gorm:"type:varchar(10)" json:"published_at"`
	MedicalSource        string     `gorm:"type:varchar(512);default:''" json:"medical_source"`
	MedicalReviewer      string     `gorm:"type:varchar(256);default:''" json:"medical_reviewer"`
	MedicalReviewedAt    *string    `gorm:"type:varchar(10)" json:"medical_reviewed_at"`
	CreatedAt            time.Time  `gorm:"not null" json:"created_at"`
	UpdatedAt            time.Time  `gorm:"not null" json:"updated_at"`
}

func (KnowledgeDocument) TableName() string { return "knowledge_documents" }

// KnowledgeIngestDefaults 全局默认切分参数，表名 knowledge_ingest_defaults。
type KnowledgeIngestDefaults struct {
	ID                   int64     `gorm:"primaryKey;autoIncrement:false" json:"id"`
	ChunkSize            int       `gorm:"default:700" json:"chunk_size"`
	ChunkOverlap         int       `gorm:"default:100" json:"chunk_overlap"`
	MinChunkChars        int       `gorm:"default:80" json:"min_chunk_chars"`
	HeadingLevel         int       `gorm:"default:6" json:"heading_level"`
	FAQMode              bool      `gorm:"default:false" json:"faq_mode"`
	ContextualEnrichment bool      `gorm:"default:false" json:"contextual_enrichment"`
	UpdatedAt            time.Time `gorm:"not null" json:"updated_at"`
}

func (KnowledgeIngestDefaults) TableName() string { return "knowledge_ingest_defaults" }

// KnowledgeUserIngestDefaults 用户级入库与检索策略，表名 knowledge_user_ingest_defaults。
type KnowledgeUserIngestDefaults struct {
	UserID               string   `gorm:"type:varchar(64);primaryKey" json:"user_id"`
	ChunkSize            int      `gorm:"default:700" json:"chunk_size"`
	ChunkOverlap         int      `gorm:"default:100" json:"chunk_overlap"`
	MinChunkChars        int      `gorm:"default:80" json:"min_chunk_chars"`
	HeadingLevel         int      `gorm:"default:6" json:"heading_level"`
	FAQMode              bool     `gorm:"default:false" json:"faq_mode"`
	ContextualEnrichment bool     `gorm:"default:false" json:"contextual_enrichment"`
	KnowledgeEnabled     *bool    `gorm:"type:boolean" json:"knowledge_enabled"`
	TopK                 *int     `json:"top_k"`
	CandidateK           *int     `json:"candidate_k"`
	HybridEnabled        *bool    `gorm:"type:boolean" json:"hybrid_enabled"`
	KeywordCandidateK    *int     `json:"keyword_candidate_k"`
	KeywordMinCoverage   *float64 `json:"keyword_min_coverage"`
	GraphEnabled         *bool    `gorm:"type:boolean" json:"graph_enabled"`
	GraphCandidateK      *int     `json:"graph_candidate_k"`
	GraphMinCoverage     *float64 `json:"graph_min_coverage"`
	GraphLLMEnabled      *bool    `gorm:"type:boolean" json:"graph_llm_enabled"`
	GraphBatchChars      *int     `json:"graph_batch_chars"`
	RRFK                 *int     `json:"rrf_k"`
	RerankEnabled        *bool    `gorm:"type:boolean" json:"rerank_enabled"`
	RerankCandidateK     *int     `json:"rerank_candidate_k"`
	RerankBaseURL        *string  `gorm:"type:varchar(512)" json:"rerank_base_url"`
	RerankModel          *string  `gorm:"type:varchar(128)" json:"rerank_model"`
	RerankTimeout        *float64 `json:"rerank_timeout"`
	MinSimilarity        *float64 `json:"min_similarity"`
	// 召回前阈值、rerank 后阈值、最终上下文预算分开配置，避免单个 TopK/相似度耦合所有阶段。
	VectorRecallMinSimilarity    *float64 `json:"vector_recall_min_similarity"`
	VectorRecallThresholdEnabled *bool    `gorm:"type:boolean" json:"vector_recall_threshold_enabled"`
	RerankMinScore               *float64 `json:"rerank_min_score"`
	FinalTokenBudget             *int     `json:"final_token_budget"`
	PerDocumentChunkCap          *int     `json:"per_document_chunk_cap"`
	AdaptiveRetrievalEnabled     *bool    `gorm:"type:boolean" json:"adaptive_retrieval_enabled"`
	MaxUploadMB                  *int     `json:"max_upload_mb"`
	// 父子检索：未保存时用环境默认值。
	ParentChildEnabled    *bool     `gorm:"type:boolean" json:"parent_child_enabled"`
	ParentFullDocChars    *int      `json:"parent_full_doc_chars"`
	ParentSectionChars    *int      `json:"parent_section_chars"`
	ParentWindowNeighbors *int      `json:"parent_window_neighbors"`
	ParentMergeRatio      *float64  `json:"parent_merge_ratio"`
	ContextTokenBudget    *int      `json:"context_token_budget"`
	UpdatedAt             time.Time `gorm:"not null" json:"updated_at"`
}

func (KnowledgeUserIngestDefaults) TableName() string { return "knowledge_user_ingest_defaults" }

// KnowledgeChunk 知识片段，表名 knowledge_chunks；embedding 为 pgvector 向量。
type KnowledgeChunk struct {
	ID             int64           `gorm:"primaryKey;autoIncrement" json:"id"`
	DocumentID     int64           `gorm:"index;not null" json:"document_id"`
	ChunkIndex     int             `json:"chunk_index"`
	Content        string          `gorm:"type:text;not null" json:"content"`
	Section        string          `gorm:"type:varchar(512);default:''" json:"section"`
	EmbeddingModel string          `gorm:"type:varchar(128);index" json:"embedding_model"`
	SearchTokens   string          `gorm:"type:text;default:''" json:"search_tokens"`
	Embedding      pgvector.Vector `gorm:"type:vector" json:"-"`
	CreatedAt      time.Time       `gorm:"not null" json:"created_at"`
}

func (KnowledgeChunk) TableName() string { return "knowledge_chunks" }

// KnowledgeGraphEdge 片段实体关系边，表名 knowledge_graph_edges。
type KnowledgeGraphEdge struct {
	ID              int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	KnowledgeBaseID int64     `gorm:"index;not null" json:"knowledge_base_id"`
	DocumentID      int64     `gorm:"index;not null" json:"document_id"`
	ChunkID         int64     `gorm:"index;not null" json:"chunk_id"`
	ChunkIndex      int       `json:"chunk_index"`
	SourceEntity    string    `gorm:"type:varchar(128)" json:"source_entity"`
	TargetEntity    string    `gorm:"type:varchar(128)" json:"target_entity"`
	Relation        string    `gorm:"type:varchar(64);default:'相关'" json:"relation"`
	CreatedAt       time.Time `gorm:"not null" json:"created_at"`
}

func (KnowledgeGraphEdge) TableName() string { return "knowledge_graph_edges" }

// KnowledgeAuditLog 知识库管理审计，表名 knowledge_audit_logs。
type KnowledgeAuditLog struct {
	ID              int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	Action          string    `gorm:"type:varchar(32);index" json:"action"`
	KnowledgeBaseID int64     `gorm:"default:0;index" json:"knowledge_base_id"`
	DocumentID      int64     `gorm:"default:0;index" json:"document_id"`
	DocumentPath    string    `gorm:"type:varchar(512);default:''" json:"document_path"`
	Actor           string    `gorm:"type:varchar(128);default:'local'" json:"actor"`
	Detail          string    `gorm:"type:text;default:''" json:"detail"`
	CreatedAt       time.Time `gorm:"not null;index" json:"created_at"`
}

func (KnowledgeAuditLog) TableName() string { return "knowledge_audit_logs" }

// ---------- 记忆域 ----------

// UserMemory 用户长期记忆，表名 user_memories；embedding 为 pgvector 向量。
type UserMemory struct {
	ID              int64            `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID          string           `gorm:"type:varchar(64);index;not null" json:"user_id"`
	Content         string           `gorm:"type:text;not null" json:"content"`
	MemoryType      string           `gorm:"type:varchar(24);default:'fact'" json:"memory_type"`
	Status          string           `gorm:"type:varchar(24);default:'active';index" json:"status"`
	SourceKind      string           `gorm:"type:varchar(32);default:'user_asserted'" json:"source_kind"`
	SourceSessionID string           `gorm:"type:varchar(36);default:''" json:"source_session_id"`
	SourceMessageID *int64           `gorm:"type:bigint" json:"source_message_id"`
	ImportanceScore float64          `gorm:"default:50" json:"importance_score"` // 重要性评分 0-100
	AccessCount     int              `gorm:"default:0" json:"access_count"`      // 被召回次数
	LastAccessedAt  *time.Time       `gorm:"" json:"last_accessed_at"`           // 最近一次被召回时间
	Embedding       *pgvector.Vector `gorm:"type:vector" json:"-"`
	CreatedAt       time.Time        `gorm:"not null" json:"created_at"`
	UpdatedAt       time.Time        `gorm:"not null" json:"updated_at"`
}

func (UserMemory) TableName() string { return "user_memories" }

// UserProfile 用户画像，表名 user_profiles。一个用户一行。
type UserProfile struct {
	UserID      string         `gorm:"type:varchar(64);primaryKey" json:"user_id"`
	Role        string         `gorm:"type:text" json:"role"`
	Skills      datatypes.JSON `gorm:"type:jsonb" json:"skills"`
	Preferences datatypes.JSON `gorm:"type:jsonb" json:"preferences"`
	Background  string         `gorm:"type:text" json:"background"`
	UpdatedAt   time.Time      `gorm:"not null" json:"updated_at"`
}

func (UserProfile) TableName() string { return "user_profiles" }

// ---------- 工具 / 轨迹 / 用量 / 问答 ----------

// UserToolConfig 用户工具偏好，表名 user_tool_configs。
type UserToolConfig struct {
	UserID    string    `gorm:"type:varchar(64);primaryKey" json:"user_id"`
	Scope     string    `gorm:"type:varchar(16);primaryKey" json:"scope"`
	Target    string    `gorm:"type:varchar(100);primaryKey" json:"target"`
	Enabled   bool      `gorm:"default:true" json:"enabled"`
	UpdatedAt time.Time `gorm:"not null" json:"updated_at"`
}

func (UserToolConfig) TableName() string { return "user_tool_configs" }

// AgentTrace 问答轨迹，表名 agent_traces。
type AgentTrace struct {
	ID                 int64          `gorm:"primaryKey;autoIncrement" json:"id"`
	RunID              string         `gorm:"type:varchar(64);uniqueIndex" json:"run_id"`
	UserID             string         `gorm:"type:varchar(64);index" json:"user_id"`
	SessionID          string         `gorm:"type:varchar(36);index" json:"session_id"`
	Question           string         `gorm:"type:text;default:''" json:"question"`
	Answer             string         `gorm:"type:text;default:''" json:"answer"`
	Steps              datatypes.JSON `gorm:"type:json;default:'[]'" json:"steps"`
	Tools              datatypes.JSON `gorm:"type:json;default:'[]'" json:"tools"`
	Status             string         `gorm:"type:varchar(16);default:'ok'" json:"status"`
	StepsCount         int            `gorm:"default:0" json:"steps_count"`
	TokensIn           int            `gorm:"default:0" json:"tokens_in"`
	TokensOut          int            `gorm:"default:0" json:"tokens_out"`
	CostUSD            float64        `gorm:"type:double precision;default:0" json:"cost_usd"`
	DurationMs         int            `gorm:"default:0" json:"duration_ms"`
	KnowledgeCitations datatypes.JSON `gorm:"type:json;default:'[]'" json:"knowledge_citations"`
	CreatedAt          time.Time      `gorm:"not null" json:"created_at"`
}

func (AgentTrace) TableName() string { return "agent_traces" }

// UsageRow 用量台账，表名 assistant_usage。
type UsageRow struct {
	ID        int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	RunID     string    `gorm:"type:varchar(64);uniqueIndex" json:"run_id"`
	UserID    string    `gorm:"type:varchar(64);index" json:"user_id"`
	Question  string    `gorm:"type:text;default:''" json:"question"`
	Model     string    `gorm:"type:varchar(64);default:''" json:"model"`
	TokensIn  int       `gorm:"default:0" json:"tokens_in"`
	TokensOut int       `gorm:"default:0" json:"tokens_out"`
	CostUSD   float64   `gorm:"type:double precision;default:0" json:"cost_usd"`
	Steps     int       `gorm:"default:0" json:"steps"`
	Agent     string    `gorm:"type:varchar(32);default:'assistant'" json:"agent"`
	CreatedAt time.Time `gorm:"not null" json:"created_at"`
}

func (UsageRow) TableName() string { return "assistant_usage" }

// QuestionRun 结构化提问运行记录，表名 question_runs。
type QuestionRun struct {
	RunID         string    `gorm:"type:varchar(64);primaryKey" json:"run_id"`
	SessionID     string    `gorm:"type:varchar(64);index" json:"session_id"`
	QuestionID    string    `gorm:"type:varchar(64);uniqueIndex" json:"question_id"`
	ToolCallID    string    `gorm:"type:varchar(128)" json:"tool_call_id"`
	Status        string    `gorm:"type:varchar(24);index" json:"status"`
	QuestionJSON  string    `gorm:"type:text" json:"question_json"`
	MessagesJSON  string    `gorm:"type:text" json:"messages_json"`
	AnswerJSON    string    `gorm:"type:text;default:''" json:"answer_json"`
	Turns         int       `gorm:"default:0" json:"turns"`
	QuestionCount int       `gorm:"default:0" json:"question_count"`
	ExpiresAt     time.Time `gorm:"index" json:"expires_at"`
	CreatedAt     time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt     time.Time `gorm:"not null" json:"updated_at"`
}

func (QuestionRun) TableName() string { return "question_runs" }

// AuthSession 登录会话，表名 auth_sessions。
// 只保存令牌的 SHA-256 哈希，数据库内容泄露也无法反推出可用令牌。
type AuthSession struct {
	TokenHash string    `gorm:"type:varchar(64);primaryKey" json:"-"`
	UserID    string    `gorm:"type:varchar(36);index;not null" json:"user_id"`
	CreatedAt time.Time `gorm:"not null" json:"created_at"`
	ExpiresAt time.Time `gorm:"not null;index" json:"expires_at"`
}

func (AuthSession) TableName() string { return "auth_sessions" }

// UserLLMKey 用户自带的 OpenAI 兼容模型端点配置（BYOK）。
// APIKey 只存密文（见 services.encryptLLMKey），数据库内容泄露也无法还原明文。
type UserLLMKey struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       string    `gorm:"type:varchar(64);index;not null" json:"user_id"`
	Name         string    `gorm:"type:varchar(64);not null" json:"name"`
	BaseURL      string    `gorm:"type:varchar(512);not null" json:"base_url"`
	Model        string    `gorm:"type:varchar(128);default:''" json:"model"`
	APIKeyCipher string    `gorm:"type:text" json:"-"`
	KeyLast4     string    `gorm:"type:varchar(8);default:''" json:"key_last4"`
	CreatedAt    time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt    time.Time `gorm:"not null" json:"updated_at"`
}

func (UserLLMKey) TableName() string { return "user_llm_keys" }

// ModelProvider 用户级模型供应商配置（对齐 Trae/ZCode 的 Provider 概念）。
// 一个供应商 = 协议 + BaseURL + API Key，可挂多个模型条目。
// APIKey 只存密文（复用 services.EncryptLLMKey），数据库泄露也无法还原明文。
type ModelProvider struct {
	ID           int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	UserID       string    `gorm:"type:varchar(64);index;not null" json:"user_id"`
	Name         string    `gorm:"type:varchar(64);not null" json:"name"`
	Protocol     string    `gorm:"type:varchar(32);not null;default:'openai'" json:"protocol"` // openai | anthropic | gemini
	BaseURL      string    `gorm:"type:varchar(512);not null" json:"base_url"`
	APIKeyCipher string    `gorm:"type:text" json:"-"`
	KeyLast4     string    `gorm:"type:varchar(8);default:''" json:"key_last4"`
	Enabled      bool      `gorm:"not null;default:true" json:"enabled"`
	CreatedAt    time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt    time.Time `gorm:"not null" json:"updated_at"`
}

func (ModelProvider) TableName() string { return "model_providers" }

// ModelConfig 供应商下的模型条目（对齐 Trae 的自定义模型 / ZCode 的模型管理）。
// ModelID 是服务商侧的真实模型 ID；DisplayName 是用户可见名称。
type ModelConfig struct {
	ID            int64     `gorm:"primaryKey;autoIncrement" json:"id"`
	ProviderID    int64     `gorm:"index;not null" json:"provider_id"`
	UserID        string    `gorm:"type:varchar(64);index;not null" json:"user_id"` // 冗余存储，避免逐条 join 校验归属
	ModelID       string    `gorm:"type:varchar(128);not null" json:"model_id"`
	DisplayName   string    `gorm:"type:varchar(64);not null" json:"display_name"`
	MaxContext    int       `gorm:"not null;default:128000" json:"max_context"` // 上下文窗口（tokens）
	MaxOutput     int       `gorm:"not null;default:4096" json:"max_output"`    // 最大输出 tokens
	SupportsImage bool      `gorm:"not null;default:false" json:"supports_image"`
	Temperature   float64   `gorm:"not null;default:0.7" json:"temperature"`
	Enabled       bool      `gorm:"not null;default:true" json:"enabled"`
	SortOrder     int       `gorm:"not null;default:0" json:"sort_order"`
	CreatedAt     time.Time `gorm:"not null" json:"created_at"`
	UpdatedAt     time.Time `gorm:"not null" json:"updated_at"`
}

func (ModelConfig) TableName() string { return "model_configs" }
