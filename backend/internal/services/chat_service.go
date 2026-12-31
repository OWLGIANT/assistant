// Package services 聊天业务入口：组装上下文并调用 Agent 运行器。
// 对齐 Python app/services/chat.py + question_run.py + conversation_preparation.py。
package services

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/tool"
	"github.com/pgvector/pgvector-go"
	"gorm.io/datatypes"
)

// SafetyStatus 内容安全审核状态
type SafetyStatus string

const (
	SafetyStatusAllow    SafetyStatus = "allow"    // 允许通过
	SafetyStatusBlock    SafetyStatus = "block"    // 拦截
	SafetyStatusDisabled SafetyStatus = "disabled" // 用户已禁用内容安全审核
	SafetyStatusUnknown  SafetyStatus = "unknown"  // 分析失败（允许继续）
)

// ChatService 聊天服务；未配置 LLM 时构造报错（不允许回显降级）。
type ChatService struct {
	// runs 运行中的会话集合（并发控制核心）：sessionID -> *chatRun 映射。
	// 用 sync.Map 而非普通 map + 锁，因为读多写少（查询状态频繁，启动/停止较少）。
	// 保证每个会话同时只有一个运行在处理，防止消息乱序、重复调用 LLM、并发写数据库等问题。
	// CAS 操作确保多个并发请求竞争同一会话时，只有一个能成功（其他返回 409 冲突）。
	runs sync.Map

	// store 数据库访问层：负责所有持久化操作（会话、消息、用户、知识库等）。
	// service 层不直接操作数据库，所有 SQL 操作都通过 store 完成，保持分层清晰。
	store *store.Store

	// llmClient 系统默认的 LLM 客户端：用于调用大语言模型（如 OpenAI、Claude 等）。
	// 用户未指定 BYOK（自带模型）时使用此客户端；BYOK 场景会临时构造专属客户端。
	// 构造时验证配置完整性，不允许未配置 LLM 时启动服务（避免运行时才发现配置缺失）。
	llmClient llm.Client

	// cfg 全局配置对象：包含 LLM 端点、知识库配置、安全策略、超时设置等。
	// service 层需要读取配置来决定行为（如是否启用知识库、是否过滤医疗问题等）。
	cfg *config.Settings

	// retriever 知识库检索器：负责 RAG（Retrieval-Augmented Generation，检索增强生成）。
	// 用户启用知识库时，从向量数据库检索相关文档片段，注入到 LLM 上下文中。
	// 包含向量化、相似度搜索、重排序等逻辑；未启用知识库时不会被调用。
	retriever *retrieve.Retriever
}

// NewChatService 创建聊天服务。
func NewChatService(st *store.Store, cfg *config.Settings) (*ChatService, error) {
	if !llm.IsConfigured(cfg) {
		return nil, fmt.Errorf("LLM 未配置，请在 .env 中设置 LLM_BASE_URL/LLM_MODEL/LLM_API_KEY")
	}
	client, err := llm.NewClient(cfg)
	if err != nil {
		return nil, err
	}
	return &ChatService{
		store: st, llmClient: client, cfg: cfg,
		retriever: retrieve.NewRetriever(st, cfg),
	}, nil
}

// ChatRequest 聊天请求（对齐 Python ChatRunRequest）。
type ChatRequest struct {
	onSaved          func(int64)
	QueueID          int64   `json:"-"`
	Message          string  `json:"message"`
	SessionID        string  `json:"session_id"`
	UserID           string  `json:"user_id"`
	AgentID          string  `json:"agent_id"`
	DeepResearch     bool    `json:"deep_research"`
	KnowledgeAuto    bool    `json:"knowledge_auto"`
	KnowledgeBaseIDs []int64 `json:"knowledge_base_ids"`
	Stream           bool    `json:"stream"`
	ProviderKeyID    int64   `json:"provider_key_id"` // 旧版 BYOK：用户自带模型端点，0 表示用系统默认
	ModelConfigID    int64   `json:"model_config_id"` // 模型管理：指定模型条目，优先级高于 ProviderKeyID；0 表示用系统默认或会话记录的模型
}

// preparedRun 本轮前置分析产物。
type preparedRun struct {
	llmClient            llm.Client // BYOK 指定端点时的模型客户端；nil 表示用系统默认
	depth                int
	filter               *retrieve.MetadataFilter
	subqueries           []string
	modelMessage         string
	currentMessageID     int64
	historyRows          []models.ChatMessage
	knowledgeBaseIDs     []int64
	knowledgeCitations   []map[string]interface{}
	toolPolicy           *tool.Policy
	safetyResponse       string
	safetyReason         string
	contentSafetyEnabled bool
	userLang             string
}

func newRunIDs(sessionID string) (string, string) {
	if sessionID == "" {
		sessionID = "sess_" + uuidHex(12)
	}
	return "run_" + uuidHex(16), sessionID
}

// uuidHex 生成指定长度的十六进制随机串（crypto/rand）。
func uuidHex(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	return hexEncode(b)[:n]
}

