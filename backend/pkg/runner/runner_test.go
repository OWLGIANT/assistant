package runner

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/OWLGIANT/assistant/internal/config"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/tool"
	"github.com/google/uuid"
)

// scriptedClient 按脚本顺序返回预设响应的假 LLM 客户端。
type scriptedClient struct {
	responses []llm.Response
	calls     int
}

func (c *scriptedClient) Invoke(ctx context.Context, req llm.Request) (*llm.Response, error) {
	if c.calls >= len(c.responses) {
		return nil, fmt.Errorf("脚本已用尽（第 %d 次调用）", c.calls+1)
	}
	resp := c.responses[c.calls]
	c.calls++
	return &resp, nil
}

func (c *scriptedClient) Stream(ctx context.Context, req llm.Request) (<-chan llm.StreamEvent, error) {
	resp, err := c.Invoke(ctx, req)
	if err != nil {
		return nil, err
	}
	ch := make(chan llm.StreamEvent, 2)
	ch <- llm.StreamEvent{Text: resp.Content, Usage: &resp.Usage, Model: resp.Model}
	close(ch)
	return ch, nil
}

func (c *scriptedClient) Complete(ctx context.Context, prompt, system string) (*llm.Response, error) {
	return c.Invoke(ctx, llm.Request{})
}

func (c *scriptedClient) Close() error { return nil }

func newTestRunner(t *testing.T, responses ...llm.Response) (*Runner, *store.Store) {
	t.Helper()
	cfg := &config.Settings{
		AppName:     "test",
		APIV1Prefix: "/api/v1",
		DatabaseURL: "sqlite://" + filepath.Join(t.TempDir(), "test.db"),
		LLMModel:    "test-model",
	}
	db, err := store.NewStore(cfg)
	if err != nil {
		t.Fatalf("创建测试存储失败: %v", err)
	}
	if err := db.InitDB(); err != nil {
		t.Fatalf("初始化表结构失败: %v", err)
	}
	t.Cleanup(func() { _ = db.Close() })
	client := &scriptedClient{responses: responses}
	return NewRunner(client, db, cfg), db
}

func newRunContext(sessionID string) *RunContext {
	return &RunContext{
		RunID:       uuid.NewString(),
		SessionID:   sessionID,
		UserID:      "user-1",
		Question:    "测试问题",
		Status:      "running",
		SearchCache: map[string]string{},
		Messages:    []llm.Message{llm.UserMessage("测试问题")},
	}
}

// drainEvents 读取事件通道里的全部事件。
func drainEvents(out chan StreamEvent) []StreamEvent {
	var events []StreamEvent
	for len(out) > 0 {
		events = append(events, <-out)
	}
	return events
}

func eventNames(events []StreamEvent) []string {
	names := make([]string, 0, len(events))
	for _, e := range events {
		names = append(names, e.Event)
	}
	return names
}

func assertContains(t *testing.T, names []string, want string) {
	t.Helper()
	for _, n := range names {
		if n == want {
			return
		}
	}
	t.Fatalf("事件序列 %v 中缺少 %s", names, want)
}

