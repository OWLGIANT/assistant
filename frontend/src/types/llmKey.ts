/** 用户自带模型端点（BYOK）类型定义。 */

export interface LLMKeyItem {
  id: number
  name: string
  base_url: string
  model: string
  key_last4: string
  created_at: string
}

export interface LLMKeyList {
  items: LLMKeyItem[]
  secret_configured: boolean
}
