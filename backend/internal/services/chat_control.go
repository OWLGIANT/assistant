package services

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"strings"
	"time"

	"github.com/OWLGIANT/assistant/internal/models"
	"github.com/OWLGIANT/assistant/internal/store"
	"github.com/OWLGIANT/assistant/pkg/question"
	"github.com/OWLGIANT/assistant/pkg/runner"
	"gorm.io/datatypes"
)

var errPause = errors.New("用户暂停")
var errStop = errors.New("用户停止")

// 运行中的请求只公开取消函数；模型退出后才发布只读的暂停快照。
type chatRun struct {
	id, user string
	cancel   context.CancelCauseFunc
	paused   *runner.RunContext
	timer    *time.Timer
	done     chan struct{}
}

func busy() error {
	return question.NewFlowError("此会话正在处理其他请求，请刷新后重试", 409)
}

func (s *ChatService) reserve(ctx context.Context, session, runID, user string, previous *chatRun) (context.Context, *chatRun, error) {
	ctx, cancel := context.WithCancelCause(ctx)
	run := &chatRun{id: runID, user: user, cancel: cancel, done: make(chan struct{})}
	var ok bool
	if previous != nil {
		ok = s.runs.CompareAndSwap(session, previous, run)
	} else {
		_, loaded := s.runs.LoadOrStore(session, run)
		ok = !loaded
	}
	if !ok {
		cancel(nil)
		return nil, nil, busy()
	}
	return ctx, run, nil
}

// release 释放会话锁：在运行结束时清理资源，允许该会话接受新请求。
//
// 执行三个清理动作（顺序不能乱）：
// 1. 从 runs map 中删除该会话的运行记录（CompareAndDelete 保证原子性，只删除当前这个 run）
// 2. 取消运行的 context（触发所有监听 ctx.Done() 的 goroutine 退出）
// 3. 关闭 done channel（通知其他等待者：该运行已完全结束）
//
// 为什么用 CompareAndDelete 而不是直接 Delete？
// 防止误删：若运行暂停后被新运行替换（resume 或 stop），直接删除会误删新运行的记录。
// CAS 操作确保只删除传入的这个 run，若 map 中已是其他 run 则删除失败（符合预期）。
//
// 调用时机：
// - 运行正常完成
// - 运行出错中断
// - 用户主动停止
// - 暂停超时自动停止
//
// 释放后，该会话可以接受新的 StreamChat 请求（reserve 才能成功）。
func (s *ChatService) release(session string, run *chatRun) {
	// 从运行池中移除（原子操作，只删除当前这个 run）
	s.runs.CompareAndDelete(session, run)

	// 取消 context：通知所有监听者（模型调用、工具执行等）退出
	run.cancel(nil)

	// 关闭完成信号：通知等待者运行已彻底结束（如 Control 中的 pause/stop 等待）
	close(run.done)
}

