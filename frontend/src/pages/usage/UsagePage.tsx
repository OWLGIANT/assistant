/** 用量统计页：SPARK 主题设计 */
import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import {
  Card,
  Statistic,
  Row,
  Col,
  Button,
  Segmented,
  Progress,
  Space,
  Spin,
  Alert,
  Empty,
} from 'antd'
import { ArrowLeftOutlined, ReloadOutlined } from '@ant-design/icons'
import {
  AreaChart,
  Area,
  XAxis,
  YAxis,
  CartesianGrid,
  Tooltip,
  ResponsiveContainer,
} from 'recharts'

import { getUsageRecords, getUsageSummary } from '@/services/usage'
import type { UsageDayRow, UsageRecord } from '@/types/usage'
import './usage.css'

const DAY_OPTIONS = [
  { label: '7 天', value: 7 },
  { label: '30 天', value: 30 },
  { label: '90 天', value: 90 },
]

function formatTokens(n: number): string {
  if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`
  if (n >= 1_000) return `${(n / 1_000).toFixed(1)}k`
  return n.toLocaleString()
}

function formatTime(value: string): string {
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return value
  const now = new Date()
  const diff = now.getTime() - date.getTime()
  const hours = Math.floor(diff / (1000 * 60 * 60))

  if (hours < 1) return '刚刚'
  if (hours < 24) return `${hours} 小时前`

  return date.toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
  })
}

function formatDay(day: string): string {
  return day.length >= 10 ? day.slice(5) : day
}

/** 自定义 Tooltip */
function CustomTooltip({ active, payload, label }: {
  active?: boolean
  label?: string | number
  payload?: readonly { dataKey?: string; value?: number }[]
}) {
  if (active && payload && payload.length) {
    const input = payload.find((item) => item.dataKey === '输入')?.value ?? 0
    const output = payload.find((item) => item.dataKey === '输出')?.value ?? 0
    const total = input + output
    return (
      <div className="usage-tooltip">
        <div className="usage-tooltip-label">{label}</div>
        <div className="usage-tooltip-row">
          <span className="usage-tooltip-key">输入</span>
          <span className="usage-tooltip-value">{formatTokens(input)}</span>
        </div>
        <div className="usage-tooltip-row">
          <span className="usage-tooltip-key">输出</span>
          <span className="usage-tooltip-value">{formatTokens(output)}</span>
        </div>
        <div className="usage-tooltip-total">
          总计 {formatTokens(total)}
        </div>
      </div>
    )
  }
  return null
}

export function UsagePage({ embedded = false }: { embedded?: boolean } = {}) {
  const navigate = useNavigate()
  const [days, setDays] = useState<number>(7)
  const [daily, setDaily] = useState<UsageDayRow[]>([])
  const [todayTokens, setTodayTokens] = useState(0)
  const [dailyLimit, setDailyLimit] = useState(0)
  const [quotaEnabled, setQuotaEnabled] = useState(false)
  const [records, setRecords] = useState<UsageRecord[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')

  const refresh = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const [summary, rec] = await Promise.all([
        getUsageSummary(days),
        getUsageRecords(50),
      ])
      setDaily(summary.daily)
      setTodayTokens(summary.today_tokens)
      setDailyLimit(summary.daily_limit)
      setQuotaEnabled(summary.quota_enabled)
      setRecords(rec.items)
    } catch (err) {
      setError(err instanceof Error ? err.message : '请求失败，请稍后重试')
    } finally {
      setLoading(false)
    }
  }, [days])

  useEffect(() => {
    void refresh()
  }, [refresh])

  const totalTokens = daily.reduce((s, d) => s + d.tokens_in + d.tokens_out, 0)
  const totalRuns = daily.reduce((s, d) => s + d.runs, 0)
  const avgTokensPerRun = totalRuns > 0 ? Math.round(totalTokens / totalRuns) : 0
  const quotaPct =
    quotaEnabled && dailyLimit > 0
      ? Math.min(100, Math.round((todayTokens / dailyLimit) * 100))
      : 0

  // 图表数据
  const chartData = daily.map((d) => ({
    day: formatDay(d.day),
    输入: d.tokens_in,
    输出: d.tokens_out,
  }))

  return (
    <div className="usage-page">
      {/* 页头 */}
      <div className="usage-header">
        <Space size="middle">
          {!embedded && (
            <Button
              icon={<ArrowLeftOutlined />}
              onClick={() => navigate('/hub')}
              type="text"
            >
              返回
            </Button>
          )}
          {!embedded && <h1 className="usage-header-title">用量统计</h1>}
        </Space>
        <Button
          icon={<ReloadOutlined />}
          onClick={() => void refresh()}
          loading={loading}
        >
          刷新
        </Button>
      </div>

      <div className="usage-content">
        {error && (
          <Alert
            message={error}
            type="error"
            closable
            style={{ marginBottom: 24 }}
          />
        )}

        <Spin spinning={loading}>
          {/* 时间选择器 */}
          <div className="usage-controls">
            <Segmented
              options={DAY_OPTIONS}
              value={days}
              onChange={(value) => setDays(value as number)}
            />
          </div>

          {/* 统计卡片 */}
          <Row gutter={16} style={{ marginBottom: 24 }}>
            <Col xs={24} sm={12} lg={6}>
              <Card className="usage-stat-card">
                <Statistic
                  title="今日用量"
                  value={formatTokens(todayTokens)}
                  valueStyle={{ fontFamily: 'Inter, sans-serif', fontVariantNumeric: 'tabular-nums', fontSize: 32, fontWeight: 700, color: 'var(--spark-text-primary)' }}
                />
                <div style={{ marginTop: 8, fontSize: 13, color: 'var(--spark-text-secondary)', minHeight: 26 }}>
                  {quotaEnabled ? `限额 ${formatTokens(dailyLimit)}` : '\u00A0'}
                </div>
              </Card>
            </Col>
            <Col xs={24} sm={12} lg={6}>
              <Card className="usage-stat-card">
                <Statistic
                  title={`近 ${days} 天用量`}
                  value={formatTokens(totalTokens)}
                  valueStyle={{ fontFamily: 'Inter, sans-serif', fontVariantNumeric: 'tabular-nums', fontSize: 32, fontWeight: 700, color: 'var(--spark-text-primary)' }}
                />
                <div style={{ marginTop: 8, fontSize: 13, color: 'var(--spark-text-secondary)', minHeight: 26 }}>
                  输入 {formatTokens(daily.reduce((s, d) => s + d.tokens_in, 0))} · 输出 {formatTokens(daily.reduce((s, d) => s + d.tokens_out, 0))}
                </div>
              </Card>
            </Col>
            <Col xs={24} sm={12} lg={6}>
              <Card className="usage-stat-card">
                <Statistic
                  title={`近 ${days} 天调用`}
                  value={totalRuns}
                  valueStyle={{ fontFamily: 'Inter, sans-serif', fontVariantNumeric: 'tabular-nums', fontSize: 32, fontWeight: 700, color: 'var(--spark-text-primary)' }}
                  suffix="次"
                />
                <div style={{ marginTop: 8, fontSize: 13, color: 'var(--spark-text-secondary)', minHeight: 26 }}>
                  {avgTokensPerRun > 0 ? `平均 ${formatTokens(avgTokensPerRun)}/次` : '\u00A0'}
                </div>
              </Card>
            </Col>
            <Col xs={24} sm={12} lg={6}>
              <Card className="usage-stat-card">
                <Statistic
                  title="配额状态"
                  value={quotaEnabled ? `${quotaPct}%` : '无限制'}
                  valueStyle={{
                    fontFamily: 'Inter, sans-serif',
                    fontVariantNumeric: 'tabular-nums',
                    fontSize: 32,
                    fontWeight: 700,
                    color: !quotaEnabled ? 'var(--spark-green)' : quotaPct >= 90 ? 'var(--spark-red)' : quotaPct >= 70 ? 'var(--spark-gold)' : 'var(--spark-green)'
                  }}
                />
                <div style={{ marginTop: 8, minHeight: 26 }}>
                  {quotaEnabled && (
                    <Progress
                      percent={quotaPct}
                      strokeColor={quotaPct >= 90 ? 'var(--spark-red)' : quotaPct >= 70 ? 'var(--spark-gold)' : 'var(--spark-green)'}
                      showInfo={false}
                    />
                  )}
                </div>
              </Card>
            </Col>
          </Row>

          {/* 趋势图 */}
          <Card className="usage-chart-card" title="用量趋势">
            {daily.length === 0 ? (
              <Empty description="所选时间段内暂无数据" image={Empty.PRESENTED_IMAGE_SIMPLE} />
            ) : (
              <ResponsiveContainer width="100%" height={280}>
                <AreaChart
                  data={chartData}
                  margin={{ top: 10, right: 10, left: 0, bottom: 0 }}
                >
                  <defs>
                    <linearGradient id="colorIn" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="var(--spark-btn-primary)" stopOpacity={0.1} />
                      <stop offset="95%" stopColor="var(--spark-btn-primary)" stopOpacity={0.01} />
                    </linearGradient>
                    <linearGradient id="colorOut" x1="0" y1="0" x2="0" y2="1">
                      <stop offset="5%" stopColor="var(--spark-gold)" stopOpacity={0.2} />
                      <stop offset="95%" stopColor="var(--spark-gold)" stopOpacity={0.02} />
                    </linearGradient>
                  </defs>
                  <CartesianGrid strokeDasharray="3 3" stroke="var(--spark-panel-border)" />
                  <XAxis
                    dataKey="day"
                    tick={{ fontSize: 12, fill: 'var(--spark-text-tertiary)' }}
                    stroke="var(--spark-panel-border)"
                  />
                  <YAxis
                    tick={{ fontSize: 12, fill: 'var(--spark-text-tertiary)' }}
                    stroke="var(--spark-panel-border)"
                    tickFormatter={formatTokens}
                  />
                  <Tooltip content={<CustomTooltip />} />
                  <Area
                    type="monotone"
                    dataKey="输入"
                    stackId="1"
                    stroke="var(--spark-btn-primary)"
                    strokeWidth={2}
                    fill="url(#colorIn)"
                  />
                  <Area
                    type="monotone"
                    dataKey="输出"
                    stackId="1"
                    stroke="var(--spark-gold)"
                    strokeWidth={2}
                    fill="url(#colorOut)"
                  />
                </AreaChart>
              </ResponsiveContainer>
            )}
          </Card>

          {/* 调用记录 */}
          <Card className="usage-records-card" title={`最近调用记录（${records.length} 条）`}>
            {records.length === 0 ? (
              <Empty
                description="暂无调用记录"
                image={Empty.PRESENTED_IMAGE_SIMPLE}
              />
            ) : (
              <div className="usage-records-list">
                {records.map((r) => (
                  <div key={r.id} className="usage-record-card">
                    <div className="usage-record-header">
                      <span className="usage-record-model">{r.model || '未知模型'}</span>
                      <span className="usage-record-time">{formatTime(r.created_at)}</span>
                    </div>
                    <div className="usage-record-question">
                      {r.question
                        ? r.question.length > 120
                          ? `${r.question.slice(0, 120)}…`
                          : r.question
                        : '（无提问内容）'}
                    </div>
                    <div className="usage-record-meta">
                      <div className="usage-record-meta-item usage-record-tokens">
                        <span className="usage-record-meta-label">输入</span>
                        <span className="usage-record-meta-value usage-record-token-in">
                          {formatTokens(r.tokens_in)}
                        </span>
                      </div>
                      <div className="usage-record-meta-item usage-record-tokens">
                        <span className="usage-record-meta-label">输出</span>
                        <span className="usage-record-meta-value usage-record-token-out">
                          {formatTokens(r.tokens_out)}
                        </span>
                      </div>
                      <div className="usage-record-meta-item">
                        <span className="usage-record-meta-label">步数</span>
                        <span className="usage-record-meta-value">{r.steps}</span>
                      </div>
                      {r.cost_usd > 0 && (
                        <div className="usage-record-meta-item">
                          <span className="usage-record-meta-label">费用</span>
                          <span className="usage-record-meta-value">${r.cost_usd.toFixed(4)}</span>
                        </div>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </Card>
        </Spin>
      </div>
    </div>
  )
}
