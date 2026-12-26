/** 用量统计 API。 */

import { request } from '@/services/http'
import type { UsageRecordList, UsageSummary } from '@/types/usage'

/** 用量汇总：最近 N 天逐日 token 用量与今日配额状态。 */
export async function getUsageSummary(days: number): Promise<UsageSummary> {
  return request<UsageSummary>(`/v1/usage/summary?days=${days}`)
}

/** 最近 N 次模型调用记录。 */
export async function getUsageRecords(limit = 50): Promise<UsageRecordList> {
  return request<UsageRecordList>(`/v1/usage/records?limit=${limit}`)
}
