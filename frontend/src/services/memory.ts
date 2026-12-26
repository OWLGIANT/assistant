/** 长期记忆管理 API。 */

import { request } from '@/services/http'
import type { MemoryItem, MemoryList } from '@/types/memory'

const BASE = '/v1/memories'

/** 分页查询记忆列表。 */
export async function listMemories(options?: {
  offset?: number
  limit?: number
  status?: string
}): Promise<MemoryList> {
  const query = new URLSearchParams()
  if (options?.offset) query.set('offset', String(options.offset))
  if (options?.limit) query.set('limit', String(options.limit))
  if (options?.status) query.set('status', options.status)
  const value = query.toString()
  return request<MemoryList>(`${BASE}${value ? `?${value}` : ''}`)
}

/** 新增一条记忆（来源标记为用户主动添加）。 */
export async function createMemory(content: string, memoryType: string): Promise<MemoryItem> {
  return request<MemoryItem>(BASE, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content, memory_type: memoryType }),
  })
}

/** 编辑记忆正文或类型。 */
export async function updateMemory(id: number, content: string, memoryType: string): Promise<void> {
  await request(`${BASE}/${id}`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content, memory_type: memoryType }),
  })
}

/** 删除记忆（后端软删除为 retracted）。 */
export async function deleteMemory(id: number): Promise<void> {
  await request(`${BASE}/${id}`, { method: 'DELETE' })
}
