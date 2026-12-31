import type { ChatControl, QueuedPrompt } from '@/types/chat'
import { request } from './http'
import { postSse, type StreamHandlers } from './chat'

const path = (session: string) => `/v1/chat/sessions/${encodeURIComponent(session)}`

export function readControl(session: string) {
  return request<ChatControl>(`${path(session)}/state`)
}

export function enqueue(session: string, message: string, knowledgeBaseIds?: number[] | null, providerKeyId?: number, modelConfigId?: number, deepResearch = false) {
  return request<QueuedPrompt>(`${path(session)}/queue`, {
    method: 'POST',
    body: { message, knowledge_base_ids: knowledgeBaseIds, knowledge_auto: knowledgeBaseIds === undefined, deep_research: deepResearch, provider_key_id: providerKeyId, model_config_id: modelConfigId },
  })
}

export function control(session: string, action: 'pause' | 'stop' | 'withdraw' | 'dequeue' | 'hold' | 'release', runId?: string, id?: number) {
  return request<{ message: string }>(`${path(session)}/control`, {
    method: 'POST', body: { action, run_id: runId, id },
  })
}

export function continueStream(session: string, action: 'resume' | 'next', handlers: StreamHandlers, runId?: string, id?: number) {
  return postSse(`${path(session)}/control`, { action, run_id: runId, id }, handlers)
}
