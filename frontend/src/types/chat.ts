import type { QuestionState } from '@/types/question'

export type ChatRole = 'system' | 'user' | 'assistant'

export type ChatMessageStatus =
  | 'pending'
  | 'streaming'
  | 'paused'
  | 'stopped'
  | 'completed'
  | 'error'

export interface ChatCitation {
  document_id: number
  document_title: string
  knowledge_base_id?: number
  knowledge_base_name?: string
  source: string
  document_path: string
  section: string
  chunk_index: number
  score: number
  match_type: 'vector' | 'keyword' | 'hybrid' | 'graph'
  game_version?: string
  game_platform?: string
  published_at?: string | null
  medical_source?: string
  medical_reviewer?: string
  medical_reviewed_at?: string | null
  /** 父子检索：该片段所属上下文扩展为整篇、章节、窗口，还是仅命中片段 */
  context_mode?: 'document' | 'section' | 'window' | 'chunk'
}

export interface ChatMessage {
  id: string
  role: ChatRole
  content: string
  createdAt: string
  status?: ChatMessageStatus
  error?: string
  /** Agent 向用户提问时挂载;与该条 assistant 消息关联 */
  question?: QuestionState
  isAnswer?: boolean
  citations?: ChatCitation[]
}

export interface QueuedPrompt {
  id: number
  message: string
}

export interface ChatControl {
  status: 'idle' | 'running' | 'paused' | 'waiting_input'
  run_id?: string
  last_message_id?: number
  queue: QueuedPrompt[]
  queue_paused?: boolean
  partial?: string
  question?: QuestionState['data']
}

export interface Conversation {
  draft?: string
  control?: ChatControl
  streaming?: boolean
  toolHint?: string
  queueHeld?: boolean
  controlError?: string
  id: string
  title: string
  /** 后端 ChatRun session_id;首次 RunStarted 后回填 */
  backendSessionId?: string
  messages: ChatMessage[]
  createdAt: string
  updatedAt: string
  /** 历史消息是否已从后端加载；新建会话无需请求 */
  historyLoaded?: boolean
  /** 当前会话绑定的知识库；undefined 表示尚未加载 */
  knowledgeBaseIds?: number[]
  /** 当前会话绑定是否已从后端或 Agent 默认值加载 */
  knowledgeBindingLoaded?: boolean
}

/** GET /v1/chat/sessions 返回的会话列表项 */
export interface ChatSessionSummary {
  id: string
  title: string
  created_at: string
  updated_at: string
}

/** 非流式聊天响应(POST /v1/chat/run, stream=false),与后端 ChatRunOutput 契约一致 */
export interface ChatRunOutput {
  run_id: string
  session_id: string
  agent_id: string
  content: string
  status: 'completed' | 'error' | 'waiting_input'
  question?: QuestionState['data']
  citations?: ChatCitation[]
}

/** GET /v1/chat/sessions/{id}/messages 返回的历史消息 */
export interface ChatHistoryMessage {
  id: number
  role: 'user' | 'assistant'
  content: string
  created_at: string
  citations?: ChatCitation[]
}
