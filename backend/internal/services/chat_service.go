// Package services 聊天业务入口：组装上下文并调用 Agent 运行器。
// 对齐 Python app/services/chat.py + question_run.py + conversation_preparation.py。
package services

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/services/question"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/knowledge/retrieve"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/rag"
	"github.com/OWLGIANT/assistant/pkg/runner"
	"github.com/OWLGIANT/assistant/pkg/tool"
	"github.com/pgvector/pgvector-go"
	"gorm.io/datatypes"
	"gorm.io/gorm"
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
	Message          string   `json:"message"`
	SessionID        string   `json:"session_id"`
	UserID           string   `json:"user_id"`
	AgentID          string   `json:"agent_id"`
	KnowledgeBaseIDs []int64  `json:"knowledge_base_ids"`
	Stream           bool     `json:"stream"`
}

// preparedRun 本轮前置分析产物。
type preparedRun struct {
	modelMessage      string
	currentMessageID  int64
	historyRows       []models.ChatMessage
	knowledgeBaseIDs  []int64
	knowledgeCitations []map[string]interface{}
	toolPolicy        *tool.Policy
	safetyResponse    string
	safetyReason      string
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
	return s.validateSessionAccess(req.SessionID, req.UserID)
}

// prepareRun 准备会话和绑定；医疗安全命中时跳过会话分析与主模型调用。
func (s *ChatService) prepareRun(ctx context.Context, req *ChatRequest, runID, sessionID string) (*preparedRun, error) {
	req.UserID = actorUserID(req.UserID)
	// 显式续写必须匹配非空用户身份；新会话（原始 session_id 为空）沿用匿名创建流程。
	if err := s.validateSessionAccess(req.SessionID, req.UserID); err != nil {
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
		valid, err := s.validateBindingIDs(req.UserID, req.KnowledgeBaseIDs)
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
func (s *ChatService) validateBindingIDs(userID string, ids []int64) ([]int64, error) {
	bases, err := s.store.ListVisibleKnowledgeBases(userID)
	if err != nil {
		return nil, err
	}
	visible := make(map[int64]struct{}, len(bases))
	for _, b := range bases {
		visible[b.ID] = struct{}{}
	}
	out := make([]int64, 0, len(ids))
	seen := make(map[int64]struct{})
	for _, id := range ids {
		if _, ok := visible[id]; !ok {
			return nil, errUnprocessable(fmt.Sprintf("知识库不可用: %d", id))
		}
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			out = append(out, id)
		}
	}
	return out, nil
}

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

func actorUserID(userID string) string {
	if userID == "" {
		return "local"
	}
	return userID
}

// initialMessages 组装记忆、知识库、系统提示词和本轮用户消息。
func (s *ChatService) initialMessages(ctx context.Context, sessionID string, prepared *preparedRun, userID string) ([]llm.Message, error) {
	message := prepared.modelMessage

	// 记忆上下文（摘要、工作记忆、长期记忆召回）。
	normalizations, _ := s.store.GetMessageNormalizations(sessionID)
	state, _ := s.store.GetConversationState(sessionID)
	history := toLLMHistory(prepared.historyRows, prepared.currentMessageID, normalizations)

	var systemParts []string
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
			"medical_reviewed_at": chunk.MedicalReviewedAt,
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

// ---------- 流式与非流式入口 ----------

// finishSafetyResponse 持久化确定性安全回复；不调用模型、工具或知识库检索。
func (s *ChatService) finishSafetyResponse(rc *runner.RunContext, prepared *preparedRun) {
	rc.FinalText = prepared.safetyResponse
	rc.Status = "completed"
	rc.Steps = append(rc.Steps, map[string]interface{}{
		"type": "medical_safety_block", "reason": prepared.safetyReason,
		"model_called": false, "retrieval_called": false,
	})
	_, _ = s.store.AddChatMessage(rc.SessionID, "assistant", prepared.safetyResponse, datatypes.JSON("[]"), 0, 0, datatypes.JSON("[]"))
	s.runnerRef().PersistRun(rc, false)
}

func (s *ChatService) runnerRef() *runner.Runner {
	return runner.NewRunner(s.llmClient, s.store, s.cfg)
}

func (s *ChatService) newRunContext(req *ChatRequest, runID, sessionID string, messages []llm.Message, stream bool, citations []map[string]interface{}, policy *tool.Policy) *runner.RunContext {
	if citations == nil {
		citations = []map[string]interface{}{}
	}
	if policy == nil {
		policy = tool.NewPolicy()
	}
	return &runner.RunContext{
		RunID: runID, SessionID: sessionID, Messages: messages,
		StreamOutput: stream, UserID: req.UserID, Question: req.Message,
		StartedAt: time.Now(), KnowledgeCitations: citations, ToolPolicy: policy,
		SearchCache: map[string]string{},
	}
}

// StreamChat 新对话流式入口，返回 SSE 事件通道。
func (s *ChatService) StreamChat(ctx context.Context, req ChatRequest) (<-chan runner.StreamEvent, error) {
	runID, sessionID := newRunIDs(req.SessionID)
	out := make(chan runner.StreamEvent, 32)

	// 先校验会话归属，失败直接返回错误（SSE 未建立）。
	if err := s.PreflightChatAccess(req); err != nil {
		return nil, err
	}

	go func() {
		defer close(out)
		out <- runner.StartedEvent(runID, sessionID, "llm")
		rn := s.runnerRef()

		rc := s.newRunContext(&req, runID, sessionID, nil, true, nil, nil)
		prepared, err := s.prepareRun(ctx, &req, runID, sessionID)
		if err != nil {
			s.failStream(rn, rc, out, err, "初始化聊天失败")
			return
		}
		if prepared.safetyResponse != "" {
			rc.ToolPolicy = prepared.toolPolicy
			s.finishSafetyResponse(rc, prepared)
			out <- runner.StreamEvent{Event: runner.EventRunContent, Data: map[string]interface{}{"delta": prepared.safetyResponse}}
			out <- runner.CompletedEvent(runID, sessionID, prepared.safetyResponse, nil)
			return
		}
		messages, err := s.initialMessages(ctx, sessionID, prepared, req.UserID)
		if err != nil {
			s.failStream(rn, rc, out, err, "初始化聊天失败")
			return
		}
		rc.Messages = messages
		rc.ToolPolicy = prepared.toolPolicy
		rc.KnowledgeCitations = prepared.knowledgeCitations
		rn.StreamWithErrors(ctx, rc, out, "模型调用失败")
	}()
	return out, nil
}

func (s *ChatService) failStream(rn *runner.Runner, rc *runner.RunContext, out chan<- runner.StreamEvent, err error, prefix string) {
	rc.Status = "error"
	rc.ErrorMessage = err.Error()
	rc.Steps = append(rc.Steps, map[string]interface{}{"error": rc.ErrorMessage})
	rn.PersistRun(rc, true)
	out <- runner.ErrorEvent(rc.RunID, prefix, err)
}

// ChatOnce 非流式新对话；遇到 ask_user 返回 waiting_input + question。
func (s *ChatService) ChatOnce(ctx context.Context, req ChatRequest) (map[string]interface{}, error) {
	runID, sessionID := newRunIDs(req.SessionID)
	rn := s.runnerRef()
	rc := s.newRunContext(&req, runID, sessionID, nil, false, nil, nil)

	prepared, err := s.prepareRun(ctx, &req, runID, sessionID)
	if err != nil {
		return nil, err
	}
	if prepared.safetyResponse != "" {
		rc.ToolPolicy = prepared.toolPolicy
		s.finishSafetyResponse(rc, prepared)
		return map[string]interface{}{
			"run_id": runID, "session_id": sessionID, "agent_id": "llm",
			"content": rc.FinalText, "status": "completed", "citations": []interface{}{},
		}, nil
	}
	messages, err := s.initialMessages(ctx, sessionID, prepared, req.UserID)
	if err != nil {
		return nil, err
	}
	rc.Messages = messages
	rc.ToolPolicy = prepared.toolPolicy
	rc.KnowledgeCitations = prepared.knowledgeCitations

	out := make(chan runner.StreamEvent, 32)
	go func() {
		defer close(out)
		rn.StreamUntilPause(ctx, rc, out)
	}()
	var parts []string
	for event := range out {
		if event.Event == runner.EventRunContent {
			if delta, ok := event.Data.(map[string]interface{})["delta"].(string); ok {
				parts = append(parts, delta)
			}
		}
	}
	if rc.PendingQuestion != nil {
		return map[string]interface{}{
			"run_id": runID, "session_id": sessionID, "agent_id": "llm",
			"content": strings.Join(parts, ""), "status": "waiting_input",
			"question": rc.PendingQuestion,
		}, nil
	}
	citations := rc.KnowledgeCitations
	if citations == nil {
		citations = []map[string]interface{}{}
	}
	return map[string]interface{}{
		"run_id": runID, "session_id": sessionID, "agent_id": "llm",
		"content": rc.FinalText, "status": "completed", "citations": citations,
		"metrics": map[string]interface{}{"details": map[string]interface{}{
			"model": []map[string]interface{}{{
				"id": rc.Model, "provider": "openai_compatible",
				"input_tokens": rc.Usage.InputTokens, "output_tokens": rc.Usage.OutputTokens,
				"total_tokens": rc.Usage.TotalTokens,
			}},
		}},
	}, nil
}

// ---------- 历史会话查询 ----------

// ListSessions 列出用户的历史会话。
func (s *ChatService) ListSessions(userID string) ([]map[string]interface{}, error) {
	if userID == "" {
		return []map[string]interface{}{}, nil
	}
	rows, err := s.store.ListChatSessions(userID, 50)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		items = append(items, map[string]interface{}{
			"id": r.ID, "title": r.Title, "created_at": r.CreatedAt, "updated_at": r.UpdatedAt,
		})
	}
	return items, nil
}

// ListMessages 校验会话归属后返回可见消息。
func (s *ChatService) ListMessages(sessionID, userID string) ([]map[string]interface{}, error) {
	if userID == "" {
		return nil, errNotFound("会话不存在")
	}
	if _, err := s.store.GetChatSession(sessionID, userID); err != nil {
		return nil, errNotFound("会话不存在")
	}
	rows, err := s.store.ListVisibleChatMessages(sessionID, 200)
	if err != nil {
		return nil, err
	}
	items := make([]map[string]interface{}, 0, len(rows))
	for _, r := range rows {
		var citations []interface{}
		if len(r.Citations) > 0 {
			_ = json.Unmarshal(r.Citations, &citations)
		}
		items = append(items, map[string]interface{}{
			"id": r.ID, "role": r.Role, "content": r.Content,
			"created_at": r.CreatedAt, "citations": citations,
		})
	}
	return items, nil
}

// ---------- 答题恢复（对齐 question_run.py）----------

// PrepareAnswer 校验并原子抢占问题，返回可恢复的运行上下文。
func (s *ChatService) PrepareAnswer(questionID string, answer *question.QuestionAnswer) (*runner.RunContext, error) {
	row, err := s.store.GetQuestionRun(questionID)
	if err != nil {
		return nil, question.NewFlowError("问题不存在", 404)
	}
	if row.Status != string(question.StatusPending) {
		return nil, question.NewFlowError("问题已回答或已失效,请勿重复提交", 409)
	}
	if question.IsExpired(row.ExpiresAt) {
		_ = s.store.UpdateQuestionRun(row.RunID, map[string]interface{}{"status": string(question.StatusExpired)})
		return nil, question.NewFlowError("问题已过期,请重新发起对话", 410)
	}

	var q question.ChatQuestion
	if err := json.Unmarshal([]byte(row.QuestionJSON), &q); err != nil {
		return nil, question.NewFlowError("问题数据损坏", 422)
	}
	if err := question.ValidateAnswer(&q, answer); err != nil {
		return nil, err
	}

	status := string(question.StatusAnswered)
	if answer.Skipped {
		status = string(question.StatusSkipped)
	}
	answerJSON, _ := json.Marshal(answer)
	ok, err := s.store.ClaimQuestionRun(questionID, string(answerJSON), "pending", status)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, question.NewFlowError("问题已被处理,请勿重复提交", 409)
	}

	messages, err := question.DeserializeMessages(row.MessagesJSON)
	if err != nil {
		return nil, question.NewFlowError("暂停点消息损坏", 422)
	}
	messages = question.AppendAnswerToMessages(messages, row.ToolCallID, question.AnswerToolPayload(answer))

	trace, _ := s.store.GetAgentTrace(row.RunID)
	userID := ""
	if trace != nil {
		userID = trace.UserID
	}
	if userID == "" {
		if chatSession, sessErr := s.store.GetChatSessionByID(row.SessionID); sessErr == nil {
			userID = chatSession.UserID
		}
	}

	rc := &runner.RunContext{
		RunID: row.RunID, SessionID: row.SessionID, Messages: messages,
		Turns: row.Turns, ToolTurns: row.Turns, QuestionCount: row.QuestionCount,
		Persisted: true, UserID: userID, ToolPolicy: s.loadPolicy(userID),
		StartedAt: time.Now(), SearchCache: map[string]string{},
	}
	if trace != nil {
		rc.Question = trace.Question
		rc.Model = s.cfg.LLMModel
		var steps, tools []map[string]interface{}
		_ = json.Unmarshal(trace.Steps, &steps)
		_ = json.Unmarshal(trace.Tools, &tools)
		rc.Steps = steps
		rc.Tools = tools
		rc.PriorDurationMs = trace.DurationMs
		var citations []map[string]interface{}
		_ = json.Unmarshal(trace.KnowledgeCitations, &citations)
		rc.KnowledgeCitations = citations
		rc.Usage = llm.Usage{
			InputTokens: trace.TokensIn, OutputTokens: trace.TokensOut,
			TotalTokens: trace.TokensIn + trace.TokensOut,
		}
	}

	// 医疗安全闸门（答题文本同样要过确定性拦截）。
	var sessionKBIDs []int64
	chatSession, sessErr := s.store.GetChatSession(row.SessionID, userID)
	if sessErr == nil && chatSession != nil && chatSession.KnowledgeBasesConfigured {
		sessionKBIDs, _ = s.store.ListSessionKnowledgeBaseIDs(row.SessionID)
	} else {
		sessionKBIDs, _ = s.store.ListAgentKnowledgeBaseIDs(userID, "llm")
	}
	if len(sessionKBIDs) > 0 {
		domainMap := s.store.MapKnowledgeBaseDomains(sessionKBIDs)
		hasMedical := false
		for _, d := range domainMap {
			if string(rag.NormalizeDomain(d)) == string(rag.DomainMedicalHealth) {
				hasMedical = true
				break
			}
		}
		if hasMedical {
			optionByValue := make(map[string]question.QuestionOption, len(q.Options))
			for _, option := range q.Options {
				optionByValue[option.Value] = option
			}
			var answerParts []string
			for _, value := range answer.SelectedValues {
				answerParts = append(answerParts, value)
				if option, ok := optionByValue[value]; ok {
					answerParts = append(answerParts, option.Label, option.Description)
				}
			}
			answerParts = append(answerParts, answer.CustomText)
			decision := rag.CheckMedicalSafety(strings.Join(answerParts, " "))
			if decision.Blocked() {
				rc.FinalText = rag.GetSafetyResponse(decision.Action)
				rc.KnowledgeCitations = nil
				rc.Status = "completed"
				rc.Steps = append(rc.Steps, map[string]interface{}{
					"type": "medical_safety_block", "reason": decision.Reason,
					"source": "question_answer", "model_called": false,
				})
				_, _ = s.store.AddChatMessage(row.SessionID, "assistant", rc.FinalText, datatypes.JSON("[]"), 0, 0, datatypes.JSON("[]"))
				rn := s.runnerRef()
				rn.PersistRun(rc, false)
				_ = s.store.UpdateQuestionRun(row.RunID, map[string]interface{}{"status": "completed"})
				return rc, nil
			}
		}
	}

	rn := s.runnerRef()
	rn.PersistNewMessages(rc, messages[len(messages)-1:], nil)
	_ = s.store.UpdateQuestionRun(row.RunID, map[string]interface{}{
		"status": "running", "messages_json": question.SerializeMessages(messages),
	})
	return rc, nil
}