// TestStreamUntilPauseDirectAnswer 无工具调用的单轮直答。
func TestStreamUntilPauseDirectAnswer(t *testing.T) {
	rn, db := newTestRunner(t, llm.Response{
		Content: "这是最终答案",
		Usage:   llm.Usage{InputTokens: 10, OutputTokens: 5, TotalTokens: 15},
		Model:   "test-model",
	})

	sess, err := db.EnsureChatSession("sess-direct", "user-1", "")
	if err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}

	rc := newRunContext(sess.ID)
	out := make(chan StreamEvent, 64)
	rn.StreamWithErrors(context.Background(), rc, out, "模型调用失败")

	events := drainEvents(out)
	assertContains(t, eventNames(events), EventRunCompleted)

	if rc.Status != RunStatusCompleted {
		t.Fatalf("状态 = %s, 期望 completed", rc.Status)
	}
	if rc.FinalText != "这是最终答案" {
		t.Fatalf("FinalText = %q, 期望最终答案", rc.FinalText)
	}
	if rc.Turns != 1 {
		t.Fatalf("Turns = %d, 期望 1", rc.Turns)
	}
	if rc.Usage.InputTokens != 10 || rc.Usage.OutputTokens != 5 {
		t.Fatalf("用量未累计: %+v", rc.Usage)
	}

	trace, err := db.GetAgentTrace(rc.RunID)
	if err != nil {
		t.Fatalf("查询轨迹失败: %v", err)
	}
	if trace.Status != "completed" || trace.Answer != "这是最终答案" {
		t.Fatalf("轨迹状态/答案不符: status=%s answer=%q", trace.Status, trace.Answer)
	}
	if trace.TokensIn != 10 || trace.TokensOut != 5 {
		t.Fatalf("轨迹用量不符: in=%d out=%d", trace.TokensIn, trace.TokensOut)
	}

	usage, err := db.GetUsageByRunID(rc.RunID)
	if err != nil {
		t.Fatalf("查询用量失败: %v", err)
	}
	if usage == nil {
		t.Fatal("完成运行应记录用量")
	}
	if usage.TokensIn != 10 || usage.TokensOut != 5 {
		t.Fatalf("用量记录不符: in=%d out=%d", usage.TokensIn, usage.TokensOut)
	}
}

// TestStreamUntilPauseAskUser 模型调用 ask_user：暂停等待输入，恢复后继续到完成。
func TestStreamUntilPauseAskUser(t *testing.T) {
	askArgs := map[string]interface{}{
		"title":       "请选择版本",
		"description": "需要确认目标版本",
		"options": []interface{}{
			map[string]interface{}{"value": "1.0", "label": "1.0"},
			map[string]interface{}{"value": "2.0", "label": "2.0"},
		},
	}
	resumeAnswer := `{"answers":[{"value":"2.0","label":"2.0"}]}`
	rn, db := newTestRunner(t,
		llm.Response{ // 第一轮：发起提问
			ToolCalls: []llm.ToolCall{{
				ID: "call-ask-1", Type: "function",
				Function: llm.ToolFunction{Name: "ask_user", Arguments: askArgs},
			}},
			Usage: llm.Usage{InputTokens: 8, OutputTokens: 4, TotalTokens: 12},
		},
		llm.Response{ // 恢复轮：给出最终回答
			Content: "好的，按 2.0 版本回答",
			Usage:   llm.Usage{InputTokens: 6, OutputTokens: 3, TotalTokens: 9},
		},
	)

	sess, err := db.EnsureChatSession("sess-ask", "user-1", "")
	if err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}

	rc := newRunContext(sess.ID)
	out := make(chan StreamEvent, 64)
	rn.StreamWithErrors(context.Background(), rc, out, "模型调用失败")
	drainEvents(out)

	if rc.Status != RunStatusWaitingInput {
		t.Fatalf("状态 = %s, 期望 waiting_input", rc.Status)
	}
	if rc.PendingQuestion == nil {
		t.Fatal("应产生待回答问题")
	}
	if rc.QuestionCount != 1 {
		t.Fatalf("QuestionCount = %d, 期望 1", rc.QuestionCount)
	}

	// 暂停点已持久化，状态 pending。
	questionID := rc.PendingQuestion.QuestionID
	qr, err := db.GetQuestionRun(questionID)
	if err != nil {
		t.Fatalf("查询问题运行失败: %v", err)
	}
	if qr == nil || qr.Status != "pending" {
		t.Fatalf("问题运行应保存为 pending: %+v", qr)
	}

	// 恢复：把工具结果追加进消息后继续运行。
	rc.Messages = append(rc.Messages, llm.Message{
		Role: llm.RoleTool, Content: resumeAnswer, ToolCallID: "call-ask-1", Name: "ask_user",
	})
	rc.PendingQuestion = nil
	rc.LastHadToolCall = true
	out2 := make(chan StreamEvent, 64)
	rn.StreamWithErrors(context.Background(), rc, out2, "模型调用失败")
	events := drainEvents(out2)
	assertContains(t, eventNames(events), EventRunCompleted)

	if rc.Status != RunStatusCompleted {
		t.Fatalf("恢复后状态 = %s, 期望 completed", rc.Status)
	}
	if rc.FinalText != "好的，按 2.0 版本回答" {
		t.Fatalf("FinalText = %q", rc.FinalText)
	}
	if rc.Turns != 2 {
		t.Fatalf("Turns = %d, 期望 2", rc.Turns)
	}
	// 用量跨两轮累计：8+6=14, 4+3=7。
	if rc.Usage.InputTokens != 14 || rc.Usage.OutputTokens != 7 {
		t.Fatalf("用量未跨轮累计: %+v", rc.Usage)
	}

	// 暂停点应标记为 completed。
	updated, err := db.GetQuestionRun(questionID)
	if err != nil {
		t.Fatalf("查询问题运行失败: %v", err)
	}
	if updated.Status != "completed" {
		t.Fatalf("恢复后问题运行状态 = %s, 期望 completed", updated.Status)
	}
}