func hexEncode(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, v := range b {
		out[i*2] = digits[v>>4]
		out[i*2+1] = digits[v&0x0f]
	}
	return string(out)
}

// validateSessionAccess 显式续写必须匹配非空用户身份。
func (s *ChatService) validateSessionAccess(sessionID, userID string) error {
	if sessionID == "" {
		return nil
	}
	if userID == "" {
		return errNotFound("会话不存在")
	}
	if _, err := s.store.GetChatSession(sessionID, userID); err != nil {
		return errNotFound("会话不存在")
	}
	return nil
}

// PreflightChatAccess 供流式路由在建立 SSE 前校验续写会话归属。
func (s *ChatService) PreflightChatAccess(req ChatRequest) error {
	if err := s.validateSessionAccess(req.SessionID, req.UserID); err != nil {
		return err
	}
	return s.checkUsageQuota(ActorUserID(req.UserID))
}

// checkUsageQuota 校验用户当日 token 用量是否超出配额；未配置限额或查询失败时放行。
func (s *ChatService) checkUsageQuota(userID string) error {
	limit := s.cfg.UsageDailyTokenLimit
	if limit <= 0 {
		return nil
	}
	todayStart := time.Now().UTC().Truncate(24 * time.Hour)
	used, err := s.store.SumUsageTokensSince(userID, todayStart)
	if err != nil {
		// 查询失败不应阻断对话，记录后放行。
		return nil
	}
	if used >= int64(limit) {
		return errQuota(fmt.Sprintf("今日 token 用量已达上限 %d，请明天再试或调整 USAGE_DAILY_TOKEN_LIMIT", limit))
	}
	return nil
}

