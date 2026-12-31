/** 执行记录相关类型 */

/** 执行类型 */
export type ExecutionType = 'llm_call' | 'background_task' | 'workflow' | 'tool_call'

/** 执行状态 */
export type ExecutionStatus =
  | 'pending'
  | 'claimed'
  | 'running'
  | 'completed'
  | 'failed'
  | 'timeout'
  | 'cancelled'

/** 执行记录 */
export interface ExecutionRecord {
  id: number
  execution_id: string
  user_id: string
  type: ExecutionType
  session_id?: string
  parent_execution_id?: string
  task_id?: string
  run_id?: string
  status: ExecutionStatus
  progress: number
  input?: Record<string, unknown>
  output?: Record<string, unknown>
  metadata?: Record<string, unknown>
  input_tokens: number
  output_tokens: number
  cache_read_tokens: number
  cache_creation_tokens: number
  reasoning_tokens: number
  estimated_cost_usd: number
  actual_cost_usd: number
  duration_ms?: number
  model?: string
  agent?: string
  worker_id?: string
  steps: number
  reservation_id?: string
  logs?: string
  error?: string
  error_type?: string
  created_at: string
  started_at?: string
  completed_at?: string
  deleted_at?: string
}

/** 执行类型统计 */
export interface TypeStats {
  count: number
  tokens: number
  cost: number
}

/** 执行统计 */
export interface ExecutionStats {
  total_executions: number
  total_tokens: number
  total_cost: number
  avg_duration_ms: number
  by_type: Record<ExecutionType, TypeStats>
  by_status: Record<ExecutionStatus, number>
}

/** 按天统计 */
export interface DailyStats {
  date: string
  executions: number
  tokens: number
  cost: number
}

/** 执行记录列表响应 */
export interface ExecutionListResponse {
  items: ExecutionRecord[]
  total: number
  page: number
  limit: number
}

/** 按天统计响应 */
export interface DailyStatsResponse {
  items: DailyStats[]
  days: number
}

/** 执行类型元数据 */
export interface ExecutionTypeMetadata {
  type: ExecutionType
  name: string
  description: string
  icon: string
}

/** 执行类型列表响应 */
export interface ExecutionTypesResponse {
  items: ExecutionTypeMetadata[]
}

/** 列表查询参数 */
export interface ExecutionListParams {
  type?: ExecutionType
  status?: ExecutionStatus
  session_id?: string
  from?: string
  to?: string
  search?: string
  page?: number
  limit?: number
}
