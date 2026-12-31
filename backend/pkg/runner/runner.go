// Package runner Agent 运行器：模型/工具循环、搜索去重、提问暂停与结果汇总。
// 对齐 Python app/services/runner.py。
package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/question"
	"github.com/OWLGIANT/assistant/pkg/tool"
	"gorm.io/datatypes"
)

// SSE 事件名（对齐 Python ChatStreamEventName）。
const (
	EventRunStarted        = "RunStarted"
	EventRunContent        = "RunContent"
	EventToolCallStarted   = "ToolCallStarted"
	EventToolCallCompleted = "ToolCallCompleted"
	EventQuestionRequested = "QuestionRequested"
	EventRunCompleted      = "RunCompleted"
	EventRunError          = "RunError"
)

// RunStatus 运行状态枚举类型
type RunStatus string

const (
	RunStatusRunning      RunStatus = "running"       // 运行中
	RunStatusCompleted    RunStatus = "completed"     // 已完成
	RunStatusInterrupted  RunStatus = "interrupted"   // 中断
	RunStatusPaused       RunStatus = "paused"        // 已暂停
	RunStatusStopped      RunStatus = "stopped"       // 已停止
	RunStatusWaitingInput RunStatus = "waiting_input" // 等待输入
	RunStatusError        RunStatus = "error"         // 错误
)

// StreamEvent SSE 事件（event 名 + data 载荷）。
type StreamEvent struct {
	Event string
	Data  interface{}
}

// Marshal 序列化为 SSE 帧。
func (e StreamEvent) Marshal() string {
	data, _ := json.Marshal(e.Data)
	return fmt.Sprintf("event: %s\ndata: %s\n\n", e.Event, string(data))
}

// RunContext 一次运行的状态；答题恢复时从 question_runs 重建。
type RunContext struct {
	primary            []tool.ToolSpec
	routed             bool
	RunID              string
	SessionID          string
	Messages           []llm.Message
	Turns              int
	ToolTurns          int
	QuestionCount      int
	Usage              llm.Usage
	PendingQuestion    *question.ChatQuestion
	FinalText          string
	LastHadToolCall    bool
	Persisted          bool
	StreamOutput       bool
	ProviderKeyID      int64
	ModelConfigID      int64      // 模型管理：模型条目 ID，恢复运行时据此重建客户端
	ProviderClient     llm.Client `json:"-"`
	PartialText        string
	SearchCache        map[string]string
	SearchCacheReady   bool
	UserID             string
	Question           string
	Model              string
	Status             RunStatus // 运行状态：running/completed/interrupted/paused/stopped/waiting_input/error
	ErrorMessage       string
	StartedAt          time.Time
	Steps              []map[string]interface{}
	Tools              []map[string]interface{}
	PriorDurationMs    int
	KnowledgeCitations []map[string]interface{}
	ToolPolicy         *tool.Policy
	declared           map[string]bool
	discovered         []tool.ToolSpec
}

// Runner Agent 运行器。
type Runner struct {
	llmClient    llm.Client
	store        *store.Store
	cfg          *config.Settings
	maxToolTurns int
}

// NewRunner 创建运行器。
func NewRunner(client llm.Client, st *store.Store, cfg *config.Settings) *Runner {
	return &Runner{llmClient: client, store: st, cfg: cfg, maxToolTurns: question.MaxToolTurns}
}

// StartedEvent 构造 RunStarted 事件。
func StartedEvent(runID, sessionID, agentID string) StreamEvent {
	return StreamEvent{Event: EventRunStarted, Data: map[string]interface{}{
		"run_id": runID, "session_id": sessionID, "agent_id": agentID,
	}}
}

// CompletedEvent 构造 RunCompleted 事件。
func CompletedEvent(runID, sessionID, content string, citations []map[string]interface{}) StreamEvent {
	if citations == nil {
		citations = []map[string]interface{}{}
	}
	return StreamEvent{Event: EventRunCompleted, Data: map[string]interface{}{
		"run_id": runID, "session_id": sessionID, "content": content, "citations": citations,
	}}
}