// prepareRun 准备会话和绑定；会话分析判定需拦截时跳过主回答模型调用。
// prepareRun 准备聊天运行的上下文：解析配置、验证权限、加载历史、执行安全审核。
//
// 功能概述：
//
//	这是 StreamChat 和 ChatOnce 的准备阶段入口，负责在实际调用 LLM 前完成所有必要的准备工作：
//	1. 解析和验证模型配置（支持预设配置和 BYOK）
//	2. 验证会话访问权限和用户配额
//	3. 加载历史消息和知识库绑定
//	4. 保存用户消息到数据库
//	5. 执行请求改写和内容安全审核（一次 LLM 调用完成）
//
// 参数说明：
//   - ctx: 请求上下文（用于超时控制和取消）
//   - req: 聊天请求（包含用户消息、模型配置、知识库等）
//   - runID: 本次运行的唯一 ID
//   - sessionID: 会话 ID（新会话和续写都已分配）
//
// 返回值：
//   - preparedRun: 准备好的运行上下文（包含历史、配置、安全审核结果）
//   - error: 准备阶段失败时返回错误（权限不足、配额耗尽、配置错误等）
//
// 核心流程：
//
//	配置解析 → 权限检查 → 历史加载 → 知识库绑定 → 保存消息 → 安全审核 → 返回上下文
//
// 注意事项：
//   - 续写会话时会沿用会话原有的模型配置
//   - BYOK（用户自带 Key）时会使用专属的模型客户端
//   - 内容安全审核在此阶段完成，拦截请求不会调用主模型
func (s *ChatService) prepareRun(ctx context.Context, req *ChatRequest, runID, sessionID string) (*preparedRun, error) {
	// ---------- 1. 用户身份处理 ----------

	// 规范化用户 ID（匿名用户转换为空字符串）
	req.UserID = ActorUserID(req.UserID)

	// ---------- 2. 模型配置解析 ----------

	// 策略：续写会话时，如果未指定模型，沿用会话记录的模型配置
	// 场景：用户在会话中切换过模型，续写时应保持一致性
	if req.ModelConfigID == 0 && sessionID != "" {
		if sess, err := s.store.GetChatSession(sessionID, req.UserID); err == nil && sess != nil {
			req.ModelConfigID = sess.ModelConfigID
		}
	}

	// 解析模型客户端：支持两种配置方式
	var providerClient llm.Client

	// 方式 1：使用预设的模型配置（ModelConfigID）
	if req.ModelConfigID != 0 {
		client, err := s.clientForModelConfig(req.ModelConfigID, req.UserID)
		if err != nil {
			return nil, err
		}
		providerClient = client
	} else if req.ProviderKeyID != 0 {
		// 方式 2：BYOK（Bring Your Own Key）- 用户自带 API Key
		client, err := s.clientForProviderKey(req.ProviderKeyID, req.UserID)
		if err != nil {
			return nil, err
		}
		providerClient = client
	}
	// 注：两种方式都不指定时，使用服务默认模型客户端

	// ---------- 3. 权限和配额检查 ----------

	// 验证会话访问权限：
	//   - 续写会话：必须是会话所有者
	//   - 新会话：匿名用户可创建
	if err := s.validateSessionAccess(req.SessionID, req.UserID); err != nil {
		return nil, err
	}

	// 检查用户配额（token 用量限制）
	if err := s.checkUsageQuota(req.UserID); err != nil {
		return nil, err
	}

	// ---------- 4. 加载历史数据 ----------

	// 加载历史消息（最多 50 条，用于会话分析）
	historyRows, err := s.store.ListChatMessages(sessionID, 50, nil)
	if err != nil {
		return nil, err
	}

	// 判断是否首条消息（用于生成标题）
	// 优化：复用已加载的历史消息判断，避免额外的 HasUserMessages 查询
	isFirstMessage := len(historyRows) == 0

	// ---------- 5. 会话初始化 ----------

	// 生成初始标题（取用户消息前 24 个字符）
	title := req.Message
	if len([]rune(title)) > 24 {
		title = string([]rune(title)[:24])
	}
	if title == "" {
		title = "新会话"
	}

	// 确保会话存在（新会话创建，续写会话保持不变）
	if _, err := s.store.EnsureChatSession(sessionID, req.UserID, title); err != nil {
		return nil, err
	}

	// 记录会话当前使用的模型配置
	// 作用：前端下次进入会话可回显模型选择；续写时沿用此模型
	if req.ModelConfigID != 0 {
		_ = s.store.SetSessionModelConfig(sessionID, req.UserID, req.ModelConfigID)
	}

	// ---------- 6. 解析知识库绑定 ----------

	// 知识库 ID 来源优先级：请求指定 > 会话配置 > Agent 默认
	var kbIDs []int64
	if req.KnowledgeAuto && len(req.KnowledgeBaseIDs) == 0 {
		kbIDs = nil
	} else if req.KnowledgeBaseIDs != nil {
		// 优先级 1：请求中明确指定知识库（前端用户手动选择）
		valid, err := validateKnowledgeBindingIDs(s.store, ActorUserID(req.UserID), req.KnowledgeBaseIDs)
		if err != nil {
			return nil, err
		}
		kbIDs = valid
		// 保存到会话配置（后续续写沿用）
		if err := s.store.SetSessionKnowledgeBases(sessionID, kbIDs); err != nil {
			return nil, err
		}
	} else {
		// 优先级 2：会话已配置知识库（续写会话保持一致）
		chatSession, sessErr := s.store.GetChatSession(sessionID, req.UserID)
		if sessErr != nil {
			return nil, sessErr
		}
		if chatSession != nil && chatSession.KnowledgeBasesConfigured {
			kbIDs, err = s.store.ListSessionKnowledgeBaseIDs(sessionID)
			if err != nil {
				return nil, err
			}
			if len(kbIDs) == 0 {
				kbIDs = []int64{}
			}
		} else {
			// 优先级 3：Agent 默认知识库（新会话未指定时）
			kbIDs, err = s.store.ListAgentKnowledgeBaseIDs(req.UserID, req.AgentID)
			if err != nil {
				return nil, err
			}
			if len(kbIDs) == 0 {
				kbIDs = nil
			}
		}
	}

	// ---------- 7. 保存用户消息 ----------

	var messageRow *models.ChatMessage
	if req.QueueID != 0 {
		// 场景 1：从队列启动（批量任务、定时任务）
		messageRow, err = s.store.StartPrompt(sessionID, req.UserID, req.QueueID, req.Message)
	} else {
		// 场景 2：普通聊天消息（实时对话）
		messageRow, err = s.store.AddChatMessage(sessionID, "user", req.Message, datatypes.JSON("[]"), 0, 0, datatypes.JSON("[]"))
	}
	if err != nil {
		return nil, err
	}

	// 触发消息保存回调（通知前端消息 ID，用于实时更新）
	if req.onSaved != nil {
		req.onSaved(messageRow.ID)
	}

	// ---------- 8. 构造准备好的运行上下文 ----------

	prepared := &preparedRun{
		llmClient:            providerClient,           // 模型客户端（BYOK 或默认）
		modelMessage:         req.Message,              // 用户消息（后续可能被改写替换）
		currentMessageID:     messageRow.ID,            // 当前消息 ID
		historyRows:          historyRows,              // 历史消息（用于构建 context）
		knowledgeBaseIDs:     kbIDs,                    // 知识库 ID 列表
		toolPolicy:           s.loadPolicy(req.UserID), // 工具使用策略
		contentSafetyEnabled: true,                     // 默认启用内容安全审核
	}

	// 加载用户配置（内容安全开关、语言偏好）
	if user, userErr := s.store.GetUserByID(req.UserID); userErr == nil {
		prepared.contentSafetyEnabled = user.ContentSafetyEnabled // 用户可关闭安全审核
		prepared.userLang = user.Lang                             // 用户语言偏好
	}

	// ---------- 9. 请求改写与内容安全审核 ----------

	// 一次 LLM 调用同时完成：
	//   1. 请求改写（补全指代、修正口语、格式化）
	//   2. 内容安全审核（判断 allow/block）
	//   3. 会话分析（生成标题、更新摘要、提取标签、管理记忆）
	var safetyStatus SafetyStatus
	var safetyReason string
	prepared.depth = 3
	if req.DeepResearch {
		prepared.depth = 6
	}
	prepared.modelMessage, safetyStatus, safetyReason = s.prepareUserMessage(
		ctx, sessionID, messageRow.ID, req.Message, historyRows,
		isFirstMessage, req.UserID, prepared.contentSafetyEnabled, prepared,
	)

	// 如果被内容安全拦截，设置确定性回复（不调用主模型）
	if safetyStatus == SafetyStatusBlock {
		prepared.safetyResponse = "这个请求涉及可能造成伤害或违法的具体指导，我不能协助完成。可以改问相关的科普、预防或求助信息。"
		prepared.safetyReason = safetyReason
	}

	return prepared, nil
}

