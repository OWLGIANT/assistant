/** 模型供应商 / 模型条目管理 API。 */

import { request } from '@/services/http'
import type {
  EnabledModelList,
  ModelConfigItem,
  ModelProviderItem,
  ModelProviderList,
  ModelProtocol,
  ProbeResult,
} from '@/types/models'

const BASE = '/v1/models'

export interface ProviderPayload {
  name: string
  protocol: ModelProtocol
  base_url: string
  /** 更新时留空表示沿用已保存的 Key。 */
  api_key?: string
  enabled?: boolean
}

export interface ModelPayload {
  model_id: string
  display_name?: string
  max_context?: number
  max_output?: number
  supports_image?: boolean
  temperature?: number
  enabled?: boolean
  sort_order?: number
}

/** 列出供应商及各自模型条目。 */
export async function listModelProviders(): Promise<ModelProviderList> {
  return request<ModelProviderList>(`${BASE}/providers`)
}

/** 新增供应商；明文 API Key 只在此请求出现一次。 */
export async function createModelProvider(input: ProviderPayload): Promise<ModelProviderItem> {
  return request<ModelProviderItem>(`${BASE}/providers`, { method: 'POST', body: input })
}

/** 更新供应商；api_key 留空沿用原 Key。 */
export async function updateModelProvider(id: number, input: ProviderPayload): Promise<ModelProviderItem> {
  return request<ModelProviderItem>(`${BASE}/providers/${id}`, { method: 'PUT', body: input })
}

/** 删除供应商（级联删除其模型条目）。 */
export async function deleteModelProvider(id: number): Promise<void> {
  await request(`${BASE}/providers/${id}`, { method: 'DELETE' })
}

/** 在供应商下新增模型条目。 */
export async function createModelConfig(providerId: number, input: ModelPayload): Promise<ModelConfigItem> {
  return request<ModelConfigItem>(`${BASE}/providers/${providerId}/models`, { method: 'POST', body: input })
}

/** 更新模型条目。 */
export async function updateModelConfig(id: number, input: ModelPayload): Promise<ModelConfigItem> {
  return request<ModelConfigItem>(`${BASE}/configs/${id}`, { method: 'PUT', body: input })
}

/** 删除模型条目。 */
export async function deleteModelConfig(id: number): Promise<void> {
  await request(`${BASE}/configs/${id}`, { method: 'DELETE' })
}

/** 聊天模型选择器数据源：全部启用的模型条目。 */
export async function listEnabledModels(): Promise<EnabledModelList> {
  return request<EnabledModelList>(`${BASE}/enabled`)
}

/** 对已保存的模型条目发真实请求验证连通。 */
export async function testModelConfig(id: number): Promise<ProbeResult> {
  return request<ProbeResult>(`${BASE}/configs/${id}/test`, { method: 'POST' })
}

/** 对未保存的配置发探测请求；api_key 留空时必须提供 provider_id。 */
export async function testProvider(input: {
  protocol: ModelProtocol
  base_url: string
  api_key?: string
  provider_id?: number
  model_id: string
}): Promise<ProbeResult> {
  return request<ProbeResult>(`${BASE}/test`, { method: 'POST', body: input })
}