// StreamChat 流式对话入口：发起新一轮 LLM 对话并流式返回生成内容。
//
// 核心流程：
// 1. 准入检查：验证用户权限、配额等（PreflightChatAccess）
// 2. 会话锁定：为本次运行分配 runID 并锁定会话资源（reserve），防止并发冲突
// 3. 阻断检查：若会话中有待用户回答的问题（PendingQuestion 非空），拒绝新请求
// 4. 执行对话：构造运行上下文，启动流式生成
//
// PendingQuestion 含义：
// LLM 可通过 ask_user 工具向用户提问（如需要补充信息、确认操作等）。
// 在用户回答之前，该问题会持久化为 pending 状态。此时若用户发送新消息，
// 会破坏对话连贯性，因此必须先拒绝并提示用户回答当前问题（通过 AnswerStream 回答）。
//
// 返回值：
// - 成功：返回 StreamEvent 流式 channel，调用方监听事件即可获取生成内容
// - 失败：返回 nil + error（权限不足、会话忙、有待回答问题等）
func (s *ChatService) StreamChat(ctx context.Context, req ChatRequest) (<-chan runner.StreamEvent, error) {
	// ---------- 准入检查 ----------
	// 验证用户权限、配额、会话访问权限等；不通过直接拒绝
	if err := s.PreflightChatAccess(req); err != nil {
		return nil, err
	}

	// ---------- 会话锁定 ----------
	// 分配本次运行的唯一 ID（runID）；若 SessionID 为空则创建新会话
	runID, session := newRunIDs(req.SessionID)

	// 锁定会话资源：确保同一会话同时只有一个运行在处理（通过 s.runs map + CAS 实现）
	// 锁定失败说明会话正忙（有其他请求在处理），返回 409 冲突错误
	ctx, run, err := s.reserve(ctx, session, runID, req.UserID, nil)
	if err != nil {
		return nil, err
	}

	// ---------- 阻断检查 ----------
	// 若会话中有未回答的问题（LLM 通过 ask_user 工具提出），用户必须先回答才能继续
	// PendingQuestion 返回的是持久化的问题记录（包含问题文本、选项等）
	if req.SessionID != "" {
		pending, err := s.store.PendingQuestion(session)
		if err != nil || pending != nil {
			// 有问题待回答或查询出错：释放锁定的资源，拒绝本次请求
			s.release(session, run)
			if err != nil {
				return nil, err
			}
			// 提示用户先回答当前问题（前端会展示问题 UI，用户需通过 AnswerStream API 回答）
			return nil, question.NewFlowError("请先回答当前问题", 409)
		}
	}

	// ---------- 启动流式对话 ----------
	// 构造运行上下文：包含 runID、sessionID、用户消息等元数据
	// stream=true 表示流式输出；citations、policy 为 nil 时会填充默认值
	rc := s.newRunContext(&req, runID, session, nil, true, nil, nil)

	// streamRun 负责完整的生命周期：准备阶段（配置、消息组装）→ 模型调用 → 持久化
	// 返回的 channel 会异步推送事件（started、content delta、completed 等）
	return s.streamRun(ctx, run, rc, &req), nil
}

func (s *ChatService) AnswerStream(ctx context.Context, id string, answer *question.QuestionAnswer, user string) (<-chan runner.StreamEvent, error) {
	row, err := s.store.GetQuestionRun(id)
	if err != nil || s.validateSessionAccess(row.SessionID, user) != nil {
		return nil, errNotFound("问题不存在")
	}
	ctx, run, err := s.reserve(ctx, row.SessionID, row.RunID, user, nil)
	if err != nil {
		return nil, err
	}
	rc, err := s.PrepareAnswer(id, answer, user)
	if err != nil {
		s.release(row.SessionID, run)
		return nil, err
	}
	return s.streamRun(ctx, run, rc, nil), nil
}