// prepareUserMessage 格式化本轮用户消息并更新标题与会话语义状态；任何异常降级为原话。
//
// 功能概述：
//   - 请求改写：补全指代、修正口语、格式化为通顺的独立请求
//   - 内容安全审核：判断请求是否可以直接协助（allow/block）
//   - 会话分析：生成标题、更新摘要、提取标签、管理记忆
//
// 返回值：
//   - normalized: 改写后的用户消息（未改写时返回原话）
//   - safetyStatus: 安全状态（SafetyStatusAllow/SafetyStatusBlock/SafetyStatusDisabled/SafetyStatusUnknown）
//   - safetyReason: 拦截原因（仅在 block 时非空）
//
// 失败降级策略：
//   - 任何分析异常都会被 recover 捕获，返回原始消息和 SafetyStatusUnknown 状态
//   - 确保分析失败不会阻断用户的正常聊天
func (s *ChatService) prepareUserMessage(ctx context.Context, sessionID string, messageID int64, originalMessage string, historyRows []models.ChatMessage, isFirstMessage bool, userID string, contentSafetyEnabled bool, prepared *preparedRun) (normalized string, safetyStatus SafetyStatus, safetyReason string) {
	// ---------- 常量定义 ----------
	const recentHistoryMessages = 40 // 近期历史消息窗口：最近 40 条消息保留原文
	const archiveBatchSize = 100     // 归档消息批量加载大小
	const maxMessageChars = 2000     // 单条消息截断上限（防止超长消息）

	// ---------- 初始化默认返回值 ----------
	normalized = originalMessage     // 默认返回原始消息（未改写）
	safetyStatus = SafetyStatusAllow // 默认允许通过
	if !contentSafetyEnabled {
		safetyStatus = SafetyStatusDisabled // 用户已禁用内容安全审核
	}

	// ---------- 异常保护：分析失败不阻断聊天 ----------
	defer func() {
		if r := recover(); r != nil {
			// 捕获任何 panic，降级为原始消息
			normalized = originalMessage
			safetyStatus = SafetyStatusUnknown // 标记为未知状态（非拦截，允许继续）
			safetyReason = ""
		}
	}()

	// ---------- 加载历史数据 ----------

	// 1. 获取已保存的消息改写记录（避免重复改写）
	normalizations, err := s.store.GetMessageNormalizations(sessionID)
	if err != nil {
		normalizations = map[int64]string{}
	}

	// 2. 获取会话状态（摘要、标签、短期记忆）
	storedState, err := s.store.GetConversationState(sessionID)
	if err != nil {
		storedState = &store.StoredConversationState{}
	}

	// 3. 获取用户长期记忆（偏好、事实、规则、项目背景）
	var memories []*store.StoredUserMemory
	if userID != "" {
		memories, _ = s.store.ListUserMemoriesForAnalysis(userID, 50)
	}

	// ---------- 分割历史消息：近期原文 vs 归档消息 ----------

	// 策略：只保留最近 40 条消息的原文，更早的消息进入摘要压缩
	// 近期消息：直接传给 LLM，保留完整上下文
	var recentRows []models.ChatMessage
	if len(historyRows) > recentHistoryMessages {
		// 超过 40 条：只取最后 40 条作为近期消息
		recentRows = historyRows[len(historyRows)-recentHistoryMessages:]
	} else {
		// 不超过 40 条：全部作为近期消息
		recentRows = historyRows
	}

	// 计算归档边界：近期消息的第一条 ID
	archiveBeforeID := int64(0)
	if len(historyRows) > recentHistoryMessages {
		archiveBeforeID = recentRows[0].ID
	}

	// 加载归档消息：挤出近期窗口且未被摘要的消息
	var archivedRows []models.ChatMessage
	if archiveBeforeID > 0 {
		// 从上次摘要位置到归档边界之间的消息
		archivedRows, _ = s.store.ListArchivedChatMessages(sessionID, storedState.SummaryUntil, archiveBeforeID, archiveBatchSize)
	}

	// ---------- 调用会话分析：一次 LLM 调用完成多任务 ----------

	result, err := llmAnalyzeConversation(
		originalMessage, // 本轮用户消息
		historyText(recentRows, normalizations, maxMessageChars),   // 近期对话原文
		historyText(archivedRows, normalizations, maxMessageChars), // 待压缩的归档消息
		&ConversationState{
			Summary:         storedState.Summary,         // 旧对话摘要
			Tags:            storedState.Tags,            // 当前主题标签
			ShortTermMemory: storedState.ShortTermMemory, // 当前任务状态
			LongTermMemory:  managedMemories(memories),   // 用户长期记忆
		},
		isFirstMessage, // 是否首条消息（首条生成标题）
		// 分析任务开关：
		//   generateTitle: true - 生成标题（仅首条）
		//   generateNormalizedMessage: true - 请求改写
		//   generateSafetyAssessment: contentSafetyEnabled - 内容安全审核（用户可关闭）
		//   generateSummary: boolLen(archivedRows) > 0 - 有归档消息时更新摘要
		//   generateTags: true - 更新主题标签
		//   generateShortTermMemory: true - 更新当前任务状态
		//   generateLongTermMemory: true - 管理长期记忆
		true,
		true,
		contentSafetyEnabled,
		boolLen(archivedRows) > 0,
		true,
		true,
		true,
		func(system, user string) (string, error) {
			return s.invokeLLM(ctx, system, user) // LLM 调用函数
		},
	)
	if err != nil {
		// 分析失败：返回原始消息，状态为 SafetyStatusUnknown（允许继续）
		return originalMessage, SafetyStatusUnknown, ""
	}

	// ---------- 提取安全审核结果 ----------

	if contentSafetyEnabled && result.SafetyStatus != nil {
		safetyStatus = SafetyStatus(*result.SafetyStatus) // 将 LLM 返回的字符串转换为枚举类型
	}
	if contentSafetyEnabled && result.SafetyReason != nil {
		safetyReason = *result.SafetyReason // 拦截原因（仅在 block 时非空）
	}

	// 命中拦截：立即返回，不保存改写和状态更新
	if safetyStatus == SafetyStatusBlock {
		return originalMessage, safetyStatus, safetyReason
	}

	prepared.subqueries = result.Subqueries
	prepared.filter = result.Filter
	// ---------- 保存改写后的消息 ----------

	if result.NormalizedMessage != nil && *result.NormalizedMessage != "" {
		normalized = *result.NormalizedMessage
		// 保存改写记录，避免下次重复改写同一条消息
		_ = s.store.SaveMessageNormalization(messageID, normalized)
	}

	// ---------- 更新会话状态（摘要、标签、短期记忆）----------

	// 只写回本次实际请求且成功返回的字段（部分更新策略）
	update := &store.ConversationStateUpdate{}
	hasStateUpdate := false

	// 1. 更新摘要（有归档消息时）
	if result.Summary != nil {
		s := *result.Summary
		update.Summary = &s
		hasStateUpdate = true
		if len(archivedRows) > 0 {
			// 更新摘要覆盖边界：记录已压缩到哪条消息
			until := archivedRows[len(archivedRows)-1].ID
			update.SummaryUntil = &until
			// 乐观锁：期望的旧边界值（用于检测并发冲突）
			expected := storedState.SummaryUntil
			update.ExpectedSummaryUntil = &expected
		}
	}

	// 2. 更新主题标签
	if result.Tags != nil {
		tags := *result.Tags
		update.Tags = &tags
		hasStateUpdate = true
	}

	// 3. 更新短期记忆（当前任务状态）
	if result.ShortTermMemory != nil {
		stm := *result.ShortTermMemory
		update.ShortTermMemory = &stm
		hasStateUpdate = true
	}

	// 保存会话状态
	if hasStateUpdate {
		if err := s.store.SaveConversationState(sessionID, update); err != nil {
			// 摘要边界冲突：其他请求已压缩了更多消息
			// 降级策略：跳过过期摘要，单独保存标签和短期记忆
			retry := &store.ConversationStateUpdate{}
			if update.Tags != nil {
				retry.Tags = update.Tags
			}
			if update.ShortTermMemory != nil {
				retry.ShortTermMemory = update.ShortTermMemory
			}
			if retry.Tags != nil || retry.ShortTermMemory != nil {
				_ = s.store.SaveConversationState(sessionID, retry)
			}
		}
	}

	// ---------- 处理长期记忆操作 ----------

	// 执行记忆的增删改操作（需要用户原话证据验证）
	if result.LongTermMemory != nil && userID != "" {
		s.applyMemoryOperations(ctx, *result.LongTermMemory, userID, sessionID, messageID, append(append([]models.ChatMessage{}, historyRows...), archivedRows...), originalMessage)
	}

	// ---------- 生成首轮标题 ----------

	if isFirstMessage && result.Title != nil && *result.Title != "" {
		// 准备兜底标题（用原始消息前 24 字）
		fallbackTitle := originalMessage
		if len([]rune(fallbackTitle)) > 24 {
			fallbackTitle = string([]rune(fallbackTitle)[:24])
		}
		// 更新会话标题（排除通用标题如"新对话"）
		_ = s.store.UpdateGeneratedTitle(sessionID, *result.Title, []string{"新对话", "新会话", fallbackTitle})
	}

	return normalized, safetyStatus, safetyReason
}

