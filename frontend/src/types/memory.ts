/** 长期记忆类型定义。 */

export type MemoryStatus = 'active' | 'tentative' | 'retracted' | 'superseded'
export type MemoryType = 'fact' | 'preference' | 'rule' | 'project'

/** 记忆列表项。 */
export interface MemoryItem {
  id: number
  user_id: string
  content: string
  memory_type: MemoryType
  status: MemoryStatus
  source_kind: string
  source_session_id: string
  created_at: string
  updated_at: string
}

/** 记忆列表响应。 */
export interface MemoryList {
  items: MemoryItem[]
  total: number
}