// streamRun 流式执行的完整生命周期：首次对话、回答追问、继续生成三种场景共用。
//
// 参数说明：
// - ctx: 请求上下文（取消时中断执行）
// - run: 会话运行控制对象（包含 cancel 函数、done channel 等）
// - rc: 运行上下文（包含消息、配置、状态等元数据）
// - req: 聊天请求（nil 表示 resume/answer 场景，非 nil 表示首次对话）
//
// 返回值：
// - StreamEvent channel：异步推送事件（started、content delta、completed、paused、stopped、error）
//
// 核心流程：
// 1. 创建事件 channel，启动异步 goroutine 执行
// 2. 准备阶段（req 非 nil 时）：解析配置、检查安全、组装消息、知识库检索
// 3. 执行阶段：调用 LLM 流式生成
// 4. 完成阶段：正常完成 / 暂停 / 停止 / 错误
// 5. 资源清理：关闭 channel、释放会话锁
//
// 三种场景：
// - 首次对话（StreamChat）：req 非 nil，需要完整准备
// - 回答追问（AnswerStream）：req 为 nil，rc 已包含用户回答
// - 继续生成（Control resume）：req 为 nil，rc 从暂停快照恢复
func (s *ChatService) streamRun(ctx context.Context, run *chatRun, rc *runner.RunContext, req *ChatRequest) <-chan runner.StreamEvent {
	// ---------- 创建事件流 ----------
	// 缓冲 32：避免生成速度快于消费速度时阻塞（典型场景：前端渲染慢于 LLM 生成）
	out := make(chan runner.StreamEvent, 32)

	// ---------- 异步执行 ----------
	// 在新 goroutine 中执行完整生命周期，立即返回 channel 给调用方监听事件
	go func() {
		// 保证资源清理：无论正常完成、出错还是中断，都会执行
		defer close(out)                   // 关闭事件流，通知消费者不再有新事件
		defer s.release(rc.SessionID, run) // 释放会话锁，允许新请求进入

		// 发送开始事件：通知前端对话已启动（前端显示 loading 状态）
		out <- runner.StartedEvent(rc.RunID, rc.SessionID, "llm")

		// 创建运行器（使用系统默认 LLM 客户端）
		rn := s.runnerRef()

		// ---------- 准备阶段（首次对话场景）----------
		// req 非 nil：首次对话，需要完整准备（配置、安全检查、消息组装）
		// req 为 nil：resume/answer 场景，rc 已经准备好，直接执行
		if req != nil {
			// 设置保存回调：用户消息保存到数据库后，通知前端（返回 message_id）
			req.onSaved = func(id int64) {
				out <- runner.StreamEvent{Event: "PromptSaved", Data: map[string]interface{}{"id": id}}
			}

			// 1、准备运行：解析模型配置，并在会话分析阶段同时检查安全意图与改写请求。
			// 返回 prepared 包含：模型客户端、历史消息、知识库引用、安全拦截响应等
			prepared, err := s.prepareRun(ctx, req, rc.RunID, rc.SessionID)
			if err != nil {
				// 准备失败（配置错误、权限不足等）：记录错误并推送错误事件
				s.failStream(rn, rc, out, err, "初始化聊天失败")
				return
			}

			// 应用准备结果到运行上下文
			rc.ProviderClient = prepared.llmClient // BYOK 场景的专属客户端（nil 表示用系统默认）
			rc.ToolPolicy = prepared.toolPolicy    // 工具调用策略（哪些工具可用、参数限制等）

			// 安全意图拦截：返回固定提示，不再调用主回答模型。
			if prepared.safetyResponse != "" {
				s.finishSafetyResponse(rc, prepared)
			} else {
				// 2、正常流程：组装消息列表（系统提示 + 历史消息 + 知识库上下文 + 用户当前问题）
				rc.Messages, err = s.initialMessages(ctx, rc.SessionID, prepared, req.UserID)
				if err != nil {
					s.failStream(rn, rc, out, err, "组装消息失败")
					return
				}
				// 知识库引用：检索到的文档片段，用于前端展示"引用来源"
				rc.KnowledgeCitations = prepared.knowledgeCitations
			}
		}

		// ---------- 安全拦截快速返回 ----------
		// 若准备阶段命中安全意图，状态已设为 "completed"，直接推送固定回复。
		if rc.Status == runner.RunStatusCompleted {
			out <- runner.StreamEvent{Event: runner.EventRunContent, Data: map[string]interface{}{"delta": rc.FinalText}}
			out <- runner.CompletedEvent(rc.RunID, rc.SessionID, rc.FinalText, rc.KnowledgeCitations)
			return
		}

		// ---------- 客户端切换模型 ----------
		// 若用户指定了自己的模型端点（ProviderClient 非 nil），用专属客户端替换默认客户端
		if rc.ProviderClient != nil {
			rn = s.runnerRefWith(rc.ProviderClient)
		}

		// ---------- 执行模型调用 ----------
		rc.Status = runner.RunStatusRunning
		// StreamWithErrors：调用 LLM 流式生成，自动推送 content delta 事件到 out channel
		// 内部处理：工具调用、错误重试、问答暂停（ask_user）、token 计数等
		rn.StreamWithErrors(ctx, rc, out, "模型调用失败")

		// ---------- 正常完成分支 ----------
		// Status 不是 "interrupted" 说明正常完成或出错（已在 StreamWithErrors 中处理）
		if rc.Status != runner.RunStatusInterrupted {
			return
		}

		// ---------- 中断处理分支 ----------
		// 到这里说明 ctx 被取消，需要判断是暂停（pause）还是停止（stop）

		// 暂停分支：用户点击"暂停"按钮，或 LLM 通过 ask_user 工具提问
		if errors.Is(context.Cause(ctx), errPause) {
			rc.Status = runner.RunStatusPaused
			rc.ProviderClient = nil // 清空客户端（恢复时需要重新验证配额和权限）

			// 持久化暂停状态：保存当前进度（部分生成内容、messages、工具调用记录等）
			rn.PersistRun(rc, false)

			// 累计已运行时长：resume 时会继续累加（用于计费和性能统计）
			rc.PriorDurationMs += int(time.Since(rc.StartedAt).Milliseconds())

			// 创建暂停快照：用只读数据替换运行中的 run（包含暂停现场 rc）
			snapshot := &chatRun{id: run.id, user: run.user, paused: rc}

			// 设置超时定时器：15 分钟后自动停止（防止用户忘记恢复导致资源泄漏）
			snapshot.timer = time.AfterFunc(question.QuestionTTL, func() {
				// 超时后：尝试锁定会话（用 snapshot 替换，确保没有被其他操作抢占）
				_, stop, err := s.reserve(context.Background(), rc.SessionID, rc.RunID, rc.UserID, snapshot)
				if err != nil {
					return // 锁定失败说明已被其他操作处理（如用户手动 stop），忽略
				}
				defer s.release(rc.SessionID, stop)

				// 保存超时停止状态：复制 rc，保存部分内容，标记为 "stopped"
				stopped := *rc
				stopped.StartedAt = time.Now()
				if err := s.finishStopped(&stopped); err != nil {
					log.Printf("保存超时暂停内容失败: %v", err)
				}
			})

			// 原子替换：将运行中的 run 替换为暂停快照（CAS 保证并发安全）
			s.runs.CompareAndSwap(rc.SessionID, run, snapshot)

			// 推送暂停事件：前端显示"已暂停"状态，展示 resume/stop 按钮
			out <- runner.StreamEvent{Event: "RunPaused", Data: map[string]interface{}{"run_id": run.id}}
			return
		}

		// 停止分支：用户点击"停止"按钮，或超时后自动停止
		// 保存部分生成的内容（PartialText），标记为 "stopped"
		if err := s.finishStopped(rc); err != nil {
			out <- runner.ErrorEvent(run.id, "保存中断内容失败", err)
			return
		}

		// 推送停止事件：前端显示"已停止"，不可恢复
		out <- runner.StreamEvent{Event: "RunStopped", Data: map[string]interface{}{"run_id": run.id}}
	}()

	// 立即返回事件 channel：调用方监听事件即可获取流式内容
	return out
}

