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
}
