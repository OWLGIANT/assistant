package services

import (
	"encoding/json"
	"time"

	"github.com/OWLGIANT/assistant/pkg/llm"
	"github.com/OWLGIANT/assistant/pkg/question"
	"github.com/OWLGIANT/assistant/pkg/runner"
)

// PrepareAnswer 校验归属并原子抢占问题，返回可恢复的运行上下文。
// 只有提出该问题的用户（userID）才能作答。
func (s *ChatService) PrepareAnswer(questionID string, answer *question.QuestionAnswer, requesterID string) (*runner.RunContext, error) {
	row, err := s.store.GetQuestionRun(questionID)
	if err != nil {
		return nil, question.NewFlowError("问题不存在", 404)
	}
	userID := requesterID
	_, sessErr := s.store.GetChatSession(row.SessionID, userID)
	if userID == "" || sessErr != nil {
		return nil, question.NewFlowError("问题不存在", 404)
	}
	trace, _ := s.store.GetAgentTrace(row.RunID)
	if trace != nil && trace.UserID != userID {
		return nil, question.NewFlowError("问题不存在", 404)
	}
	if row.Status != string(question.StatusPending) {
		return nil, question.NewFlowError("问题已回答或已失效,请勿重复提交", 409)
	}
	if question.IsExpired(row.ExpiresAt) {
		_ = s.store.UpdateQuestionRun(row.RunID, map[string]interface{}{"status": string(question.StatusExpired)})
		return nil, question.NewFlowError("问题已过期,请重新发起对话", 410)
	}

	var q question.Checkpoint
	if err := json.Unmarshal([]byte(row.QuestionJSON), &q); err != nil {
		return nil, question.NewFlowError("问题数据损坏", 422)
	}
	if err := question.ValidateAnswer(&q.ChatQuestion, answer); err != nil {
		return nil, err
	}

	messages, err := question.DeserializeMessages(row.MessagesJSON)
	if err != nil {
		return nil, question.NewFlowError("暂停点消息损坏", 422)
	}
	messages = question.AppendAnswerToMessages(messages, row.ToolCallID, question.AnswerToolPayload(answer))

	var client llm.Client
	if q.ProviderKeyID != 0 {
		client, err = s.clientForProviderKey(q.ProviderKeyID, userID)
		if err != nil {
			return nil, err
		}
	} else if q.ModelConfigID != 0 {
		client, err = s.clientForModelConfig(q.ModelConfigID, userID)
		if err != nil {
			return nil, err
		}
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

	rc := &runner.RunContext{
		RunID: row.RunID, SessionID: row.SessionID, Messages: messages,
		Turns: row.Turns, ToolTurns: row.Turns, QuestionCount: row.QuestionCount,
		StreamOutput: true, LastHadToolCall: true, Persisted: true,
		ProviderKeyID: q.ProviderKeyID, ModelConfigID: q.ModelConfigID, ProviderClient: client,
		UserID: userID, ToolPolicy: s.loadPolicy(userID),
		StartedAt: time.Now(), SearchCache: map[string]string{},
	}
	var state researchState
	if len(q.Research) > 0 && json.Unmarshal(q.Research, &state) == nil && state.Queries != nil && state.Evidence != nil && state.Hops < state.Limit && state.Limit <= 6 && s.retriever.GetRetrievalSettings(userID).KnowledgeEnabled {
		s.attachSearch(rc.ToolPolicy, userID, state)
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

	rn := s.runnerRef()
	rn.PersistNewMessages(rc, messages[len(messages)-1:], nil)
	_ = s.store.UpdateQuestionRun(row.RunID, map[string]interface{}{
		"status": string(runner.RunStatusRunning), "messages_json": question.SerializeMessages(messages),
	})
	return rc, nil
}