func (s *ChatService) finishStopped(rc *runner.RunContext) error {
	rc.Status, rc.FinalText = runner.RunStatusStopped, rc.PartialText
	if rc.Persisted {
		if err := s.store.UpdateQuestionRun(rc.RunID, map[string]interface{}{"status": string(runner.RunStatusStopped)}); err != nil {
			return err
		}
	}
	if rc.PartialText != "" {
		if _, err := s.store.AddChatMessage(rc.SessionID, "assistant", rc.PartialText, datatypes.JSON("[]"), 0, 0, datatypes.JSON("[]")); err != nil {
			return err
		}
	}
	s.runnerRef().PersistRun(rc, false)
	return nil
}

func (s *ChatService) Control(ctx context.Context, session, user, id, action string) (<-chan runner.StreamEvent, error) {
	value, ok := s.runs.Load(session)
	if !ok {
		return nil, busy()
	}
	run := value.(*chatRun)
	if id == "" || run.user != user || run.id != id {
		return nil, busy()
	}
	if run.paused == nil {
		switch action {
		case "pause":
			run.cancel(errPause)
		case "stop":
			run.cancel(errStop)
		default:
			return nil, busy()
		}
		select {
		case <-run.done:
			return nil, nil
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	if action != "resume" && action != "stop" {
		return nil, busy()
	}
	if err := s.validateSessionAccess(session, user); err != nil {
		return nil, err
	}
	rc := *run.paused
	if action == "resume" {
		if err := s.checkUsageQuota(user); err != nil {
			return nil, err
		}
		if rc.ProviderKeyID != 0 {
			client, err := s.clientForProviderKey(rc.ProviderKeyID, user)
			if err != nil {
				return nil, err
			}
			rc.ProviderClient = client
		} else if rc.ModelConfigID != 0 {
			client, err := s.clientForModelConfig(rc.ModelConfigID, user)
			if err != nil {
				return nil, err
			}
			rc.ProviderClient = client
		}
	}
	ctx, next, err := s.reserve(ctx, session, id, user, run)
	if err != nil {
		return nil, err
	}
	run.timer.Stop()
	rc.StartedAt = time.Now()
	if action == "stop" {
		defer s.release(session, next)
		return nil, s.finishStopped(&rc)
	}
	return s.streamRun(ctx, next, &rc, nil), nil
}

func (s *ChatService) ChatState(session, user string) (map[string]interface{}, error) {
	owner, err := s.store.GetChatSession(session, user)
	if err != nil {
		return nil, errNotFound("会话不存在")
	}
	items, err := s.store.ListPrompts(session, user)
	if err != nil {
		return nil, err
	}
	state := map[string]interface{}{"queue": items, "queue_paused": owner.QueuePaused, "status": "idle"}
	last, err := s.store.LastPrompt(session)
	if err != nil {
		return nil, err
	}
	if last != nil {
		state["last_message_id"] = last.ID
	}
	if value, ok := s.runs.Load(session); ok {
		run := value.(*chatRun)
		state["run_id"], state["status"] = run.id, "running"
		if run.paused != nil {
			state["status"], state["partial"] = "paused", run.paused.PartialText
		}
		return state, nil
	}
	q, err := s.store.PendingQuestion(session)
	if err != nil {
		return nil, err
	}
	if q != nil {
		var data question.ChatQuestion
		if err := json.Unmarshal([]byte(q.QuestionJSON), &data); err != nil {
			return nil, err
		}
		state["status"], state["run_id"], state["question"] = "waiting_input", q.RunID, data
	}
	return state, nil
}

func (s *ChatService) SetQueuePaused(session, user string, paused bool) error {
	if err := s.validateSessionAccess(session, user); err != nil {
		return err
	}
	return s.store.SetQueuePaused(session, user, paused)
}

func (s *ChatService) QueuePrompt(req ChatRequest) (*models.QueuedPrompt, error) {
	if err := s.validateSessionAccess(req.SessionID, req.UserID); err != nil {
		return nil, err
	}
	if req.SessionID == "" || strings.TrimSpace(req.Message) == "" {
		return nil, errUnprocessable("请输入消息")
	}
	item := &models.QueuedPrompt{SessionID: req.SessionID, UserID: req.UserID, Message: req.Message, ProviderKeyID: req.ProviderKeyID, ModelConfigID: req.ModelConfigID, DeepResearch: req.DeepResearch, KnowledgeAuto: req.KnowledgeAuto, KnowledgeBaseIDs: req.KnowledgeBaseIDs}
	return item, s.store.EnqueuePrompt(item)
}

func (s *ChatService) SendNext(ctx context.Context, session, user string, id int64) (<-chan runner.StreamEvent, error) {
	owner, err := s.store.GetChatSession(session, user)
	if err != nil {
		return nil, errNotFound("会话不存在")
	}
	if owner.QueuePaused {
		return nil, question.NewFlowError("队列已暂停", 409)
	}
	items, err := s.store.ListPrompts(session, user)
	if err != nil {
		return nil, err
	}
	if len(items) == 0 || items[0].ID != id {
		return nil, busy()
	}
	item := items[0]
	return s.StreamChat(ctx, ChatRequest{QueueID: id, UserID: user, SessionID: session, AgentID: "llm", Message: item.Message, ProviderKeyID: item.ProviderKeyID, ModelConfigID: item.ModelConfigID, DeepResearch: item.DeepResearch, KnowledgeAuto: item.KnowledgeAuto, KnowledgeBaseIDs: item.KnowledgeBaseIDs, Stream: true})
}

func (s *ChatService) Withdraw(ctx context.Context, session, user string, id int64, queued bool) (string, error) {
	if err := s.validateSessionAccess(session, user); err != nil {
		return "", err
	}
	var text string
	var err error
	if queued {
		err = s.store.RemovePrompt(session, user, id)
	} else {
		_, run, reserveErr := s.reserve(ctx, session, "", user, nil)
		if reserveErr != nil {
			return "", reserveErr
		}
		defer s.release(session, run)
		text, err = s.store.WithdrawPrompt(session, user, id)
	}
	if errors.Is(err, store.ErrChatChanged) {
		return "", busy()
	}
	return text, err
}