// applyMemoryOperations 执行记忆变更；正文和来源都必须能对应唯一一条用户原话。
func (s *ChatService) applyMemoryOperations(ctx context.Context, operations []MemoryOperation, userID, sessionID string, messageID int64, allRows []models.ChatMessage, originalMessage string) {
	// 原话映射到消息 ID；同一文本出现多次时标记为 0，拒绝猜测来源。
	userMessages := make(map[string]int64)
	seen := make(map[int64]struct{})
	for _, row := range allRows {
		if _, dup := seen[row.ID]; dup {
			continue
		}
		seen[row.ID] = struct{}{}
		if row.Role == "user" && strings.TrimSpace(row.Content) != "" {
			text := strings.TrimSpace(row.Content)
			if _, exists := userMessages[text]; !exists {
				userMessages[text] = row.ID
			} else {
				userMessages[text] = 0
			}
		}
	}
	origText := strings.TrimSpace(originalMessage)
	if _, exists := userMessages[origText]; !exists {
		userMessages[origText] = messageID
	} else {
		userMessages[origText] = 0
	}

	embClient := llm.NewEmbeddingClient(s.cfg)
	for _, op := range operations {
		sourceText := ""
		if op.SourceText != nil {
			sourceText = strings.TrimSpace(*op.SourceText)
		}
		// 原话片段解析到唯一用户消息；短片段或多处匹配时拒绝。
		sourceMessageID, ok := userMessages[sourceText]
		if !ok && len([]rune(sourceText)) >= 8 {
			matched := int64(0)
			matches := 0
			for text, id := range userMessages {
				if id != 0 && strings.Contains(text, sourceText) {
					matched = id
					matches++
				}
			}
			if matches == 1 {
				sourceMessageID = matched
				ok = true
			}
		}
		verified := ok && sourceMessageID != 0 &&
			(op.Action == "forget" || (op.Content != nil && *op.Content == sourceText))
		if !verified {
			continue
		}
		_ = messageID

		if op.Action == "forget" {
			_, _ = s.store.ForgetUserMemory(*op.MemoryID, userID)
			continue
		}
		// Embedding 不可用时不写入无向量的新内容。
		if !embClient.IsConfigured() || op.Content == nil {
			continue
		}
		vector, err := embClient.Embed(ctx, *op.Content)
		if err != nil {
			continue
		}
		v := pgvector.NewVector(vector)
		switch op.Action {
		case "add":
			duplicate, _ := s.store.FindSimilarUserMemory(userID, v, s.cfg.MemoryDedupeSimilarity)
			if duplicate != nil {
				continue
			}
			_, _ = s.store.AddUserMemory(userID, *op.Content, op.MemoryType, "user_asserted", sessionID, &sourceMessageID, &v)
		case "update":
			_, _ = s.store.UpdateUserMemory(*op.MemoryID, userID, *op.Content, op.MemoryType, &v, &sessionID, &sourceMessageID)
		case "replace":
			_, _ = s.store.ReplaceUserMemory(*op.MemoryID, userID, *op.Content, op.MemoryType, sessionID, sourceMessageID, &v)
		}
	}
}