// ErrorEvent 构造 RunError 事件。
func ErrorEvent(runID, prefix string, exc error) StreamEvent {
	reason := exc.Error()
	return StreamEvent{Event: EventRunError, Data: map[string]interface{}{
		"run_id": runID, "message": prefix + ": " + reason,
	}}
}

func toolMessage(call llm.ToolCall, content string) llm.Message {
	return llm.Message{Role: llm.RoleTool, Content: content, ToolCallID: call.ID, Name: call.Function.Name}
}

func toolErrorResult(result string) string {
	var payload map[string]interface{}
	if err := json.Unmarshal([]byte(result), &payload); err != nil {
		return ""
	}
	if err, ok := payload["error"].(string); ok && err != "" {
		return err
	}
	return ""
}

func searchKey(args map[string]interface{}) string {
	query, _ := args["query"].(string)
	query = strings.TrimSpace(query)
	return strings.ToLower(strings.Join(strings.Fields(query), " "))
}

func (r *Runner) restoreSearchCache(ctx *RunContext) {
	if ctx.SearchCacheReady {
		return
	}
	ctx.SearchCacheReady = true
	calls := make(map[string]llm.ToolCall)
	for _, msg := range ctx.Messages {
		for _, call := range msg.ToolCalls {
			if call.Function.Name == "web_search" {
				calls[call.ID] = call
			}
		}
	}
	for _, msg := range ctx.Messages {
		if msg.Role != llm.RoleTool || msg.Name != "web_search" {
			continue
		}
		call, ok := calls[msg.ToolCallID]
		if !ok || toolErrorResult(msg.Content) != "" {
			continue
		}
		key := searchKey(call.Function.Arguments)
		if key != "" {
			ctx.SearchCache[key] = msg.Content
		}
	}
}

// messageRecords 把运行期消息转换为 chat_messages 记录。
// tool_calls 必须序列化为 "[]"（对齐 Python 端语义）：nil slice 直接 marshal
// 会得到 "null"，历史可见性过滤会把这类消息误判为带工具调用的内部消息。
func messageRecords(messages []llm.Message, usage *llm.Usage) []store.ChatMessageRecord {
	records := make([]store.ChatMessageRecord, 0, len(messages))
	for _, msg := range messages {
		var toolData []map[string]interface{}
		if msg.Role == llm.RoleTool {
			toolData = []map[string]interface{}{{"id": msg.ToolCallID, "name": msg.Name}}
		} else {
			for _, call := range msg.ToolCalls {
				toolData = append(toolData, map[string]interface{}{
					"id": call.ID, "type": call.Type,
					"function": map[string]interface{}{"name": call.Function.Name, "arguments": call.Function.Arguments},
				})
			}
		}
		if toolData == nil {
			toolData = []map[string]interface{}{}
		}
		toolJSON, _ := json.Marshal(toolData)
		record := store.ChatMessageRecord{
			Role: string(msg.Role), Content: msg.Content,
			ToolCalls: datatypes.JSON(toolJSON), Citations: datatypes.JSON("[]"),
		}
		if usage != nil && msg.Role == llm.RoleAssistant {
			record.TokensIn = usage.InputTokens
			record.TokensOut = usage.OutputTokens
		}
		records = append(records, record)
	}
	return records
}

func (r *Runner) configuredModel() string { return r.cfg.LLMModel }

func (r *Runner) durationMs(ctx *RunContext) int {
	return ctx.PriorDurationMs + int(time.Since(ctx.StartedAt).Milliseconds())
}

// PersistNewMessages 保存本轮新增的助手/工具消息。
func (r *Runner) PersistNewMessages(ctx *RunContext, messages []llm.Message, usage *llm.Usage) {
	if len(messages) == 0 {
		return
	}
	records := messageRecords(messages, usage)
	_ = r.store.AddChatMessages(ctx.SessionID, records)
}