// TestStreamUntilPauseToolLoopExhausted 工具轮数耗尽后强制生成最终回答。
func TestStreamUntilPauseToolLoopExhausted(t *testing.T) {
	toolCall := llm.ToolCall{
		ID: "call-search", Type: "function",
		Function: llm.ToolFunction{Name: "web_search", Arguments: map[string]interface{}{"query": "golang"}},
	}
	responses := []llm.Response{
		{ToolCalls: []llm.ToolCall{toolCall}, Usage: llm.Usage{InputTokens: 5, OutputTokens: 2}},
		{ToolCalls: []llm.ToolCall{toolCall}, Usage: llm.Usage{InputTokens: 5, OutputTokens: 2}},
		{ToolCalls: []llm.ToolCall{toolCall}, Usage: llm.Usage{InputTokens: 5, OutputTokens: 2}},
		{ToolCalls: []llm.ToolCall{toolCall}, Usage: llm.Usage{InputTokens: 5, OutputTokens: 2}},
		{Content: "基于已有信息的最终回答", Usage: llm.Usage{InputTokens: 4, OutputTokens: 9}},
	}
	rn, db := newTestRunner(t, responses...)

	// 停用 web_search，避免测试触发真实网络请求；模型会收到拒绝结果并继续调用。
	policy := tool.NewPolicy()
	policy.Overrides[[2]string{string(tool.ScopeTool), "web_search"}] = false

	sess, err := db.EnsureChatSession("sess-loop", "user-1", "")
	if err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}

	rc := newRunContext(sess.ID)
	rc.ToolPolicy = policy
	out := make(chan StreamEvent, 64)
	rn.StreamWithErrors(context.Background(), rc, out, "模型调用失败")
	events := drainEvents(out)
	assertContains(t, eventNames(events), EventRunCompleted)

	if rc.Status != RunStatusCompleted {
		t.Fatalf("状态 = %s, 期望 completed", rc.Status)
	}
	if rc.FinalText != "基于已有信息的最终回答" {
		t.Fatalf("FinalText = %q", rc.FinalText)
	}
	// 4 轮工具 + 1 轮强制直答。
	if rc.Turns != 5 {
		t.Fatalf("Turns = %d, 期望 5", rc.Turns)
	}
	if rc.LastHadToolCall {
		t.Fatal("最后一轮不应再发起工具调用")
	}

	trace, err := db.GetAgentTrace(rc.RunID)
	if err != nil {
		t.Fatalf("查询轨迹失败: %v", err)
	}
	if trace.Status != "completed" {
		t.Fatalf("轨迹状态 = %s", trace.Status)
	}
	if string(trace.Tools) == "" || string(trace.Tools) == "[]" {
		t.Fatal("轨迹应记录工具调用")
	}
}