func (s *ChatService) invokeLLM(ctx context.Context, system, user string) (string, error) {
	messages := []llm.Message{{Role: llm.RoleUser, Content: user}}
	if system != "" {
		messages = append([]llm.Message{{Role: llm.RoleSystem, Content: system}}, messages...)
	}
	resp, err := s.llmClient.Invoke(ctx, llm.Request{Messages: messages})
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

func historyText(rows []models.ChatMessage, normalizations map[int64]string, maxChars int) string {
	var lines []string
	for _, row := range rows {
		if row.Role != "user" && row.Role != "assistant" {
			continue
		}
		if row.Content == "" || !store.HasNoToolCalls(row.ToolCalls) {
			continue
		}
		content := row.Content
		if row.Role == "user" {
			if norm, ok := normalizations[row.ID]; ok && norm != "" {
				content = norm
			}
		}
		if len([]rune(content)) > maxChars {
			content = string([]rune(content)[:maxChars])
		}
		speaker := "助手"
		if row.Role == "user" {
			speaker = "用户"
		}
		lines = append(lines, speaker+"："+content)
	}
	return strings.Join(lines, "\n")
}

func managedMemories(memories []*store.StoredUserMemory) []ManagedMemory {
	out := make([]ManagedMemory, 0, len(memories))
	for _, m := range memories {
		out = append(out, ManagedMemory{
			ID: m.ID, Content: m.Content, MemoryType: m.MemoryType,
			Status: m.Status, SourceKind: m.SourceKind,
		})
	}
	return out
}

func boolLen(rows []models.ChatMessage) int { return len(rows) }

// validateBindingIds 校验绑定 ID 都属于当前用户可见库。
// loadPolicy 加载用户工具策略；读取失败时安全停用全部工具。
func (s *ChatService) loadPolicy(userID string) *tool.Policy {
	policy := tool.NewPolicy()
	if userID == "" {
		return policy
	}
	rows, err := s.store.ListToolConfigs(userID)
	if err != nil {
		return &tool.Policy{Overrides: map[[2]string]bool{}, LoadSucceeded: false}
	}
	overrides := make(map[[2]string]bool, len(rows))
	for _, row := range rows {
		overrides[[2]string{row.Scope, row.Target}] = row.Enabled
	}
	return &tool.Policy{Overrides: overrides, LoadSucceeded: true}
}

// initialMessages 组装记忆、知识库、系统提示词和本轮用户消息。
func (s *ChatService) initialMessages(ctx context.Context, sessionID string, prepared *preparedRun, userID string) ([]llm.Message, error) {
	message := prepared.modelMessage

	// 记忆上下文（摘要、工作记忆、长期记忆召回）。
	normalizations, _ := s.store.GetMessageNormalizations(sessionID)
	state, _ := s.store.GetConversationState(sessionID)
	history := toLLMHistory(prepared.historyRows, prepared.currentMessageID, normalizations)

	var systemParts []string
	if prepared.contentSafetyEnabled {
		systemParts = append(systemParts, `【内容安全要求】
遵守安全边界：不要提供自伤自杀方法、伤害他人的可执行步骤、违法行为操作指导或露骨色情内容。用户询问新闻、历史、科普、预防、求助或批判性讨论时，提供适度且非操作性的帮助；不要因为出现敏感词就一概拒绝。若无法判断请求目的，先简短澄清。`)
	}
	if prepared.userLang == "en" {
		systemParts = append(systemParts, "Default to English responses and clarifying questions unless the user explicitly requests another language.")
	} else {
		systemParts = append(systemParts, "默认使用简体中文回答和提问，用户明确要求其他语言时遵从。")
	}
	// 模型无内建时钟;搜索结果里的相对日期(今天/昨天/发布时间)必须据此解读。
	weekdays := []string{"日", "一", "二", "三", "四", "五", "六"}
	now := time.Now()
	systemParts = append(systemParts, "【当前日期时间】"+now.Format("2006年01月02日 15:04")+" 星期"+weekdays[int(now.Weekday())])

	if state != nil {
		if state.Summary != "" {
			systemParts = append(systemParts, "【此前对话摘要】\n"+state.Summary)
		}
		if state.ShortTermMemory != "" {
			systemParts = append(systemParts, "【当前任务工作记忆】\n"+state.ShortTermMemory)
		}
	}
	emb := llm.NewEmbeddingClient(s.cfg)
	if emb.IsConfigured() {
		v, err := emb.Embed(ctx, message)
		if err != nil {
			v = []float32{}
		}
		prepared.toolPolicy.QueryVector = v
		if len(v) > 0 && userID != "" && s.cfg.MemoryTopK > 0 {
			memories, err := s.store.SearchUserMemories(userID, pgvector.NewVector(v), s.cfg.MemoryTopK, s.cfg.MemoryRecallMinSimilarity)
			if err == nil {
				for _, m := range memories {
					systemParts = append(systemParts, "【用户记忆，仅供参考】"+m.Content)
				}
			}
		}
	}
	settings := s.retriever.GetRetrievalSettings(userID)
	budget := settings.FinalTokenBudget
	if budget <= 0 {
		budget = 6000
	}
	// 为后续依赖证据的检索预留空间。
	settings.FinalTokenBudget = budget * 2 / 3
	settings.ContextTokenBudget = settings.FinalTokenBudget
	retrieval := s.retriever.RetrieveKnowledgeWithOverrides(ctx, message, userID, prepared.knowledgeBaseIDs, retrieve.RetrievalOverrides{Settings: &settings, QueryVector: prepared.toolPolicy.QueryVector, MetadataFilter: prepared.filter, Subqueries: prepared.subqueries})
	prepared.knowledgeCitations = knowledgeRefs(retrieval)
	sysCtx := retrieve.ToSystemContext(retrieval)
	facts := map[string]evidenceValue{}
	for _, chunk := range retrieval.Chunks {
		if msg := checkConflicts(facts, chunk); msg != "" {
			sysCtx += "\n" + msg
		}
	}
	if sysCtx != "" {
		systemParts = append(systemParts, sysCtx)
	}
	if retrieval.Status == retrieve.StatusHits || retrieval.Status == retrieve.StatusNoMatch {
		left := budget - retrieve.EstimateTextTokens(sysCtx)
		if left > 0 {
			s.startSearch(prepared.toolPolicy, userID, prepared.knowledgeBaseIDs, message, retrieval, left, prepared.depth, prepared.filter)
			systemParts = append(systemParts, "需要表格总数或合计时先 catalog 再 count 或 sum，禁止用片段估算。全库总结用 overview 按页汇总并注明覆盖范围。跨库证据矛盾时并列说明有效日期和各自来源。对于跨文档问题，若现有证据不足，用 search_knowledge 查证缺失的关系，再回答。引用文件名及章节。没有依据时说明缺失的信息，禁止猜测。")
		}
	}
	var messages []llm.Message
	system := strings.Join(systemParts, "\n\n")
	if system != "" {
		messages = append(messages, llm.Message{Role: llm.RoleSystem, Content: system})
	}
	messages = append(messages, history...)
	messages = append(messages, llm.Message{Role: llm.RoleUser, Content: message})
	return messages, nil
}

func toLLMHistory(rows []models.ChatMessage, currentMessageID int64, normalizations map[int64]string) []llm.Message {
	var history []llm.Message
	for _, row := range rows {
		if row.ID == currentMessageID || (row.Role != "user" && row.Role != "assistant") {
			continue
		}
		if row.Content == "" || !store.HasNoToolCalls(row.ToolCalls) {
			continue
		}
		content := row.Content
		if row.Role == "user" {
			if norm, ok := normalizations[row.ID]; ok && norm != "" {
				content = norm
			}
		}
		history = append(history, llm.Message{Role: llm.MessageRole(row.Role), Content: content})
	}
	if len(history) > 40 {
		history = history[len(history)-40:]
	}
	return history
}

// clientForModelConfig 按模型条目构造客户端：解密供应商 Key，按协议分派（openai/anthropic/gemini）。
// 模型条目的 MaxOutput 作为 max_tokens 传入（Anthropic 协议必填）。
func (s *ChatService) clientForModelConfig(modelConfigID int64, userID string) (llm.Client, error) {
	cfg, err := s.store.GetModelConfig(modelConfigID, userID)
	if err != nil {
		return nil, err
	}
	if cfg == nil {
		return nil, errUnprocessable("模型不存在")
	}
	if !cfg.Enabled {
		return nil, errUnprocessable("模型已禁用，请在设置中启用后再使用")
	}
	prov, err := s.store.GetModelProvider(cfg.ProviderID, userID)
	if err != nil {
		return nil, err
	}
	if prov == nil {
		return nil, errUnprocessable("模型所属供应商不存在")
	}
	if !prov.Enabled {
		return nil, errUnprocessable("模型供应商已禁用，请在设置中启用后再使用")
	}
	apiKey, err := DecryptLLMKey(s.cfg.AppSecret, prov.ID, prov.APIKeyCipher)
	if err != nil {
		return nil, errLLMKeyCrypto
	}
	client, err := llm.NewProtocolClient(prov.Protocol, llm.Config{
		Provider:           prov.Protocol,
		Model:              cfg.ModelID,
		APIKey:             apiKey,
		BaseURL:            prov.BaseURL,
		Temperature:        cfg.Temperature,
		Timeout:            time.Duration(s.cfg.LLMTimeout * float64(time.Second)),
		StreamTotalTimeout: time.Duration(s.cfg.LLMStreamTotalTimeout * float64(time.Second)),
		MaxRetries:         s.cfg.LLMMaxRetries,
	})
	if err != nil {
		return nil, err
	}
	return client, nil
}

// clientForProviderKey 解密用户自带模型端点并构造 OpenAI 兼容客户端；仅 OpenAI 兼容协议纳入 BYOK。
func (s *ChatService) clientForProviderKey(keyID int64, userID string) (llm.Client, error) {
	row, err := s.store.GetUserLLMKey(keyID, userID)
	if err != nil || row == nil {
		return nil, errUnprocessable("模型端点不存在")
	}
	apiKey, err := DecryptLLMKey(s.cfg.AppSecret, row.ID, row.APIKeyCipher)
	if err != nil {
		return nil, errLLMKeyCrypto
	}
	return llm.NewOpenAIClient(llm.Config{
		Provider: "openai_compatible",
		Model:    row.Model,
		APIKey:   apiKey,
		BaseURL:  row.BaseURL,
		Timeout:  time.Duration(s.cfg.LLMTimeout * float64(time.Second)),
	}), nil
}

func knowledgeRefs(retrieval *retrieve.KnowledgeRetrieval) []map[string]interface{} {
	var refs []map[string]interface{}
	for _, chunk := range retrieval.Chunks {
		refs = append(refs, map[string]interface{}{
			"document_id": chunk.DocumentID, "document_title": chunk.DocumentTitle,
			"knowledge_base_id": chunk.KnowledgeBaseID, "knowledge_base_name": chunk.KnowledgeBaseName,
			"source": chunk.Source, "document_path": chunk.DocumentPath, "section": chunk.Section,
			"chunk_index": chunk.ChunkIndex, "score": chunk.Score, "match_type": chunk.MatchType,
			"game_version":  chunk.GameVersion,
			"game_platform": chunk.GamePlatform, "published_at": chunk.PublishedAt,
			"medical_source": chunk.MedicalSource, "medical_reviewer": chunk.MedicalReviewer,
			"medical_reviewed_at": chunk.MedicalReviewedAt, "context_mode": chunk.ContextMode,
		})
	}

	return refs
}
