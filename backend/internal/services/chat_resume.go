package services

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/services/question"
	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/rag"
	"github.com/OWLGIANT/assistant/pkg/runner"
	"gorm.io/datatypes"
)

// ---------- 答题恢复（对齐 question_run.py）----------

// ---------- 答题恢复（对齐 question_run.py）----------

// PrepareAnswer 校验归属并原子抢占问题，返回可恢复的运行上下文。
// 只有提出该问题的用户（userID）才能作答。
func (s *ChatService) PrepareAnswer(questionID string, answer *question.QuestionAnswer, requesterID string) (*runner.RunContext, error) {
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

	// 问题所属用户：优先取轨迹记录，缺失时回退到会话归属。
	ownerID := ""
	trace, _ := s.store.GetAgentTrace(row.RunID)
	if trace != nil {
		ownerID = trace.UserID
	}
	if ownerID == "" {
		if chatSession, sessErr := s.store.GetChatSessionByID(row.SessionID); sessErr == nil {
			ownerID = chatSession.UserID
		}
	}
	if ownerID == "" || ownerID != requesterID {
		return nil, question.NewFlowError("问题不存在", 404)
	}
	userID := ownerID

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
