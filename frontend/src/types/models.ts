/** 模型供应商 / 模型条目类型。 */

/** API 协议。 */
export type ModelProtocol = 'openai' | 'anthropic' | 'gemini'

/** 供应商配置。API Key 不回传，只有末四位。 */
export interface ModelProviderItem {
  id: number
  user_id: string
  name: string
  protocol: ModelProtocol
  base_url: string
  key_last4: string
  enabled: boolean
  created_at: string
  updated_at: string
}

/** 模型条目。 */
export interface ModelConfigItem {
  id: number
  provider_id: number
  user_id: string
  model_id: string
  display_name: string
  max_context: number
  max_output: number
  supports_image: boolean
  temperature: number
  enabled: boolean
  sort_order: number
  created_at: string
  updated_at: string
}

/** 供应商及其模型条目（列表接口响应）。 */
export interface ProviderWithModels extends ModelProviderItem {
  models: ModelConfigItem[]
}

export interface ModelProviderList {
  items: ProviderWithModels[]
  secret_configured: boolean
}

/** 聊天选择器数据源：启用的模型条目附带供应商信息。 */
export interface EnabledModelItem extends ModelConfigItem {
  protocol: ModelProtocol
  provider: string
}

export interface EnabledModelList {
  items: EnabledModelItem[]
}

/** 连接探测结果。 */
export interface ProbeResult {
  ok: boolean
  model?: string
  reply?: string
  usage?: { input_tokens: number; output_tokens: number; total_tokens: number }
  error?: string
  duration_ms: number
}
