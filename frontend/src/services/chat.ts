/** 聊天接口:新对话与问题作答,统一解析 SSE 事件流。 */

import { env } from '@/config/env'
import { authHeaders, handleUnauthorized, request } from '@/services/http'
import type {
  ChatHistoryMessage,
  ChatRunOutput,
  ChatSessionSummary,
} from '@/types/chat'
import type { QuestionAnswer, QuestionRequestedData } from '@/types/question'

export class ChatRequestError extends Error {
  readonly status: number

  constructor(message: string, status: number) {
    super(message)
    this.name = 'ChatRequestError'
    this.status = status
  }
}

export interface StreamHandlers {
  onStarted?: (data: { run_id: string; session_id: string }) => void
  onSaved?: (id: number) => void
  onInterrupted?: (status: 'paused' | 'stopped') => void
  onDelta: (delta: string) => void
  onQuestion?: (data: QuestionRequestedData) => void
  onToolStarted?: (data: { tool_name: string }) => void
  onToolCompleted?: (data: { tool_name: string; error: boolean }) => void
  onCompleted?: (data: {
    run_id: string
    session_id: string
    content: string
    citations?: import('@/types/chat').ChatCitation[]
  }) => void
  onError?: (data: { run_id: string; message: string }) => void
}

/** 解析 SSE 文本缓冲,按 event/data 帧分发,并保留跨 chunk 的残帧。 */
function consumeSseBuffer(buffer: string, handlers: StreamHandlers): string {
  const frames = buffer.replace(/\r\n/g, '\n').split('\n\n')
  const rest = frames.pop() ?? ''

  for (const frame of frames) {
    let event = ''
    let data = ''
    for (const line of frame.split('\n')) {
      if (line.startsWith('event: ')) event = line.slice(7).trim()
      if (line.startsWith('data: ')) data += line.slice(6)
    }
    if (event === '' || data === '') continue

    let payload: Record<string, unknown>
    try {
      payload = JSON.parse(data)
    } catch {
      throw new Error('对话数据格式异常，请刷新后重试')
    }
    if (event === 'RunStarted') {
      handlers.onStarted?.(payload as { run_id: string; session_id: string })
    } else if (event === 'PromptSaved') {
      handlers.onSaved?.(Number(payload.id))
    } else if (event === 'RunContent') {
      handlers.onDelta(String(payload.delta ?? ''))
    } else if (event === 'QuestionRequested') {
      handlers.onQuestion?.(payload as unknown as QuestionRequestedData)
    } else if (event === 'ToolCallStarted') {
      handlers.onToolStarted?.(payload as { tool_name: string })
    } else if (event === 'ToolCallCompleted') {
      handlers.onToolCompleted?.(payload as { tool_name: string; error: boolean })
    } else if (event === 'RunCompleted') {
      handlers.onCompleted?.(
        payload as unknown as {
          run_id: string
          session_id: string
          content: string
        },
      )
    } else if (event === 'RunPaused' || event === 'RunStopped') {
      handlers.onInterrupted?.(event === 'RunPaused' ? 'paused' : 'stopped')
    } else if (event === 'RunError') {
      handlers.onError?.(payload as { run_id: string; message: string })
    }
  }
  return rest
}

/** 发起 SSE POST;HTTP 错误在读取流之前抛出。 */
export async function postSse(
  path: string,
  body: unknown,
  handlers: StreamHandlers,
): Promise<void> {
  const response = await fetch(`${env.apiBaseUrl.replace(/\/$/, '')}${path}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      Accept: 'text/event-stream',
      ...authHeaders(),
    },
    body: JSON.stringify(body),
  })
  handleUnauthorized(response.status)
  if (!response.ok || !response.body) {
    let detail = `HTTP ${response.status}`
    try {
      const payload = (await response.json()) as { detail?: unknown }
      if (typeof payload.detail === 'string') detail = payload.detail
    } catch {
      // 非 JSON 错误响应保留 HTTP 状态文案
    }
    throw new ChatRequestError(detail, response.status)
  }

  const reader = response.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  for (;;) {
    const { done, value } = await reader.read()
    if (done) break
    buffer = consumeSseBuffer(buffer + decoder.decode(value, { stream: true }), handlers)
  }
  consumeSseBuffer(buffer + '\n\n', handlers)
}

/** 查询当前用户的历史会话，按后端返回的最近更新时间排序。 */
export async function listChatSessions(
  userId: string,
): Promise<ChatSessionSummary[]> {
  const query = new URLSearchParams({ user_id: userId })
  const data = await request<{ items: ChatSessionSummary[] }>(
    `/v1/chat/sessions?${query.toString()}`,
  )
  return data.items
}

/** 查询某个会话的可见历史消息。 */
export async function listChatMessages(
  sessionId: string,
  userId: string,
): Promise<ChatHistoryMessage[]> {
  const query = new URLSearchParams({ user_id: userId })
  const data = await request<{ session_id: string; items: ChatHistoryMessage[] }>(
    `/v1/chat/sessions/${encodeURIComponent(sessionId)}/messages?${query.toString()}`,
  )
  return data.items
}

/** 流式新对话:session_id 由后端在 RunStarted 中返回并由调用方保存。 */
export async function streamChat(
  message: string,
  sessionId: string,
  handlers: StreamHandlers,
  userId = '',
  knowledgeBaseIds?: number[] | null,
  providerKeyId?: number,
  modelConfigId?: number,
  deepResearch = false,
): Promise<void> {
  await postSse(
    '/v1/chat/run',
    {
      message,
      session_id: sessionId,
      user_id: userId,
      knowledge_base_ids: knowledgeBaseIds, knowledge_auto: knowledgeBaseIds === undefined, deep_research: deepResearch,
      provider_key_id: providerKeyId,
      model_config_id: modelConfigId,
      stream: true,
    },
    handlers,
  )
}

/** 提交问题答案并接收 Agent 续跑事件。 */
export async function answerQuestionStream(
  questionId: string,
  answer: QuestionAnswer,
  handlers: StreamHandlers,
): Promise<void> {
  await postSse(
    `/v1/chat/questions/${encodeURIComponent(questionId)}/answer`,
    { ...answer, stream: true },
    handlers,
  )
}

/** 非流式对话:POST /v1/chat/run (stream=false)。 */
export async function runChat(
  message: string,
  sessionId = '',
  userId = '',
  knowledgeBaseIds?: number[] | null,
  providerKeyId?: number,
  modelConfigId?: number,
  deepResearch = false,
): Promise<ChatRunOutput> {
  return request<ChatRunOutput>('/v1/chat/run', {
    method: 'POST',
    body: {
      message,
      session_id: sessionId,
      user_id: userId,
      knowledge_base_ids: knowledgeBaseIds, knowledge_auto: knowledgeBaseIds === undefined, deep_research: deepResearch,
      provider_key_id: providerKeyId,
      model_config_id: modelConfigId,
      stream: false,
    },
  })
}

/** 删除单个会话。 */
export async function deleteChatSession(
  sessionId: string,
  userId: string,
): Promise<{ success: boolean }> {
  const query = new URLSearchParams({ user_id: userId })
  return request<{ success: boolean }>(
    `/v1/chat/sessions/${encodeURIComponent(sessionId)}?${query.toString()}`,
    { method: 'DELETE' },
  )
}

/** 批量删除会话。 */
export async function deleteChatSessionsBatch(
  sessionIds: string[],
  userId: string,
): Promise<{ deleted_count: number }> {
  return request<{ deleted_count: number }>('/v1/chat/sessions/delete', {
    method: 'POST',
    body: {
      session_ids: sessionIds,
      user_id: userId,
    },
  })
}
