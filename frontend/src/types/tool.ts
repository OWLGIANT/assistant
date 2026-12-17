/** 工具与 MCP 配置类型：与 backend/app/schemas/tool.py 保持一致。 */

export type ToolSource = 'local' | 'mcp'
export type ToolConfigScope = 'category' | 'service' | 'tool'

export interface ToolCategory {
  source: ToolSource
  name: string
  description: string
  enabled: boolean
  service_count: number
  tool_count: number
  active_count: number
}

export interface ToolService {
  id: string
  name: string
  description: string
  source: ToolSource
  enabled: boolean
  available: boolean
  unavailable_reason: string
  tool_count: number
  active_count: number
}

export interface ToolItem {
  name: string
  title: string
  description: string
  source: ToolSource
  service: string
  enabled: boolean
  category_enabled: boolean
  service_enabled: boolean
  available: boolean
  effective_enabled: boolean
  unavailable_reason: string
  input_schema: {
    type?: string
    properties?: Record<string, unknown>
    required?: string[]
    [key: string]: unknown
  }
}

export interface ToolConfig {
  user_id: string
  categories: ToolCategory[]
  services: ToolService[]
  tools: ToolItem[]
  updated_at: string | null
}

export interface ToolConfigChange {
  scope: ToolConfigScope
  target: string
  enabled: boolean
}
