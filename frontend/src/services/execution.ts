/** 执行记录 API 服务 */

import { request } from '@/services/http'
import type {
  ExecutionListResponse,
  ExecutionRecord,
  ExecutionStats,
  DailyStatsResponse,
  ExecutionTypesResponse,
  ExecutionListParams,
} from '@/types/execution'

/** 获取执行记录列表 */
export async function getExecutions(params: ExecutionListParams = {}): Promise<ExecutionListResponse> {
  const queryParams = new URLSearchParams()

  if (params.type) queryParams.append('type', params.type)
  if (params.status) queryParams.append('status', params.status)
  if (params.session_id) queryParams.append('session_id', params.session_id)
  if (params.from) queryParams.append('from', params.from)
  if (params.to) queryParams.append('to', params.to)
  if (params.search) queryParams.append('search', params.search)
  if (params.page) queryParams.append('page', String(params.page))
  if (params.limit) queryParams.append('limit', String(params.limit))

  const query = queryParams.toString()
  return request<ExecutionListResponse>(`/v1/executions${query ? `?${query}` : ''}`)
}

/** 获取执行记录详情 */
export async function getExecution(executionId: string): Promise<ExecutionRecord> {
  return request<ExecutionRecord>(`/v1/executions/${executionId}`)
}

/** 获取执行统计数据 */
export async function getExecutionStats(from?: string, to?: string): Promise<ExecutionStats> {
  const queryParams = new URLSearchParams()
  if (from) queryParams.append('from', from)
  if (to) queryParams.append('to', to)

  const query = queryParams.toString()
  return request<ExecutionStats>(`/v1/executions/stats${query ? `?${query}` : ''}`)
}

/** 获取按天统计数据 */
export async function getDailyStats(days: number = 7): Promise<DailyStatsResponse> {
  return request<DailyStatsResponse>(`/v1/executions/daily?days=${days}`)
}

/** 获取执行类型列表 */
export async function getExecutionTypes(): Promise<ExecutionTypesResponse> {
  return request<ExecutionTypesResponse>('/v1/executions/types')
}
