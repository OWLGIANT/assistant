/** 链路追踪页:Agent 运行轨迹列表与执行链路详情。 */
import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { ApiError } from '@/services/http'
import { useAuthStore } from '@/store/authStore'
import { getTrace, listTraces } from '@/services/trace'
import type { TraceDetail, TraceListItem, TraceStep, TraceToolCall } from '@/types/trace'

function errorMessage(error: unknown): string {
  return error instanceof ApiError ? error.message : '请求失败，请稍后重试'
}

function formatTime(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function formatDuration(ms: number): string {
  if (ms >= 1000) return `${(ms / 1000).toFixed(1)}s`
  return `${ms}ms`
}

const STATUS_LABELS: Record<string, { text: string; className: string }> = {
  ok: { text: '成功', className: 'trace-status-ok' },
  completed: { text: '成功', className: 'trace-status-ok' },
  error: { text: '失败', className: 'trace-status-error' },
  running: { text: '运行中', className: 'trace-status-running' },
  waiting_input: { text: '等待作答', className: 'trace-status-running' },
}

function statusBadge(status: string) {
  const meta = STATUS_LABELS[status] ?? { text: status, className: 'trace-status-running' }
  return <span className={`trace-status ${meta.className}`}>{meta.text}</span>
}

/** 把参数渲染为可读 JSON 片段。 */
function renderJson(value: unknown): string {
  try {
    return typeof value === 'string' ? value : JSON.stringify(value, null, 2)
  } catch {
    return String(value)
  }
}

export function TracePage() {
  const navigate = useNavigate()
  const userId = useAuthStore((state) => state.user?.id ?? '')
  const [items, setItems] = useState<TraceListItem[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [detail, setDetail] = useState<TraceDetail | null>(null)
  const [detailLoading, setDetailLoading] = useState(false)

  const refresh = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const result = await listTraces(userId)
      setItems(result.items)
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setLoading(false)
    }
  }, [userId])

  useEffect(() => {
    void refresh()
  }, [refresh])

  async function openTrace(runId: string) {
    setDetailLoading(true)
    setError('')
    try {
      setDetail(await getTrace(runId, userId))
    } catch (err) {
      setError(errorMessage(err))
    } finally {
      setDetailLoading(false)
    }
  }

  return (
    <div className="trace-root">
      <div className="trace-header">
        <button className="trace-back" onClick={() => navigate('/hub')}>←</button>
        <span className="trace-title">链路追踪</span>
        <button className="trace-refresh" onClick={() => void refresh()}>↻ 刷新</button>
      </div>

      <div className="trace-content">
        {error && <div className="trace-error">{error}</div>}

        <div className="trace-layout">
          {/* 左侧:运行列表 */}
          <section className="trace-panel trace-list-panel">
            <div className="trace-panel-title"><span>运行记录</span></div>
            {loading ? (
              <div className="trace-empty">加载中…</div>
            ) : items.length === 0 ? (
              <div className="trace-empty">暂无运行记录。发起一次对话后再来查看执行链路。</div>
            ) : (
              <div className="trace-list">
                {items.map((item) => (
                  <button
                    key={item.run_id}
                    className={`trace-item${detail?.run_id === item.run_id ? ' trace-item-active' : ''}`}
                    onClick={() => void openTrace(item.run_id)}
                  >
                    <div className="trace-item-top">
                      <span className="trace-item-question">{item.question || '(无问题文本)'}</span>
                      {statusBadge(item.status)}
                    </div>
                    <div className="trace-item-meta">
                      <span>{formatTime(item.created_at)}</span>
                      <span>{item.steps_count} 轮 · {item.tools_count} 次工具</span>
                      <span>{formatDuration(item.duration_ms)}</span>
                    </div>
                  </button>
                ))}
              </div>
            )}
          </section>

          {/* 右侧:执行链路详情 */}
          <section className="trace-panel trace-detail-panel">
            <div className="trace-panel-title"><span>执行链路</span></div>
            {detailLoading ? (
              <div className="trace-empty">加载中…</div>
            ) : !detail ? (
              <div className="trace-empty">从左侧选择一次运行，查看完整执行链路。</div>
            ) : (
              <div className="trace-detail">
                <div className="trace-summary">
                  <div className="trace-summary-row">
                    {statusBadge(detail.status)}
                    <span className="trace-summary-meta">
                      {detail.steps_count} 轮 · {detail.tools.length} 次工具 ·{' '}
                      输入 {detail.tokens_in} / 输出 {detail.tokens_out} tokens ·{' '}
                      {formatDuration(detail.duration_ms)}
                    </span>
                  </div>
                  <div className="trace-io">
                    <div className="trace-io-label">问题</div>
                    <div className="trace-io-text">{detail.question || '(无问题文本)'}</div>
                    <div className="trace-io-label">回答</div>
                    <div className="trace-io-text">{detail.answer || '(尚未生成回答)'}</div>
                  </div>
                  {detail.knowledge_citations.length > 0 && (
                    <div className="trace-citations">
                      <div className="trace-io-label">知识库引用</div>
                      {detail.knowledge_citations.map((citation, index) => (
                        <div key={index} className="trace-citation">
                          {renderJson(citation)}
                        </div>
                      ))}
                    </div>
                  )}
                </div>

                <div className="trace-steps">
                  {detail.steps.map((step, index) => (
                    <TraceStepCard key={index} step={step} />
                  ))}
                </div>

                {detail.tools.length > 0 && (
                  <div className="trace-tools">
                    <div className="trace-section-title">工具调用明细</div>
                    {detail.tools.map((tool) => (
                      <TraceToolCard key={tool.tool_call_id} tool={tool} />
                    ))}
                  </div>
                )}
              </div>
            )}
          </section>
        </div>
      </div>
    </div>
  )
}

