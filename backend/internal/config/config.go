package config

import (
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Settings 应用配置结构
type Settings struct {
	// 应用配置
	AppName     string
	AppEnv      string
	Debug       bool
	APIV1Prefix string
	Port        string
	DatabaseURL string
	// 登录会话有效期（小时），过期后需重新登录
	SessionTTLHours int

	// 邮件发送（注册邮箱验证码，走 Resend）。
	// 密钥与代理不写入配置文件，部署侧用环境变量注入；
	// 注册默认要求验证码，开发环境可显式关闭。
	EmailVerificationRequired bool
	EmailResendAPIKey         string
	EmailFrom                 string
	EmailHTTPProxy            string

	// 大模型配置
	LLMProvider           string
	LLMModel              string
	LLMAPIKey             string
	LLMBaseURL            string
	LLMTemperature        float64
	LLMTimeout            float64
	LLMStreamTotalTimeout float64
	LLMMaxRetries         int

	// Embedding 配置
	EmbeddingProvider         string
	EmbeddingBatchSize        int
	EmbeddingBaseURL          string
	EmbeddingAPIKey           string
	EmbeddingModel            string
	EmbeddingDimensions       int
	EmbeddingTimeout          float64
	MemoryTopK                int
	MemoryRecallMinSimilarity float64
	MemoryDedupeSimilarity    float64

	// 记忆重要性评分配置
	MemoryImportanceThreshold int  // 持久化阈值 (0-100)，低于此分数的记忆不保存
	EnableRuleBasedFiltering  bool // 启用规则快速筛选，过滤明显不重要的内容
	MinMemoryCandidateLength  int  // 候选记忆的最小长度（字符数）
	MaxMemoriesPerSession     int  // 每次会话最多保存的记忆数量

	// 用量与配额
	UsageDailyTokenLimit int // 每用户每日 token 上限，0 表示不限

	// 安全
	AppSecret string // 主密钥：BYOK API Key 加密等用途，生产环境必须设置

	// 知识库 RAG 配置
	KnowledgeEnabled            bool
	KnowledgeTopK               int
	KnowledgeCandidateK         int
	KnowledgeHybridEnabled      bool
	KnowledgeKeywordCandidateK  int
	KnowledgeKeywordMinCoverage float64
	KnowledgeVisionModel        string
	KnowledgeGraphEnabled       bool
	KnowledgeGraphCandidateK    int
	KnowledgeGraphMinCoverage   float64
	KnowledgeGraphLLMEnabled    bool
	KnowledgeGraphBatchChars    int
	KnowledgeRRFK               int
	KnowledgeRerankEnabled      bool
	KnowledgeRerankCandidateK   int
	RerankBaseURL               string
	RerankAPIKey                string
	RerankModel                 string
	RerankTimeout               float64
	KnowledgeMinSimilarity      float64

	// 分层召回、精排与最终上下文选择。
	KnowledgeVectorRecallMinSim       float64
	KnowledgeVectorRecallThresholdOn  bool
	KnowledgeRerankMinScore           float64
	KnowledgeFinalTokenBudget         int
	KnowledgePerDocumentChunkCap      int
	KnowledgeAdaptiveRetrievalEnabled bool
	// 父子检索：小块负责召回，命中后按文档大小扩展为整篇、章节或前后窗口再交给模型。
	KnowledgeParentChildEnabled    bool
	KnowledgeParentFullDocChars    int
	KnowledgeParentSectionChars    int
	KnowledgeParentWindowNeighbors int
	KnowledgeParentMergeRatio      float64
	KnowledgeContextTokenBudget    int

	KnowledgeChunkSize         int
	KnowledgeChunkOverlap      int
	KnowledgeMinChunkChars     int
	KnowledgeMaxUploadMB       int
	KnowledgeLegacyOwnerUserID string

	// CORS 配置
	CORSOrigins []string

	// 博查搜索 MCP 配置
	BochaAPIKey     string
	BochaMCPURL     string
	BochaMCPTimeout float64
}

var settings *Settings

// LoadSettings 加载配置
func LoadSettings() *Settings {
	// 加载 .env 文件（如果存在）
	_ = godotenv.Load()

	provider := strings.ToLower(strings.TrimSpace(getEnv("EMBEDDING_PROVIDER", "openai_compatible")))
	baseURL, model, dimensions, timeout, batch := "", "", 1536, 20.0, 32
	if provider == "ollama" {
		baseURL, model, dimensions, timeout, batch = "http://127.0.0.1:11434/v1", "bge-m3", 1024, 120.0, 8
	}
	settings = &Settings{
		// 应用配置
		AppName:         getEnv("APP_NAME", "Assistant API"),
		AppEnv:          getEnv("APP_ENV", "development"),
		Debug:           getEnvBool("DEBUG", false),
		APIV1Prefix:     getEnv("API_V1_PREFIX", "/api/v1"),
		Port:            getEnv("PORT", "8000"),
		DatabaseURL:     getEnv("DATABASE_URL", "sqlite://./assistant.db"),
		SessionTTLHours: getEnvInt("SESSION_TTL_HOURS", 168),

		// 邮件发送配置
		EmailVerificationRequired: getEnvBool("EMAIL_VERIFICATION_REQUIRED", true),
		EmailResendAPIKey:         getEnv("EMAIL_RESEND_API_KEY", ""),
		EmailFrom:                 getEnv("EMAIL_FROM", ""),
		EmailHTTPProxy:            getEnv("EMAIL_HTTP_PROXY", ""),

		// 大模型配置
		LLMProvider:           getEnv("LLM_PROVIDER", "openai_compatible"),
		LLMModel:              getEnv("LLM_MODEL", ""),
		LLMAPIKey:             getEnv("LLM_API_KEY", ""),
		LLMBaseURL:            getEnv("LLM_BASE_URL", ""),
		LLMTemperature:        getEnvFloat("LLM_TEMPERATURE", 0.2),
		LLMTimeout:            getEnvFloat("LLM_TIMEOUT", 60.0),
		LLMStreamTotalTimeout: getEnvFloat("LLM_STREAM_TOTAL_TIMEOUT", 120.0),
		LLMMaxRetries:         getEnvInt("LLM_MAX_RETRIES", 1),

		// Embedding 配置
		EmbeddingProvider:         provider,
		EmbeddingBatchSize:        getEnvInt("EMBEDDING_BATCH_SIZE", batch),
		EmbeddingBaseURL:          getEnv("EMBEDDING_BASE_URL", baseURL),
		EmbeddingAPIKey:           getEnv("EMBEDDING_API_KEY", ""),
		EmbeddingModel:            getEnv("EMBEDDING_MODEL", model),
		EmbeddingDimensions:       getEnvInt("EMBEDDING_DIMENSIONS", dimensions),
		EmbeddingTimeout:          getEnvFloat("EMBEDDING_TIMEOUT", timeout),
		MemoryTopK:                getEnvInt("MEMORY_TOP_K", 5),
		MemoryRecallMinSimilarity: getEnvFloat("MEMORY_RECALL_MIN_SIMILARITY", 0.58),
		MemoryDedupeSimilarity:    getEnvFloat("MEMORY_DEDUPE_SIMILARITY", 0.92),

		// 记忆重要性评分配置
		MemoryImportanceThreshold: getEnvInt("MEMORY_IMPORTANCE_THRESHOLD", 60),
		EnableRuleBasedFiltering:  getEnvBool("ENABLE_RULE_BASED_FILTERING", true),
		MinMemoryCandidateLength:  getEnvInt("MIN_MEMORY_CANDIDATE_LENGTH", 10),
		MaxMemoriesPerSession:     getEnvInt("MAX_MEMORIES_PER_SESSION", 5),

		// 知识库 RAG 配置
		UsageDailyTokenLimit:        getEnvInt("USAGE_DAILY_TOKEN_LIMIT", 0),
		AppSecret:                   getEnv("APP_SECRET", ""),
		KnowledgeEnabled:            getEnvBool("KNOWLEDGE_ENABLED", true),
		KnowledgeTopK:               getEnvInt("KNOWLEDGE_TOP_K", 8),
		KnowledgeCandidateK:         getEnvInt("KNOWLEDGE_CANDIDATE_K", 30),
		KnowledgeHybridEnabled:      getEnvBool("KNOWLEDGE_HYBRID_ENABLED", true),
		KnowledgeKeywordCandidateK:  getEnvInt("KNOWLEDGE_KEYWORD_CANDIDATE_K", 30),
		KnowledgeKeywordMinCoverage: getEnvFloat("KNOWLEDGE_KEYWORD_MIN_COVERAGE", 0.25),
		KnowledgeVisionModel:        getEnv("KNOWLEDGE_VISION_MODEL", ""),
		KnowledgeGraphEnabled:       getEnvBool("KNOWLEDGE_GRAPH_ENABLED", false),
		KnowledgeGraphCandidateK:    getEnvInt("KNOWLEDGE_GRAPH_CANDIDATE_K", 30),
		KnowledgeGraphMinCoverage:   getEnvFloat("KNOWLEDGE_GRAPH_MIN_COVERAGE", 0.25),
		KnowledgeGraphLLMEnabled:    getEnvBool("KNOWLEDGE_GRAPH_LLM_ENABLED", false),
		KnowledgeGraphBatchChars:    getEnvInt("KNOWLEDGE_GRAPH_BATCH_CHARS", 12000),
		KnowledgeRRFK:               getEnvInt("KNOWLEDGE_RRF_K", 60),
		KnowledgeRerankEnabled:      getEnvBool("KNOWLEDGE_RERANK_ENABLED", true),
		KnowledgeRerankCandidateK:   getEnvInt("KNOWLEDGE_RERANK_CANDIDATE_K", 30),
		RerankBaseURL:               getEnv("RERANK_BASE_URL", ""),
		RerankAPIKey:                getEnv("RERANK_API_KEY", ""),
		RerankModel:                 getEnv("RERANK_MODEL", "BAAI/bge-reranker-v2-m3"),
		RerankTimeout:               getEnvFloat("RERANK_TIMEOUT", 20.0),
		KnowledgeMinSimilarity:      getEnvFloat("KNOWLEDGE_MIN_SIMILARITY", 0.60),

		KnowledgeVectorRecallMinSim:       getEnvFloat("KNOWLEDGE_VECTOR_RECALL_MIN_SIMILARITY", 0.20),
		KnowledgeVectorRecallThresholdOn:  getEnvBool("KNOWLEDGE_VECTOR_RECALL_THRESHOLD_ENABLED", false),
		KnowledgeRerankMinScore:           getEnvFloat("KNOWLEDGE_RERANK_MIN_SCORE", 0.0),
		KnowledgeFinalTokenBudget:         getEnvInt("KNOWLEDGE_FINAL_TOKEN_BUDGET", 6000),
		KnowledgePerDocumentChunkCap:      getEnvInt("KNOWLEDGE_PER_DOCUMENT_CHUNK_CAP", 3),
		KnowledgeAdaptiveRetrievalEnabled: getEnvBool("KNOWLEDGE_ADAPTIVE_RETRIEVAL_ENABLED", true),
		KnowledgeParentChildEnabled:       getEnvBool("KNOWLEDGE_PARENT_CHILD_ENABLED", true),
		KnowledgeParentFullDocChars:       getEnvInt("KNOWLEDGE_PARENT_FULL_DOC_CHARS", 6000),
		KnowledgeParentSectionChars:       getEnvInt("KNOWLEDGE_PARENT_SECTION_CHARS", 3000),
		KnowledgeParentWindowNeighbors:    getEnvInt("KNOWLEDGE_PARENT_WINDOW_NEIGHBORS", 1),
		KnowledgeParentMergeRatio:         getEnvFloat("KNOWLEDGE_PARENT_MERGE_RATIO", 0.5),
		KnowledgeContextTokenBudget:       getEnvInt("KNOWLEDGE_CONTEXT_TOKEN_BUDGET", 12000),

		KnowledgeChunkSize:         getEnvInt("KNOWLEDGE_CHUNK_SIZE", 700),
		KnowledgeChunkOverlap:      getEnvInt("KNOWLEDGE_CHUNK_OVERLAP", 100),
		KnowledgeMinChunkChars:     getEnvInt("KNOWLEDGE_MIN_CHUNK_CHARS", 80),
		KnowledgeMaxUploadMB:       getEnvInt("KNOWLEDGE_MAX_UPLOAD_MB", 20),
		KnowledgeLegacyOwnerUserID: getEnv("KNOWLEDGE_LEGACY_OWNER_USER_ID", ""),

		// CORS 配置
		CORSOrigins: parseCORSOrigins(getEnv("CORS_ORIGINS", "http://localhost:5173,http://127.0.0.1:5173")),

		// 博查搜索 MCP 配置
		BochaAPIKey:     getEnv("BOCHA_API_KEY", ""),
		BochaMCPURL:     getEnv("BOCHA_MCP_URL", "https://mcp.bocha.cn/mcp"),
		BochaMCPTimeout: getEnvFloat("BOCHA_MCP_TIMEOUT", 20.0),
	}

	if settings.Debug {
		log.Println("Settings loaded in DEBUG mode")
	}

	return settings
}

// GetSettings 获取全局配置实例
func GetSettings() *Settings {
	if settings == nil {
		settings = LoadSettings()
	}
	return settings
}

// 辅助函数：获取环境变量（带默认值）
func getEnv(key, defaultValue string) string {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	return value
}

func getEnvInt(key string, defaultValue int) int {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	intValue, err := strconv.Atoi(value)
	if err != nil {
		log.Printf("Warning: invalid int value for %s, using default: %d", key, defaultValue)
		return defaultValue
	}
	return intValue
}

func getEnvFloat(key string, defaultValue float64) float64 {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	floatValue, err := strconv.ParseFloat(value, 64)
	if err != nil {
		log.Printf("Warning: invalid float value for %s, using default: %f", key, defaultValue)
		return defaultValue
	}
	return floatValue
}

func getEnvBool(key string, defaultValue bool) bool {
	value := os.Getenv(key)
	if value == "" {
		return defaultValue
	}
	boolValue, err := strconv.ParseBool(value)
	if err != nil {
		log.Printf("Warning: invalid bool value for %s, using default: %t", key, defaultValue)
		return defaultValue
	}
	return boolValue
}

func parseCORSOrigins(origins string) []string {
	parts := strings.Split(origins, ",")
	result := make([]string, 0, len(parts))
	for _, part := range parts {
		trimmed := strings.TrimSpace(part)
		if trimmed != "" {
			result = append(result, trimmed)
		}
	}
	return result
}

// String 返回配置摘要（隐藏敏感信息）
func (s *Settings) String() string {
	return fmt.Sprintf("Settings{AppName: %s, AppEnv: %s, Debug: %t, DatabaseURL: %s}",
		s.AppName, s.AppEnv, s.Debug, maskDatabaseURL(s.DatabaseURL))
}

func maskDatabaseURL(url string) string {
	// 简单遮蔽密码部分
	if strings.Contains(url, "@") {
		parts := strings.Split(url, "@")
		if len(parts) == 2 {
			return "***@" + parts[1]
		}
	}
	return url
}