// PersistRun 保存运行轨迹；真实模型运行完成或失败时补记用量。
func (r *Runner) PersistRun(ctx *RunContext, recordUsage bool) {
	model := ctx.Model
	if model == "" {
		model = r.configuredModel()
	}
	stepsJSON, _ := json.Marshal(ctx.Steps)
	toolsJSON, _ := json.Marshal(ctx.Tools)
	citationsJSON, _ := json.Marshal(ctx.KnowledgeCitations)
	_, _ = r.store.SaveAgentTrace(&models.AgentTrace{
		RunID: ctx.RunID, UserID: ctx.UserID, SessionID: ctx.SessionID,
		Question: ctx.Question, Answer: ctx.FinalText, Status: string(ctx.Status),
		Steps: stepsJSON, Tools: toolsJSON, StepsCount: ctx.Turns,
		TokensIn: ctx.Usage.InputTokens, TokensOut: ctx.Usage.OutputTokens,
		DurationMs: r.durationMs(ctx), KnowledgeCitations: citationsJSON,
	})
	_ = r.store.TouchChatSession(ctx.SessionID, nil)
	if recordUsage && (ctx.Status == RunStatusCompleted || ctx.Status == RunStatusError) {
		_, _ = r.store.SaveUsage(&store.UsageModel{
			RunID: ctx.RunID, UserID: ctx.UserID, Question: ctx.Question, Model: model,
			TokensIn: ctx.Usage.InputTokens, TokensOut: ctx.Usage.OutputTokens, Steps: ctx.Turns,
		})
		// 同步写入统一执行记录（幂等 upsert，execution_id 即 run_id）
		r.recordExecution(ctx, model)
	}
}

// recordExecution 将一次 LLM 运行写入统一执行记录表。
// 写失败仅记录日志，不影响主流程。
func (r *Runner) recordExecution(ctx *RunContext, model string) {
	status := models.ExecutionStatusCompleted
	errorMsg := ""
	if ctx.Status == RunStatusError {
		status = models.ExecutionStatusFailed
		errorMsg = ctx.ErrorMessage
	}

	questionJSON, _ := json.Marshal(map[string]string{"question": ctx.Question})
	answer := ctx.FinalText
	if len(answer) > 8000 {
		answer = answer[:8000]
	}
	answerJSON, _ := json.Marshal(map[string]string{"answer": answer})

	sessionID := ctx.SessionID
	now := time.Now()
	durationMs := r.durationMs(ctx)

	exec := &models.ExecutionRecord{
		ExecutionID:  ctx.RunID,
		UserID:       ctx.UserID,
		Type:         models.ExecutionTypeLLMCall,
		SessionID:    &sessionID,
		RunID:        &ctx.RunID,
		Status:       status,
		Progress:     100,
		Input:        datatypes.JSON(questionJSON),
		Output:       datatypes.JSON(answerJSON),
		InputTokens:  ctx.Usage.InputTokens,
		OutputTokens: ctx.Usage.OutputTokens,
		DurationMs:   &durationMs,
		Model:        model,
		Agent:        "assistant",
		Steps:        ctx.Turns,
		Error:        errorMsg,
		CreatedAt:    ctx.StartedAt,
		StartedAt:    &ctx.StartedAt,
		CompletedAt:  &now,
	}
	if err := r.store.UpsertExecution(context.Background(), exec); err != nil {
		log.Printf("写入执行记录失败 run_id=%s: %v", ctx.RunID, err)
	}
}

// saveQuestion 保存等待作答的暂停点。
func (r *Runner) saveQuestion(ctx *RunContext, callID string, q *question.ChatQuestion, messages []llm.Message) error {
	var research json.RawMessage
	if ctx.ToolPolicy != nil && ctx.ToolPolicy.KnowledgeSearch != nil && ctx.ToolPolicy.SaveResearch != nil {
		research = ctx.ToolPolicy.SaveResearch()
	}
	qJSON, _ := json.Marshal(question.Checkpoint{Research: research, ChatQuestion: *q, ProviderKeyID: ctx.ProviderKeyID, ModelConfigID: ctx.ModelConfigID})
	msgsJSON := question.SerializeMessages(messages)
	_, err := r.store.CreateQuestionRun(&store.QuestionRunModel{
		RunID: ctx.RunID, SessionID: ctx.SessionID, QuestionID: q.QuestionID,
		ToolCallID: callID, Status: "pending", QuestionJSON: string(qJSON),
		MessagesJSON: msgsJSON, Turns: ctx.Turns, QuestionCount: ctx.QuestionCount,
		ExpiresAt: q.ExpiresAt,
	})
	if err == nil {
		ctx.Persisted = true
	}
	return err
}

