/** 用量统计相关类型。 */

/** 按天聚合的用量行（UTC 日期）。 */
export interface UsageDayRow {
  day: string
  tokens_in: number
  tokens_out: number
  runs: number
}

/** 用量汇总：逐日序列 + 今日配额状态。 */
export interface UsageSummary {
  daily: UsageDayRow[]
  today_tokens: number
  daily_limit: number
  quota_enabled: boolean
}

/** 单次模型调用记录。 */
export interface UsageRecord {
  id: number
  run_id: string
  question: string
  model: string
  tokens_in: number
  tokens_out: number
  cost_usd: number
  steps: number
  agent: string
  created_at: string
}

/** 调用记录列表。 */
export interface UsageRecordList {
  items: UsageRecord[]
  total: number
}
