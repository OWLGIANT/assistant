/** 工具与 MCP 配置接口。 */

import { request } from '@/services/http'
import type { ToolConfig, ToolConfigChange } from '@/types/tool'

function userQuery(userId: string): string {
  return `user_id=${encodeURIComponent(userId)}`
}

export function getToolConfig(userId: string): Promise<ToolConfig> {
  return request<ToolConfig>(`/v1/tools?${userQuery(userId)}`)
}

export function updateToolConfig(
  userId: string,
  changes: ToolConfigChange[],
): Promise<ToolConfig> {
  return request<ToolConfig>('/v1/tools/config', {
    method: 'PATCH',
    body: { user_id: userId, changes },
  })
}

export function resetToolConfig(userId: string): Promise<ToolConfig> {
  return request<ToolConfig>(`/v1/tools/config?${userQuery(userId)}`, {
    method: 'DELETE',
  })
}