// handleAskUser 处理 ask_user；合法问题保存暂停点并返回提问事件。
func (r *Runner) handleAskUser(ctx *RunContext, call llm.ToolCall, toolCalls []llm.ToolCall, messages *[]llm.Message) *StreamEvent {
	ctx.QuestionCount++
	if len(toolCalls) > 1 {
		for _, item := range toolCalls {
			*messages = append(*messages, toolMessage(item, "ask_user 必须单独调用,请下一轮只调用 ask_user"))
		}
	} else if ctx.QuestionCount > question.MaxQuestionsPerRun {
		result, _ := json.Marshal(map[string]string{"error": "提问次数已达上限,请基于已有信息继续或说明无法完成"})
		*messages = append(*messages, toolMessage(call, string(result)))
	} else {
		q, err := question.BuildQuestion(call.Function.Arguments)
		if err != nil {
			result, _ := json.Marshal(map[string]string{"error": fmt.Sprintf("提问参数无效: %v", err)})
			*messages = append(*messages, toolMessage(call, string(result)))
		} else {
			if saveErr := r.saveQuestion(ctx, call.ID, q, *messages); saveErr != nil {
				result, _ := json.Marshal(map[string]string{"error": "保存提问失败"})
				*messages = append(*messages, toolMessage(call, string(result)))
			} else {
				ctx.Messages = *messages
				ctx.PendingQuestion = q
				event := StreamEvent{Event: EventQuestionRequested, Data: map[string]interface{}{
					"run_id": ctx.RunID, "session_id": ctx.SessionID, "question": q,
				}}
				return &event
			}
		}
	}
	ctx.Messages = *messages
	return nil
}

// runTool 执行单个工具调用，返回结果、错误、耗时和是否命中搜索缓存。
func (r *Runner) runTool(parent context.Context, ctx *RunContext, call llm.ToolCall) (string, string, int, bool) {
	started := time.Now()
	name := call.Function.Name
	if name == "web_search" {
		r.restoreSearchCache(ctx)
	}
	var key string
	if name == "web_search" {
		key = searchKey(call.Function.Arguments)
	}
	var cachedResult string
	cached := false
	if key != "" {
		if v, ok := ctx.SearchCache[key]; ok {
			cachedResult = v
			cached = true
		}
	}

	var result string
	if !ctx.declared[name] {
		result = tool.JSONError("本轮未加载该工具，请先搜索可用工具")
		cached = false
	} else if name == tool.KnowledgeName && ctx.ToolPolicy.KnowledgeSearch != nil {
		var refs []map[string]interface{}
		var done bool
		result, refs, done = ctx.ToolPolicy.KnowledgeSearch(parent, call.Function.Arguments)
		ctx.KnowledgeCitations = append(ctx.KnowledgeCitations, refs...)
		if done {
			ctx.ToolPolicy.KnowledgeSearch = nil
			delete(ctx.declared, name)
		}
	} else if name == tool.SearchName {
		query, _ := call.Function.Arguments["query"].(string)
		if strings.TrimSpace(query) == "" || len([]rune(query)) > 256 {
			result = tool.JSONError("请提供 1 至 256 字的搜索关键词")
		} else {
			matches := ctx.ToolPolicy.Hybrid(parent, r.cfg, query, nil)
			names := make([]string, 0, len(matches))
			for _, spec := range matches {
				names = append(names, spec.Name)
			}
			if len(matches) > 0 {
				ctx.discovered = matches
			}
			data, _ := json.Marshal(map[string]interface{}{"tools": names})
			result = string(data)
		}
	} else if ctx.ToolPolicy.AllowsName(name) {
		if cached {
			result = cachedResult
		} else {
			result = tool.ExecuteTool(parent, name, call.Function.Arguments)
		}
	} else {
		result = ctx.ToolPolicy.Rejection(name)
		cached = false
	}
	durationMs := int(time.Since(started).Milliseconds())
	errMsg := toolErrorResult(result)
	if key != "" && errMsg == "" && !cached {
		ctx.SearchCache[key] = result
	}
	return result, errMsg, durationMs, cached
}

