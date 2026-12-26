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
	rc.Status = "completed"
	rc.Steps = append(rc.Steps, map[string]interface{}{
		"type": "medical_safety_block", "reason": prepared.safetyReason,
		"model_called": false, "retrieval_called": false,
	})
	_, _ = s.store.AddChatMessage(rc.SessionID, "assistant", prepared.safetyResponse, datatypes.JSON("[]"), 0, 0, datatypes.JSON("[]"))
	s.runnerRef().PersistRun(rc, false)
}

func (s *ChatService) runnerRef() *runner.Runner {
	return s.runnerRefWith(s.llmClient)
}

// runnerRefWith 用指定模型客户端构造运行器（BYOK 端点使用）。
func (s *ChatService) runnerRefWith(client llm.Client) *runner.Runner {
	return runner.NewRunner(client, s.store, s.cfg)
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
		if prepared.llmClient != nil {
			rn = s.runnerRefWith(prepared.llmClient)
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
	if prepared.llmClient != nil {
		rn = s.runnerRefWith(prepared.llmClient)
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