// TestRunErrorEvent 模型调用失败时发出 RunError 并落库错误状态。
func TestRunErrorEvent(t *testing.T) {
	rn, db := newTestRunner(t) // 无脚本：第一次调用即报错
	sess, err := db.EnsureChatSession("sess-err", "user-1", "")
	if err != nil {
		t.Fatalf("创建会话失败: %v", err)
	}

	rc := newRunContext(sess.ID)
	out := make(chan StreamEvent, 64)
	rn.StreamWithErrors(context.Background(), rc, out, "模型调用失败")
	events := drainEvents(out)
	assertContains(t, eventNames(events), EventRunError)

	if rc.Status != RunStatusError {
		t.Fatalf("状态 = %s, 期望 error", rc.Status)
	}
	trace, err := db.GetAgentTrace(rc.RunID)
	if err != nil {
		t.Fatalf("查询轨迹失败: %v", err)
	}
	if trace.Status != "error" {
		t.Fatalf("轨迹状态 = %s, 期望 error", trace.Status)
	}
}

func TestDynamicDiscovery(t *testing.T) {
	tool.RegisterBuiltin(nil)
	client := &scriptedClient{responses: make([]llm.Response, 2)}
	rn := NewRunner(client, nil, &config.Settings{})
	rc := newRunContext("discovery")
	rc.ToolPolicy = tool.NewPolicy()
	ctx := context.Background()
	if _, err := rn.invokeModel(ctx, rc, nil, true); err != nil {
		t.Fatal(err)
	}
	if !rc.declared[tool.SearchName] || rc.declared["sandbox_status"] {
		t.Fatal(rc.declared)
	}
	call := llm.ToolCall{Function: llm.ToolFunction{Name: tool.SearchName, Arguments: map[string]interface{}{"query": "沙箱状态"}}}
	_, msg, _, _ := rn.runTool(ctx, rc, call)
	if msg != "" || len(rc.discovered) == 0 || rc.discovered[0].Name != "sandbox_status" {
		t.Fatalf("搜索失败 %s %v", msg, rc.discovered)
	}
	if rc.declared["sandbox_status"] {
		t.Fatal("补查工具不应在同一轮生效")
	}
	if _, err := rn.invokeModel(ctx, rc, nil, true); err != nil {
		t.Fatal(err)
	}
	if !rc.declared["sandbox_status"] {
		t.Fatal(rc.declared)
	}
	rc.ToolPolicy.Overrides[[2]string{"service", "sandbox"}] = false
	if rc.ToolPolicy.AllowsName("sandbox_status") {
		t.Fatal("停用后仍允许调用")
	}
	for _, spec := range rc.ToolPolicy.SelectSpecs(nil, rc.discovered) {
		if spec.Name == "sandbox_status" {
			t.Fatal("停用后仍加载")
		}
	}
}

func TestKnowledgeToolBudgetAndCitations(t *testing.T) {
	rc := newRunContext("hops")
	rc.ToolPolicy = tool.NewPolicy()
	calls := 0
	rc.ToolPolicy.KnowledgeSearch = func(ctx context.Context, args map[string]any) (string, []map[string]any, bool) {
		calls++
		return "新证据", []map[string]any{{"document_id": 12}}, true
	}
	rn := NewRunner(&scriptedClient{responses: make([]llm.Response, 2)}, nil, &config.Settings{})
	ctx := context.Background()
	if _, err := rn.invokeModel(ctx, rc, nil, true); err != nil {
		t.Fatal(err)
	}
	call := llm.ToolCall{Function: llm.ToolFunction{Name: tool.KnowledgeName, Arguments: map[string]any{"query": "公司负责人"}}}
	rn.runTool(ctx, rc, call)
	rn.runTool(ctx, rc, call)
	if _, err := rn.invokeModel(ctx, rc, nil, true); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(rc.KnowledgeCitations) != 1 || rc.declared[tool.KnowledgeName] {
		t.Fatalf("calls=%d refs=%v", calls, rc.KnowledgeCitations)
	}
}