type modelTurn struct {
	text      string
	toolCalls []llm.ToolCall
	usage     llm.Usage
	model     string
}

// runLLMTurn 执行一轮模型调用并处理回答/工具分支。
// runLLMTurn 执行一轮模型调用并处理回答/工具分支。
func (r *Runner) runLLMTurn(ctx context.Context, rc *RunContext, out chan<- StreamEvent, allowTools bool) error {
	rc.PendingQuestion = nil
	rc.LastHadToolCall = false

	if err := ctx.Err(); err != nil {
		return err
	}
	turn, err := r.invokeModel(ctx, rc, out, allowTools)
	if ctx.Err() != nil {
		rc.PartialText += turn.text
		return ctx.Err()
	}
	if err != nil {
		return err
	}
	r.recordTurnState(rc, turn)

	// 4a. 没有工具调用：最终回答，保存后结束。
	if len(turn.toolCalls) == 0 {
		rc.FinalText = rc.PartialText + turn.text
		msg := llm.Message{Role: llm.RoleAssistant, Content: rc.FinalText}
		records := messageRecords([]llm.Message{msg}, &turn.usage)
		if len(rc.KnowledgeCitations) > 0 {
			cj, _ := json.Marshal(rc.KnowledgeCitations)
			records[0].Citations = datatypes.JSON(cj)
		}
		_ = r.store.AddChatMessages(rc.SessionID, records)
		return nil
	}

	messages := append(append([]llm.Message{}, rc.Messages...),
		llm.Message{Role: llm.RoleAssistant, Content: turn.text, ToolCalls: turn.toolCalls})
	previousCount := len(rc.Messages)

	// 4b. ask_user。
	var askCall *llm.ToolCall
	if allowTools && (rc.ToolPolicy == nil || (rc.declared["ask_user"] && rc.ToolPolicy.AllowsName("ask_user"))) {
		for i := range turn.toolCalls {
			if turn.toolCalls[i].Function.Name == "ask_user" {
				askCall = &turn.toolCalls[i]
				break
			}
		}
	}
	if askCall != nil {
		askEvent := r.handleAskUser(rc, *askCall, turn.toolCalls, &messages)
		if askEvent != nil {
			r.PersistNewMessages(rc, messages[len(messages)-1:], nil)
			out <- *askEvent
			return nil
		}
		r.PersistNewMessages(rc, messages[previousCount:], &turn.usage)
		rc.Messages = messages
		return nil
	}

	// 4c. 普通工具。
	r.executeToolCalls(ctx, rc, out, &messages, turn)
	rc.Messages = messages
	r.PersistNewMessages(rc, messages[previousCount:], &turn.usage)
	return nil
}

