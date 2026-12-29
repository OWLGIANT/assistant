// Package services 聊天业务入口：组装上下文并调用 Agent 运行器。
// 对齐 Python app/services/chat.py + question_run.py + conversation_preparation.py。
package services

import (
	"context"
	"crypto/rand"
	"fmt"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/rag"
	"github.com/OWLGIANT/assistant/pkg/tool"
	"github.com/pgvector/pgvector-go"
	"gorm.io/datatypes"
)

// ChatService 聊天服务；未配置 LLM 时构造报错（不允许回显降级）。
type ChatService struct {
	store     *store.Store
	llmClient llm.Client
	cfg       *config.Settings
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
	Message          string  `json:"message"`
	SessionID        string  `json:"session_id"`
	UserID           string  `json:"user_id"`
	AgentID          string  `json:"agent_id"`
	KnowledgeBaseIDs []int64 `json:"knowledge_base_ids"`
	Stream           bool    `json:"stream"`
	ProviderKeyID    int64   `json:"provider_key_id"` // BYOK：用户自带模型端点，0 表示用系统默认
}

// preparedRun 本轮前置分析产物。
type preparedRun struct {
	llmClient          llm.Client // BYOK 指定端点时的模型客户端；nil 表示用系统默认
	modelMessage       string
	currentMessageID   int64
	historyRows        []models.ChatMessage
	knowledgeBaseIDs   []int64
	knowledgeCitations []map[string]interface{}
	toolPolicy         *tool.Policy
	safetyResponse     string
	safetyReason       string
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

// prepareRun 准备会话和绑定；医疗安全命中时跳过会话分析与主模型调用。
func (s *ChatService) prepareRun(ctx context.Context, req *ChatRequest, runID, sessionID string) (*preparedRun, error) {
	req.UserID = ActorUserID(req.UserID)
	var providerClient llm.Client
	if req.ProviderKeyID != 0 {
		client, err := s.clientForProviderKey(req.ProviderKeyID, req.UserID)
		if err != nil {
			return nil, err
		}
		providerClient = client
	}
	// 显式续写必须匹配非空用户身份；新会话（原始 session_id 为空）沿用匿名创建流程。
	if err := s.validateSessionAccess(req.SessionID, req.UserID); err != nil {
		return nil, err
	}
	if err := s.checkUsageQuota(req.UserID); err != nil {
		return nil, err
	}
	isFirstMessage := !s.store.HasUserMessages(sessionID)
	historyRows, err := s.store.ListChatMessages(sessionID, 50, nil)
	if err != nil {
		return nil, err
	}
	title := req.Message
	if len([]rune(title)) > 24 {
		title = string([]rune(title)[:24])
	}
	if title == "" {
		title = "新会话"
	}
	if _, err := s.store.EnsureChatSession(sessionID, req.UserID, title); err != nil {
		return nil, err
	}

	// 解析知识库绑定。
	var kbIDs []int64
	if req.KnowledgeBaseIDs != nil {
		valid, err := validateKnowledgeBindingIDs(s.store, ActorUserID(req.UserID), req.KnowledgeBaseIDs)
		if err != nil {
			return nil, err
		}
		kbIDs = valid
		if err := s.store.SetSessionKnowledgeBases(sessionID, kbIDs); err != nil {
			return nil, err
		}
	} else {
		chatSession, sessErr := s.store.GetChatSession(sessionID, req.UserID)
		if sessErr == nil && chatSession != nil && chatSession.KnowledgeBasesConfigured {
			kbIDs, _ = s.store.ListSessionKnowledgeBaseIDs(sessionID)
		} else {
			kbIDs, _ = s.store.ListAgentKnowledgeBaseIDs(req.UserID, req.AgentID)
		}
	}

	messageRow, err := s.store.AddChatMessage(sessionID, "user", req.Message, datatypes.JSON("[]"), 0, 0, datatypes.JSON("[]"))
	if err != nil {
		return nil, err
	}

	prepared := &preparedRun{
		llmClient:        providerClient,
		modelMessage:     req.Message,
		currentMessageID: messageRow.ID,
		historyRows:      historyRows,
		knowledgeBaseIDs: kbIDs,
		toolPolicy:       s.loadPolicy(req.UserID),
	}

	// 医疗安全确定性闸门。
	if len(kbIDs) > 0 {
		domainMap := s.store.MapKnowledgeBaseDomains(kbIDs)
		hasMedical := false
		for _, d := range domainMap {
			if string(rag.NormalizeDomain(d)) == string(rag.DomainMedicalHealth) {
				hasMedical = true
				break
			}
		}
		if hasMedical {
			decision := rag.CheckMedicalSafety(req.Message)
			if decision.Blocked() {
				prepared.safetyResponse = rag.GetSafetyResponse(decision.Action)
				prepared.safetyReason = decision.Reason
				return prepared, nil
			}
		}
	}

	// 会话分析（旁路；失败降级为原话）。
	prepared.modelMessage = s.prepareUserMessage(ctx, sessionID, messageRow.ID, req.Message, historyRows, isFirstMessage, req.UserID)
	return prepared, nil
}

// prepareUserMessage 格式化本轮用户消息并更新标题与会话语义状态；任何异常降级为原话。
func (s *ChatService) prepareUserMessage(ctx context.Context, sessionID string, messageID int64, originalMessage string, historyRows []models.ChatMessage, isFirstMessage bool, userID string) string {
	const recentHistoryMessages = 40
	const archiveBatchSize = 100
	const maxMessageChars = 2000

	defer func() {
		if r := recover(); r != nil {
			// 分析失败不阻断主聊天。
		}
	}()

	normalizations, err := s.store.GetMessageNormalizations(sessionID)
	if err != nil {
		normalizations = map[int64]string{}
	}
	storedState, err := s.store.GetConversationState(sessionID)
	if err != nil {
		storedState = &store.StoredConversationState{}
	}
	var memories []*store.StoredUserMemory
	if userID != "" {
		memories, _ = s.store.ListUserMemoriesForAnalysis(userID, 50)
	}

	// 只有挤出近期原文窗口的消息才进入摘要。
	var recentRows []models.ChatMessage
	if len(historyRows) > recentHistoryMessages {
		recentRows = historyRows[len(historyRows)-recentHistoryMessages:]
	} else {
		recentRows = historyRows
	}
	archiveBeforeID := int64(0)
	if len(historyRows) > recentHistoryMessages {
		archiveBeforeID = recentRows[0].ID
	}
	var archivedRows []models.ChatMessage
	if archiveBeforeID > 0 {
		archivedRows, _ = s.store.ListArchivedChatMessages(sessionID, storedState.SummaryUntil, archiveBeforeID, archiveBatchSize)
	}

	result, err := AnalyzeConversation(
		originalMessage,
		historyText(recentRows, normalizations, maxMessageChars),
		historyText(archivedRows, normalizations, maxMessageChars),
		&ConversationState{
			Summary:         storedState.Summary,
			Tags:            storedState.Tags,
			ShortTermMemory: storedState.ShortTermMemory,
			LongTermMemory:  managedMemories(memories),
		},
		isFirstMessage,
		true, true, boolLen(archivedRows) > 0, true, true, true,
		func(system, user string) (string, error) {
			return s.invokeLLM(ctx, system, user)
		},
	)
	if err != nil {
		return originalMessage
	}

	normalized := originalMessage
	if result.NormalizedMessage != nil && *result.NormalizedMessage != "" {
		normalized = *result.NormalizedMessage
		_ = s.store.SaveMessageNormalization(messageID, normalized)
	}

	// 只写回本次实际请求且成功返回的字段。
	update := &store.ConversationStateUpdate{}
	hasStateUpdate := false
	if result.Summary != nil {
		s := *result.Summary
		update.Summary = &s
		hasStateUpdate = true
		if len(archivedRows) > 0 {
			until := archivedRows[len(archivedRows)-1].ID
			update.SummaryUntil = &until
			expected := storedState.SummaryUntil
			update.ExpectedSummaryUntil = &expected
		}
	}
	if result.Tags != nil {
		tags := *result.Tags
		update.Tags = &tags
		hasStateUpdate = true
	}
	if result.ShortTermMemory != nil {
		stm := *result.ShortTermMemory
		update.ShortTermMemory = &stm
		hasStateUpdate = true
	}
	if hasStateUpdate {
		if err := s.store.SaveConversationState(sessionID, update); err != nil {
			// 摘要边界冲突：跳过过期摘要，单独保存当前任务状态。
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

	// 长期记忆操作（需用户原话证据）。
	if result.LongTermMemory != nil && userID != "" {
		s.applyMemoryOperations(ctx, *result.LongTermMemory, userID, sessionID, messageID, append(append([]models.ChatMessage{}, historyRows...), archivedRows...), originalMessage)
	}

	// 首轮生成标题。
	if isFirstMessage && result.Title != nil && *result.Title != "" {
		fallbackTitle := originalMessage
		if len([]rune(fallbackTitle)) > 24 {
			fallbackTitle = string([]rune(fallbackTitle)[:24])
		}
		_ = s.store.UpdateGeneratedTitle(sessionID, *result.Title, []string{"新对话", "新会话", fallbackTitle})
	}
	return normalized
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
	if userID != "" && s.cfg.EmbeddingModel != "" {
		if queryVector, err := s.retrieverRetrieve(ctx, userID, message, nil); err == nil && queryVector != nil {
			_ = queryVector
		}
	}

	// 知识库检索。
	retrieval := s.retriever.RetrieveKnowledge(ctx, message, userID, prepared.knowledgeBaseIDs)
	for _, chunk := range retrieval.Chunks {
		prepared.knowledgeCitations = append(prepared.knowledgeCitations, map[string]interface{}{
			"document_id": chunk.DocumentID, "document_title": chunk.DocumentTitle,
			"knowledge_base_id": chunk.KnowledgeBaseID, "knowledge_base_name": chunk.KnowledgeBaseName,
			"source": chunk.Source, "document_path": chunk.DocumentPath, "section": chunk.Section,
			"chunk_index": chunk.ChunkIndex, "score": chunk.Score, "match_type": chunk.MatchType,
			"domain_type": chunk.DomainType, "game_version": chunk.GameVersion,
			"game_platform": chunk.GamePlatform, "published_at": chunk.PublishedAt,
			"medical_source": chunk.MedicalSource, "medical_reviewer": chunk.MedicalReviewer,
			"medical_reviewed_at": chunk.MedicalReviewedAt, "context_mode": chunk.ContextMode,
		})
	}
	if len(prepared.knowledgeBaseIDs) > 0 && len(retrieval.BoundDomains) == 0 {
		domainMap := s.store.MapKnowledgeBaseDomains(prepared.knowledgeBaseIDs)
		seen := make(map[string]struct{})
		for _, id := range prepared.knowledgeBaseIDs {
			d := domainMap[id]
			if d == "" {
				d = "general"
			}
			if _, dup := seen[d]; !dup {
				seen[d] = struct{}{}
				retrieval.BoundDomains = append(retrieval.BoundDomains, d)
			}
		}
	}
	if sysCtx := retrieve.ToSystemContext(retrieval); sysCtx != "" {
		systemParts = append(systemParts, sysCtx)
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

// recallMemories 召回用户长期记忆（供 initialMessages 内联调用）。
func (s *ChatService) retrieverRetrieve(ctx context.Context, userID, message string, kbIDs []int64) ([]float32, error) {
	embClient := llm.NewEmbeddingClient(s.cfg)
	if !embClient.IsConfigured() {
		return nil, fmt.Errorf("embedding not configured")
	}
	return embClient.Embed(ctx, message)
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
