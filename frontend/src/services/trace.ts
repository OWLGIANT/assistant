/** 问答轨迹(链路追踪) API:列表与详情。 */

import { request } from '@/services/http'
import type { TraceDetail, TraceList } from '@/types/trace'

const BASE = '/v1/traces'

function withUser(path: string, userId: string, extra?: URLSearchParams): string {
  const query = extra ?? new URLSearchParams()
  if (userId) query.set('user_id', userId)
  const value = query.toString()
  return `${path}${value ? `?${value}` : ''}`
}

export async function listTraces(
  userId: string,
  sessionId?: string,
  limit = 50,
): Promise<TraceList> {
  const query = new URLSearchParams()
  if (sessionId) query.set('session_id', sessionId)
  if (limit !== 50) query.set('limit', String(limit))
  return request<TraceList>(withUser(BASE, userId, query))
}

export async function getTrace(runId: string, userId = ''): Promise<TraceDetail> {
  return request<TraceDetail>(withUser(`${BASE}/${encodeURIComponent(runId)}`, userId))
}