// invokeModel 执行一次模型调用（按运行配置走流式或非流式），汇总为 modelTurn。
func (r *Runner) invokeModel(ctx context.Context, rc *RunContext, out chan<- StreamEvent, allowTools bool) (modelTurn, error) {
	req := llm.Request{Messages: rc.Messages, Temperature: r.cfg.LLMTemperature}
	if rc.PartialText != "" {
		req.Messages = append(append([]llm.Message{}, rc.Messages...), llm.Message{Role: llm.RoleAssistant, Content: rc.PartialText},
			llm.Message{Role: llm.RoleUser, Content: "请从中断处继续，不要重复上文或已完成的操作。"})
	}
	rc.declared = make(map[string]bool)
	if allowTools && rc.ToolPolicy != nil {
		query := rc.Question
		for i := len(rc.Messages) - 1; i >= 0; i-- {
			if rc.Messages[i].Role == llm.RoleUser {
				query = rc.Messages[i].Content
				break
			}
		}
		if !rc.routed {
			rc.primary = rc.ToolPolicy.Hybrid(ctx, r.cfg, query, rc.ToolPolicy.QueryVector)
			rc.routed = true
		}
		specs := rc.ToolPolicy.SelectSpecs(rc.primary, rc.discovered)
		for _, spec := range specs {
			rc.declared[spec.Name] = true
		}
		req.Tools = specsToLLMTools(specs)
	}

	turn := modelTurn{}
	if rc.StreamOutput {
		streamCh, err := r.llmClient.Stream(ctx, req)
		if err != nil {
			return turn, err
		}
		var parts []string
		for event := range streamCh {
			if event.Text != "" {
				parts = append(parts, event.Text)
				out <- StreamEvent{Event: EventRunContent, Data: map[string]interface{}{"delta": event.Text}}
			}
			if len(event.ToolCalls) > 0 {
				turn.toolCalls = event.ToolCalls
			}
			if event.Usage != nil {
				turn.usage = *event.Usage
			}
			if event.Model != "" {
				turn.model = event.Model
			}
		}
		turn.text = strings.Join(parts, "")
		return turn, nil
	}

	resp, err := r.llmClient.Invoke(ctx, req)
	if err != nil {
		return turn, err
	}
	return modelTurn{text: resp.Content, toolCalls: resp.ToolCalls, usage: resp.Usage, model: resp.Model}, nil
}

// recordTurnState 把本轮结果回写运行状态（用量、模型、轮数）并记录 step。
func (r *Runner) recordTurnState(rc *RunContext, turn modelTurn) {
	rc.Usage.InputTokens += turn.usage.InputTokens
	rc.Usage.OutputTokens += turn.usage.OutputTokens
	rc.Usage.TotalTokens += turn.usage.TotalTokens
	if turn.model != "" {
		rc.Model = turn.model
	} else if rc.Model == "" {
		rc.Model = r.configuredModel()
	}
	rc.Turns++
	rc.ToolTurns++
	rc.FinalText = turn.text
	rc.LastHadToolCall = len(turn.toolCalls) > 0

	step := map[string]interface{}{
		"turn": rc.Turns, "text": truncateRun(turn.text, 2000),
		"tokens_in": turn.usage.InputTokens, "tokens_out": turn.usage.OutputTokens,
		"tool_calls": []interface{}{},
	}
	if len(turn.toolCalls) > 0 {
		var calls []map[string]interface{}
		for _, call := range turn.toolCalls {
			calls = append(calls, map[string]interface{}{"id": call.ID, "name": call.Function.Name, "arguments": call.Function.Arguments})
		}
		step["tool_calls"] = calls
	}
	rc.Steps = append(rc.Steps, step)
}

// executeToolCalls 执行全部普通工具调用，发出开始/完成事件并追加工具结果消息。
func (r *Runner) executeToolCalls(ctx context.Context, rc *RunContext, out chan<- StreamEvent, messages *[]llm.Message, turn modelTurn) {
	for _, call := range turn.toolCalls {
		if ctx.Err() != nil {
			*messages = append(*messages, toolMessage(call, "用户已中断，未执行"))
			continue
		}
		out <- StreamEvent{Event: EventToolCallStarted, Data: map[string]interface{}{
			"tool_call_id": call.ID, "tool_name": call.Function.Name,
			"tool_args": jsonArgs(call.Function.Arguments),
		}}
		result, errMsg, durationMs, cached := r.runTool(ctx, rc, call)
		rc.Tools = append(rc.Tools, map[string]interface{}{
			"tool_call_id": call.ID, "name": call.Function.Name,
			"arguments": call.Function.Arguments, "result": truncateRun(result, 4000),
			"error": truncateRun(errMsg, 1000), "duration_ms": durationMs, "cached": cached,
		})
		status := "success"
		errorFlag := false
		if errMsg != "" {
			status = "error"
			errorFlag = true
		}
		out <- StreamEvent{Event: EventToolCallCompleted, Data: map[string]interface{}{
			"tool_call_id": call.ID, "tool_name": call.Function.Name,
			"content": truncateRun(result, 1000), "status": status,
			"error": errorFlag, "error_message": truncateRun(errMsg, 1000),
			"duration_ms": durationMs, "cached": cached,
		}}
		*messages = append(*messages, toolMessage(call, result))
	}
}

