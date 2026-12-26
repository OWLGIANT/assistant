/** 用户自带模型端点（BYOK）API。 */

import { request } from '@/services/http'
import type { LLMKeyItem, LLMKeyList } from '@/types/llmKey'

const BASE = '/v1/llm-keys'

/** 列出模型端点配置。 */
export async function listLLMKeys(): Promise<LLMKeyList> {
  return request<LLMKeyList>(BASE)
}

/** 新增模型端点；明文 API Key 只在此请求出现一次。 */
export async function createLLMKey(input: {
  name: string
  base_url: string
  api_key: string
  model: string
}): Promise<LLMKeyItem> {
  return request<LLMKeyItem>(BASE, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(input),
  })
}

/** 删除模型端点配置。 */
export async function deleteLLMKey(id: number): Promise<void> {
  await request(`${BASE}/${id}`, { method: 'DELETE' })
}
