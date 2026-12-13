import type { QuestionState } from '@/types/question'

export type ChatRole = 'system' | 'user' | 'assistant'

export type ChatMessageStatus =
  | 'pending'
  | 'streaming'
  | 'completed'
  | 'error'

export interface ChatMessage {
  id: string
  role: ChatRole
  content: string
  createdAt: string
  status?: ChatMessageStatus
  error?: string
  /** Agent 向用户提问时挂载;与该条 assistant 消息关联 */
  question?: QuestionState
}

export interface Conversation {
  id: string
  title: string
  /** 后端 ChatRun session_id;首次 RunStarted 后回填 */
  backendSessionId?: string
  messages: ChatMessage[]
  createdAt: string
  updatedAt: string
  /** 历史消息是否已从后端加载；新建会话无需请求 */
  historyLoaded?: boolean
}

/** GET /v1/chat/sessions 返回的会话列表项 */
export interface ChatSessionSummary {
  id: string
  title: string
  created_at: string
  updated_at: string
}

/** GET /v1/chat/sessions/{id}/messages 返回的历史消息 */
export interface ChatHistoryMessage {
  id: number
  role: 'user' | 'assistant'
  content: string
  created_at: string
}