function TraceStepCard({ step }: { step: TraceStep }) {
  const [open, setOpen] = useState(false)
  const hasCalls = (step.tool_calls?.length ?? 0) > 0
  return (
    <div className="trace-step">
      <div className="trace-step-head">
        <span className="trace-step-turn">第 {step.turn ?? '-'} 轮</span>
        {step.error ? (
          <span className="trace-status trace-status-error">出错</span>
        ) : (
          <span className="trace-step-tokens">
            {step.tokens_in ?? 0} / {step.tokens_out ?? 0} tokens
          </span>
        )}
        {hasCalls && (
          <button className="trace-text-button" onClick={() => setOpen(!open)}>
            {open ? '收起工具调用' : `${step.tool_calls!.length} 次工具调用`}
          </button>
        )}
      </div>
      {step.text && <div className="trace-step-text">{step.text}</div>}
      {step.error && <div className="trace-step-error">{step.error}</div>}
      {open && hasCalls && (
        <div className="trace-step-calls">
          {step.tool_calls!.map((call) => (
            <div key={call.id} className="trace-step-call">
              <span className="trace-step-call-name">{call.name}</span>
              <pre className="trace-pre">{renderJson(call.arguments)}</pre>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

function TraceToolCard({ tool }: { tool: TraceToolCall }) {
  const [open, setOpen] = useState(false)
  return (
    <div className="trace-tool">
      <button className="trace-tool-head" onClick={() => setOpen(!open)}>
        <span className="trace-tool-name">{tool.name}</span>
        {tool.error ? (
          <span className="trace-status trace-status-error">失败</span>
        ) : (
          <span className="trace-status trace-status-ok">成功</span>
        )}
        <span className="trace-tool-meta">
          {tool.cached ? '缓存命中 · ' : ''}{formatDuration(tool.duration_ms)}
        </span>
        <span className="trace-tool-arrow">{open ? '▾' : '▸'}</span>
      </button>
      {open && (
        <div className="trace-tool-body">
          <div className="trace-io-label">参数</div>
          <pre className="trace-pre">{renderJson(tool.arguments)}</pre>
          <div className="trace-io-label">结果</div>
          <pre className="trace-pre">{tool.result || '(空)'}</pre>
          {tool.error && (
            <>
              <div className="trace-io-label">错误</div>
              <pre className="trace-pre trace-pre-error">{tool.error}</pre>
            </>
          )}
        </div>
      )}
    </div>
  )
}
