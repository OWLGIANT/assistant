/** 聊天 SSE 契约类型:与后端 schemas/chat.py 一一对应 */

import type { ChatQuestion } from '@/types/question'

export interface ChatRunRequest {
  message: string
  session_id: string
  stream: boolean
}

export interface ChatToolCall {
  tool_name: string
  tool_call_id: string
  tool_args: string
  content: string
  tool_call_error: boolean
  metrics: { duration: number }
}

export interface ModelTokenUsage {
  id: string
  provider: string
  input_tokens: number
  output_tokens: number
  total_tokens: number
}

export interface ChatRunOutput {
  run_id: string
  session_id: string
  agent_id: string
  content: string
  status: 'completed' | 'error' | 'waiting_input'
  tools: ChatToolCall[]
  metrics: { details: { model: ModelTokenUsage[] } }
  /** status=waiting_input 时返回的待答问题 */
  question?: ChatQuestion | null
}
