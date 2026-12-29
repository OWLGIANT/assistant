/** 长期记忆类型定义。 */

export type MemoryStatus = 'active' | 'tentative' | 'retracted' | 'superseded'
export type MemoryType = 'fact' | 'preference' | 'rule' | 'project'
export type MemorySource = 'user_asserted' | 'auto_extracted'
export type DecayStatus = 'active' | 'decaying' | 'expired'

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

  // 新增字段（后端支持）
  importance_score?: number      // 重要性评分 (0-100)
  source?: MemorySource          // 记忆来源
  last_accessed_at?: string      // 最后访问时间
  decay_status?: DecayStatus     // 衰减状态
  access_count?: number          // 访问次数
}

/** 记忆列表响应。 */
export interface MemoryList {
  items: MemoryItem[]
  total: number
}

/** 用户画像。 */
export interface UserProfile {
  user_id: string
  role?: string                  // 角色（如：软件工程师）
  skills?: string[]              // 技能列表
  preferences?: string[]         // 偏好列表
  background?: string            // 背景描述
  updated_at?: string
}

/** 记忆统计。 */
export interface MemoryStats {
  total: number                  // 总记忆数
  active: number                 // 活跃记忆数
  this_week: number              // 本周新增数
  by_type: Record<MemoryType, number>      // 按类型统计
  by_source: Record<MemorySource, number>  // 按来源统计
}
