import { createId } from '@/lib/id'
import { answerQuestionStream, ChatRequestError, streamChat, type StreamHandlers } from '@/services/chat'
import { continueStream, readControl } from '@/services/chatControl'
import { useChatStore } from '@/store/chatStore'
import type { ChatControl, ChatMessage, QueuedPrompt } from '@/types/chat'
import type { QuestionAnswer, QuestionState } from '@/types/question'

type RunInput =
  | { kind: 'send'; deepResearch?: boolean; text: string; user: string; bases?: number[] | null; provider?: number; modelConfig?: number }
  | { kind: 'answer'; messageId: string; question: QuestionState; answer: QuestionAnswer }
  | { kind: 'next'; item: QueuedPrompt }
  | { kind: 'resume' }

export function conversation(id: string) {
  return useChatStore.getState().conversations.find((item) => item.id === id)
}

function message(role: 'user' | 'assistant', content: string): ChatMessage {
  return { id: createId(), role, content, status: 'completed', createdAt: new Date().toISOString() }
}

function pending(data: QuestionState['data'], runId: string): QuestionState {
  return { data: { ...data, options: data.options ?? [] }, runId, status: 'pending', selectedValues: [], customText: '' }
}

export function updateControl(id: string, patch: Partial<ChatControl>) {
  const current = conversation(id)?.control
  useChatStore.getState().patchConversation(id, { control: { status: 'idle', queue: [], ...current, ...patch } })
}

// 历史消息不包含工具调用。重新进入会话时从服务端恢复待答问题和暂停内容。
export async function syncControl(id: string) {
  const before = conversation(id)
  if (!before?.backendSessionId || before.streaming) return
  const state = await readControl(before.backendSessionId)
  const current = conversation(id)
  if (!current || current.streaming || current.control !== before.control) return
  const store = useChatStore.getState()
  store.patchConversation(id, { control: state })
  const waiting = current.messages.find((m) => m.question && ['pending', 'failed'].includes(m.question.status))
  if (waiting && waiting.question?.data.question_id !== state.question?.question_id) {
    store.updateQuestion(id, waiting.id, { status: 'expired' })
  }
  if (state.question && waiting?.question?.data.question_id !== state.question.question_id) {
    store.appendMessage(id, { ...message('assistant', ''), question: pending(state.question, state.run_id!) })
  }
  const paused = current.messages.find((m) => m.status === 'paused')
  if (paused && state.status === 'idle') store.updateMessage(id, paused.id, { status: 'stopped' })
  if (state.status === 'paused' && !paused) {
    store.appendMessage(id, { ...message('assistant', state.partial ?? ''), status: 'paused' })
  }
}

export function errorText(error: unknown) {
  return error instanceof Error ? error.message : '网络异常，请稍后重试'
}

// 所有入口共享流事件处理；以会话 ID 定位更新，切换页面不会把回答写入另一个会话。
export async function runChatTurn(id: string, input: RunInput) {
  const current = conversation(id)
  if (!current || current.streaming) return
  const session = current.backendSessionId ?? ''
  const store = useChatStore.getState()
  const patch = (change: Parameters<typeof store.patchConversation>[1]) => store.patchConversation(id, change)
  patch({ streaming: true, controlError: '', toolHint: '' })
  const paused = input.kind === 'resume' ? current.messages.find((m) => m.status === 'paused') : undefined
  const assistant = paused ?? message('assistant', '')
  if (input.kind === 'send' || input.kind === 'next') updateControl(id, { last_message_id: undefined, run_id: undefined })
  let started = false
  let ended = false
  let saved = false
  let content = assistant.content
  const update = (change: Partial<ChatMessage>) => store.updateMessage(id, assistant.id, change)
  function begin() {
    if (started) return
    started = true
    if (input.kind === 'answer') {
      const { question, answer, messageId } = input
      const labels = answer.selected_values.map((v) => question.data.options.find((o) => o.value === v)?.label ?? v)
      store.updateQuestion(id, messageId, {
        status: answer.skipped ? 'skipped' : 'answered', submittedAnswer: answer, error: undefined,
      })
      store.appendMessage(id, { ...message('user', answer.skipped ? '跳过问题' : [...labels, answer.custom_text].filter(Boolean).join('；')), isAnswer: true })
    } else if (input.kind === 'send' || input.kind === 'next') {
      store.appendMessage(id, message('user', input.kind === 'send' ? input.text : input.item.message))
    }
    if (paused) update({ status: 'streaming' })
    else store.appendMessage(id, { ...assistant, status: 'streaming' })
  }

  function fail(reason: string) {
    ended = true
    patch({ queueHeld: true, controlError: reason })
    if (started) update({ status: 'error', error: reason })
    if (!paused || started) updateControl(id, { status: 'idle' })
  }
  const handlers: StreamHandlers = {
    onSaved: (messageId) => {
      saved = true
      begin()
      const queue = conversation(id)?.control?.queue ?? []
      updateControl(id, { last_message_id: messageId, queue: input.kind === 'next' ? queue.filter((q) => q.id !== input.item.id) : queue })
    },
    onStarted: ({ session_id, run_id }) => {
      if (input.kind === 'answer' || input.kind === 'resume') begin()
      store.setBackendSessionId(id, session_id)
      updateControl(id, {
        status: 'running', run_id, question: undefined,
        last_message_id: input.kind === 'send' || input.kind === 'next' ? undefined : current.control?.last_message_id,
      })
    },
    onDelta: (delta) => { begin(); content += delta; update({ content }) },
    onToolStarted: ({ tool_name }) => patch({ toolHint: `正在调用 ${tool_name}…` }),
    onToolCompleted: () => patch({ toolHint: '' }),
    onQuestion: ({ run_id, question }) => {
      begin()
      ended = true
      update({ status: 'completed', question: pending(question, run_id) })
      updateControl(id, { status: 'waiting_input', question, run_id })
    },
    onInterrupted: (status) => {
      ended = true
      update({ status })
      updateControl(id, { status: status === 'paused' ? 'paused' : 'idle' })
    },
    onCompleted: (result) => {
      begin()
      ended = true
      update({ content: content || result.content, status: 'completed', citations: result.citations ?? [] })
      updateControl(id, { status: 'idle' })
    },
    onError: ({ message }) => fail(message),
  }

  try {
    if (input.kind === 'send') {
      patch({ draft: '', queueHeld: false })
      await streamChat(input.text, session, handlers, input.user, input.bases, input.provider, input.modelConfig, input.deepResearch)
    } else if (input.kind === 'answer') {
      store.updateQuestion(id, input.messageId, { status: 'submitting', error: undefined })
      await answerQuestionStream(input.question.data.question_id, input.answer, handlers)
    } else {
      await continueStream(session, input.kind, handlers, current.control?.run_id, input.kind === 'next' ? input.item.id : undefined)
    }
    if (!ended) throw new Error('连接已中断，请检查会话状态')
  } catch (error) {
    if (input.kind === 'answer' && !started) {
      const expired = error instanceof ChatRequestError && [404, 409, 410].includes(error.status)
      store.updateQuestion(id, input.messageId, { status: expired ? 'expired' : 'failed', error: errorText(error) })
      if (expired) updateControl(id, { status: 'idle', question: undefined })
    } else {
      fail(errorText(error))
    }
  } finally {
    if (!saved && !started && input.kind === 'send' && !conversation(id)?.draft) patch({ draft: input.text })
    patch({ streaming: false, toolHint: '' })
    try {
      await syncControl(id)
    } catch (error) {
      patch({ controlError: errorText(error), queueHeld: true })
    }
  }
}
