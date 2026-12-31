package services

import (
	"context"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/runner"
	"github.com/OWLGIANT/assistant/pkg/tool"
	"gorm.io/datatypes"
)

// ---------- 流式与非流式入口 ----------

// finishSafetyResponse 持久化确定性安全回复；不调用模型、工具或知识库检索。
func (s *ChatService) finishSafetyResponse(rc *runner.RunContext, prepared *preparedRun) {
	rc.FinalText = prepared.safetyResponse
	rc.Status = runner.RunStatusCompleted
	rc.Steps = append(rc.Steps, map[string]interface{}{
		"type": "sensitive_content_block", "reason": prepared.safetyReason,
		"model_called": false, "retrieval_called": false,
	})
	_, _ = s.store.AddChatMessage(rc.SessionID, "assistant", prepared.safetyResponse, datatypes.JSON("[]"), 0, 0, datatypes.JSON("[]"))
	s.runnerRef().PersistRun(rc, false)
}

// runnerRef 用服务默认的模型客户端构造运行器。
func (s *ChatService) runnerRef() *runner.Runner {
	return s.runnerRefWith(s.llmClient)
}

// runnerRefWith 用指定模型客户端构造运行器（BYOK 端点使用）。
func (s *ChatService) runnerRefWith(client llm.Client) *runner.Runner {
	return runner.NewRunner(client, s.store, s.cfg)
}

// newRunContext 构造一次运行的上下文；citations / policy 为 nil 时填默认值。
func (s *ChatService) newRunContext(req *ChatRequest, runID, sessionID string, messages []llm.Message, stream bool, citations []map[string]interface{}, policy *tool.Policy) *runner.RunContext {
	if citations == nil {
		citations = []map[string]interface{}{}
	}
	if policy == nil {
		policy = tool.NewPolicy()
	}
	return &runner.RunContext{
		RunID: runID, SessionID: sessionID, Messages: messages,
		StreamOutput: stream, ProviderKeyID: req.ProviderKeyID, ModelConfigID: req.ModelConfigID, UserID: req.UserID, Question: req.Message,
		StartedAt: time.Now(), KnowledgeCitations: citations, ToolPolicy: policy,
		SearchCache: map[string]string{},
	}
}

// failStream 记录失败状态并持久化，随后向流写入一条错误事件。
func (s *ChatService) failStream(rn *runner.Runner, rc *runner.RunContext, out chan<- runner.StreamEvent, err error, prefix string) {
	rc.Status = runner.RunStatusError
	rc.ErrorMessage = err.Error()
	rc.Steps = append(rc.Steps, map[string]interface{}{"error": rc.ErrorMessage})
	rn.PersistRun(rc, true)
	out <- runner.ErrorEvent(rc.RunID, prefix, err)
}

// ChatOnce 非流式新对话；遇到 ask_user 返回 waiting_input + question。
func (s *ChatService) ChatOnce(ctx context.Context, req ChatRequest) (map[string]interface{}, error) {
	runID, sessionID := newRunIDs(req.SessionID)
	if err := s.validateSessionAccess(req.SessionID, req.UserID); err != nil {
		return nil, err
	}
	ctx, run, err := s.reserve(ctx, sessionID, runID, req.UserID, nil)
	if err != nil {
		return nil, err
	}
	defer s.release(sessionID, run)
	if pending, err := s.store.PendingQuestion(sessionID); err != nil {
		return nil, err
	} else if pending != nil {
		return nil, busy()
	}
	rn := s.runnerRef()
	rc := s.newRunContext(&req, runID, sessionID, nil, false, nil, nil)

	// 准备阶段与流式入口一致：配置解析，失败直接返回错误。
	prepared, err := s.prepareRun(ctx, &req, runID, sessionID)
	if err != nil {
		return nil, err
	}
	// BYOK（用户自带 Key/端点）时改用其专属模型客户端。
	if prepared.llmClient != nil {
		rn = s.runnerRefWith(prepared.llmClient)
	}
	// 命中内容安全拦截：直接返回确定性回复，不调用模型/工具/知识库。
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

	// 复用流式执行（StreamUntilPause 在 ask_user 等暂停点返回），同步收集内容分片。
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
	// 模型请求补充信息：返回等待用户输入状态及问题。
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
	// 正常完成：返回最终回复、引用及 token 用量。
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
