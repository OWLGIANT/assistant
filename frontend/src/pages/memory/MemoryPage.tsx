/** 长期记忆管理页:查看、新增、编辑与删除。 */
import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { createMemory, deleteMemory, listMemories, updateMemory } from '@/services/memory'
import type { MemoryItem } from '@/types/memory'

const PAGE_SIZE = 20

const TYPE_LABELS: Record<string, string> = {
  fact: '事实',
  preference: '偏好',
  rule: '规则',
  project: '项目',
}

const STATUS_LABELS: Record<string, { text: string; className: string }> = {
  active: { text: '生效中', className: 'memory-status-active' },
  tentative: { text: '待确认', className: 'memory-status-tentative' },
  retracted: { text: '已删除', className: 'memory-status-retracted' },
  superseded: { text: '已更新', className: 'memory-status-retracted' },
}

function formatTime(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

function statusBadge(status: string) {
  const meta = STATUS_LABELS[status] ?? { text: status, className: 'memory-status-tentative' }
  return <span className={`memory-status ${meta.className}`}>{meta.text}</span>
}

export function MemoryPage() {
  const navigate = useNavigate()
  const [items, setItems] = useState<MemoryItem[]>([])
  const [total, setTotal] = useState(0)
  const [offset, setOffset] = useState(0)
  const [statusFilter, setStatusFilter] = useState('')
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [draft, setDraft] = useState('')
  const [draftType, setDraftType] = useState('fact')
  const [editing, setEditing] = useState<MemoryItem | null>(null)
  const [editDraft, setEditDraft] = useState('')
  const [editType, setEditType] = useState('fact')
  const [submitting, setSubmitting] = useState(false)

  const refresh = useCallback(async (nextOffset = offset, nextStatus = statusFilter) => {
    setLoading(true)
    setError('')
    try {
      const result = await listMemories({ offset: nextOffset, limit: PAGE_SIZE, status: nextStatus || undefined })
      setItems(result.items)
      setTotal(result.total)
    } catch (err) {
      setError(err instanceof Error ? err.message : '请求失败，请稍后重试')
    } finally {
      setLoading(false)
    }
  }, [offset, statusFilter])

  useEffect(() => {
    void refresh(offset, statusFilter)
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [offset, statusFilter])

  async function handleCreate() {
    const content = draft.trim()
    if (!content || submitting) return
    setSubmitting(true)
    setError('')
    try {
      await createMemory(content, draftType)
      setDraft('')
      await refresh(0, statusFilter)
      setOffset(0)
    } catch (err) {
      setError(err instanceof Error ? err.message : '新增失败')
    } finally {
      setSubmitting(false)
    }
  }

  function startEdit(item: MemoryItem) {
    setEditing(item)
    setEditDraft(item.content)
    setEditType(item.memory_type)
  }

  async function handleSaveEdit() {
    if (!editing || submitting) return
    const content = editDraft.trim()
    if (!content) return
    setSubmitting(true)
    setError('')
    try {
      await updateMemory(editing.id, content, editType)
      setEditing(null)
      await refresh(offset, statusFilter)
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setSubmitting(false)
    }
  }

  async function handleDelete(item: MemoryItem) {
    if (!window.confirm(`确定删除这条记忆吗？\n${item.content.slice(0, 60)}`)) return
    setError('')
    try {
      await deleteMemory(item.id)
      await refresh(offset, statusFilter)
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    }
  }

  return (
    <div className="memory-root">
      <div className="trace-header">
        <button className="trace-back" onClick={() => navigate('/hub')}>←</button>
        <span className="trace-title">长期记忆</span>
        <button className="trace-refresh" onClick={() => void refresh()}>↻ 刷新</button>
      </div>

      <div className="memory-content">
        {error && <div className="trace-error">{error}</div>}

        <section className="memory-panel">
          <div className="memory-panel-title">
            <span>新增记忆</span>
          </div>
          <div className="memory-composer">
            <textarea
              className="memory-input"
              placeholder="记一条长期记忆，例如：回复尽量简洁"
              value={draft}
              rows={2}
              onChange={(e) => setDraft(e.target.value)}
            />
            <div className="memory-composer-row">
              <select className="memory-select" value={draftType} onChange={(e) => setDraftType(e.target.value)}>
                {Object.entries(TYPE_LABELS).map(([value, label]) => (
                  <option key={value} value={value}>{label}</option>
                ))}
              </select>
              <button
                className="memory-primary"
                disabled={submitting || draft.trim() === ''}
                onClick={() => void handleCreate()}
              >
                添加
              </button>
            </div>
          </div>
        </section>

        <section className="memory-panel">
          <div className="memory-panel-title">
            <span>记忆列表{total > 0 ? `（共 ${total} 条）` : ''}</span>
            <select
              className="memory-select"
              value={statusFilter}
              onChange={(e) => { setOffset(0); setStatusFilter(e.target.value) }}
            >
              <option value="">生效中 + 待确认</option>
              <option value="active">生效中</option>
              <option value="tentative">待确认</option>
              <option value="retracted">已删除</option>
              <option value="superseded">已更新</option>
            </select>
          </div>

          {loading ? (
            <div className="memory-empty">加载中…</div>
          ) : items.length === 0 ? (
            <div className="memory-empty">暂无记忆。对话中表达的长期事实会自动沉淀，也可以在上方手动添加。</div>
          ) : (
            <div className="memory-list">
              {items.map((item) => (
                <div key={item.id} className="memory-item">
                  {editing?.id === item.id ? (
                    <div className="memory-edit">
                      <textarea
                        className="memory-input"
                        value={editDraft}
                        rows={2}
                        onChange={(e) => setEditDraft(e.target.value)}
                      />
                      <div className="memory-composer-row">
                        <select className="memory-select" value={editType} onChange={(e) => setEditType(e.target.value)}>
                          {Object.entries(TYPE_LABELS).map(([value, label]) => (
                            <option key={value} value={value}>{label}</option>
                          ))}
                        </select>
                        <button className="memory-primary" disabled={submitting} onClick={() => void handleSaveEdit()}>
                          保存
                        </button>
                        <button className="memory-secondary" onClick={() => setEditing(null)}>取消</button>
                      </div>
                    </div>
                  ) : (
                    <>
                      <div className="memory-item-top">
                        <span className={`memory-type memory-type-${item.memory_type}`}>
                          {TYPE_LABELS[item.memory_type] ?? item.memory_type}
                        </span>
                        {statusBadge(item.status)}
                      </div>
                      <div className="memory-item-content">{item.content}</div>
                      <div className="memory-item-meta">
                        <span>{formatTime(item.updated_at)}</span>
                        <span className="memory-item-actions">
                          {item.status !== 'retracted' && item.status !== 'superseded' && (
                            <>
                              <button className="memory-secondary" onClick={() => startEdit(item)}>编辑</button>
                              <button className="memory-secondary memory-danger" onClick={() => void handleDelete(item)}>删除</button>
                            </>
                          )}
                        </span>
                      </div>
                    </>
                  )}
                </div>
              ))}
            </div>
          )}

          {total > PAGE_SIZE && (
            <div className="memory-pager">
              <button className="memory-secondary" disabled={offset === 0} onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}>
                上一页
              </button>
              <span className="memory-page-info">
                {offset + 1}–{Math.min(offset + PAGE_SIZE, total)} / {total}
              </span>
              <button
                className="memory-secondary"
                disabled={offset + PAGE_SIZE >= total}
                onClick={() => setOffset(offset + PAGE_SIZE)}
              >
                下一页
              </button>
            </div>
          )}
        </section>
      </div>
    </div>
  )
}
