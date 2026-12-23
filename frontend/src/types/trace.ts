/** 问答轨迹(链路追踪)类型定义。 */

/** 轨迹列表项:一次 Agent 运行的摘要。 */
export interface TraceListItem {
  run_id: string
  session_id: string
  question: string
  status: string
  steps_count: number
  tools_count: number
  tokens_in: number
  tokens_out: number
  duration_ms: number
  created_at: string
}

/** 轨迹列表响应。 */
export interface TraceList {
  items: TraceListItem[]
  total: number
}

/** 轨迹详情:完整步骤与工具调用序列。 */
export interface TraceDetail {
  run_id: string
  session_id: string
  question: string
  answer: string
  status: string
  steps: TraceStep[]
  tools: TraceToolCall[]
  steps_count: number
  tokens_in: number
  tokens_out: number
  duration_ms: number
  knowledge_citations: Record<string, unknown>[]
  created_at: string
}

/** 单轮模型决策步骤。 */
export interface TraceStep {
  turn?: number
  text?: string
  tool_calls?: { id: string; name: string; arguments: unknown }[]
  tokens_in?: number
  tokens_out?: number
  error?: string
}

/** 单次工具调用明细。 */
export interface TraceToolCall {
  tool_call_id: string
  name: string
  arguments: unknown
  result: string
  error: string
  duration_ms: number
  cached: boolean
}