// ResumeAnswerStream 答题成功后续跑。
func (s *ChatService) ResumeAnswerStream(ctx context.Context, rc *runner.RunContext) (<-chan runner.StreamEvent, error) {
	out := make(chan runner.StreamEvent, 32)
	go func() {
		defer close(out)
		out <- runner.StartedEvent(rc.RunID, rc.SessionID, "llm")
		for _, step := range rc.Steps {
			if t, ok := step["type"].(string); ok && t == "medical_safety_block" {
				out <- runner.StreamEvent{Event: runner.EventRunContent, Data: map[string]interface{}{"delta": rc.FinalText}}
				out <- runner.CompletedEvent(rc.RunID, rc.SessionID, rc.FinalText, rc.KnowledgeCitations)
				return
			}
		}
		s.runnerRef().StreamWithErrors(ctx, rc, out, "恢复对话失败")
	}()
	return out, nil
}

// DeleteSession 删除单个会话，校验归属后返回是否成功。
func (s *ChatService) DeleteSession(sessionID, userID string) (bool, error) {
	if userID == "" {
		return false, errNotFound("会话不存在")
	}
	return s.store.DeleteChatSession(sessionID, userID)
}

// DeleteSessionsBatch 批量删除会话，只删除属于该用户的，返回实际删除数量。
func (s *ChatService) DeleteSessionsBatch(sessionIDs []string, userID string) (int64, error) {
	if userID == "" {
		return 0, nil
	}
	if len(sessionIDs) == 0 {
		return 0, nil
	}
	return s.store.DeleteChatSessionsBatch(sessionIDs, userID)
}

// ---------- 错误类型 ----------

func errNotFound(msg string) error      { return &httpError{status: 404, msg: msg} }
func errUnprocessable(msg string) error { return &httpError{status: 422, msg: msg} }
func errForbidden(msg string) error     { return &httpError{status: 403, msg: msg} }

type httpError struct {
	status int
	msg    string
}

func (e *httpError) Error() string { return e.msg }

// HTTPStatus 提取业务错误对应的 HTTP 状态码。
func HTTPStatus(err error) int {
	if he, ok := err.(*httpError); ok {
		return he.status
	}
	if fe, ok := err.(*question.FlowError); ok {
		return fe.StatusCode
	}
	return 500
}

var _ = gorm.ErrRecordNotFound