func specsToLLMTools(specs []tool.ToolSpec) []llm.Tool {
	var out []llm.Tool
	for _, spec := range specs {
		out = append(out, llm.Tool{
			Type: "function",
			Function: llm.ToolSchema{
				Name: spec.Name, Description: spec.Description, Parameters: spec.Parameters,
			},
		})
	}
	return out
}

func jsonArgs(args map[string]interface{}) string {
	b, _ := json.Marshal(args)
	return string(b)
}

func truncateRun(s string, n int) string {
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[:n])
}

// StreamUntilPause 运行工具循环，直到回答完成、等待用户输入或达到轮数上限。
func (r *Runner) StreamUntilPause(ctx context.Context, rc *RunContext, out chan<- StreamEvent) {
	turnLimit := r.maxToolTurns
	if rc.ToolPolicy != nil && rc.ToolPolicy.ResearchDepth == 6 {
		turnLimit = max(turnLimit, 6)
	}
	for rc.ToolTurns < turnLimit {
		if err := r.runLLMTurn(ctx, rc, out, true); err != nil {
			if ctx.Err() != nil {
				rc.Status = RunStatusInterrupted
				return
			}
			r.failRun(rc, out, err, "模型调用失败")
			return
		}
		if rc.PendingQuestion != nil || !rc.LastHadToolCall {
			break
		}
	}
	if rc.PendingQuestion == nil && rc.ToolTurns >= turnLimit && rc.LastHadToolCall {
		// 达到工具轮数上限：不允许再调用工具，强制生成最终回答。
		rc.Messages = append(rc.Messages, llm.Message{
			Role:    llm.RoleUser,
			Content: "工具调用轮数已达上限,请基于已有信息直接给出最终回答,不要再调用工具。",
		})
		if err := r.runLLMTurn(ctx, rc, out, false); err != nil {
			if ctx.Err() != nil {
				rc.Status = RunStatusInterrupted
				return
			}
			r.failRun(rc, out, err, "模型调用失败")
			return
		}
	}

	if rc.PendingQuestion != nil {
		rc.Status = RunStatusWaitingInput
	} else {
		rc.Status = RunStatusCompleted
		if rc.Persisted {
			_ = r.store.UpdateQuestionRun(rc.RunID, map[string]interface{}{"status": string(RunStatusCompleted)})
		}
	}
	r.PersistRun(rc, true)
}

func (r *Runner) failRun(rc *RunContext, out chan<- StreamEvent, err error, prefix string) {
	rc.Status = RunStatusError
	rc.ErrorMessage = truncateRun(err.Error(), 2000)
	rc.Steps = append(rc.Steps, map[string]interface{}{"error": rc.ErrorMessage})
	if rc.Persisted {
		_ = r.store.UpdateQuestionRun(rc.RunID, map[string]interface{}{"status": string(RunStatusError)})
	}
	r.PersistRun(rc, true)
	out <- ErrorEvent(rc.RunID, prefix, err)
}

// StreamWithErrors 执行剩余流程，统一处理流式错误与完成事件。
func (r *Runner) StreamWithErrors(ctx context.Context, rc *RunContext, out chan<- StreamEvent, errorPrefix string) {
	r.StreamUntilPause(ctx, rc, out)
	if rc.Status == RunStatusCompleted {
		out <- CompletedEvent(rc.RunID, rc.SessionID, rc.FinalText, rc.KnowledgeCitations)
	}
}
