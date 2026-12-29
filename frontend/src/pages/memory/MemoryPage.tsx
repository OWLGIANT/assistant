/** 长期记忆管理页：查看、新增、编辑与删除，包含用户画像和统计。 */
import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { createMemory, deleteMemory, listMemories, updateMemory } from '@/services/memory'
import type { MemoryItem } from '@/types/memory'
import { MemoryCard } from './MemoryCard'
import { UserProfileTab } from './UserProfileTab'
import { MemoryStatsTab } from './MemoryStatsTab'

const PAGE_SIZE = 20

const TYPE_LABELS: Record<string, string> = {
  fact: '事实',
  preference: '偏好',
  rule: '规则',
  project: '项目',
}

type TabType = 'memories' | 'profile' | 'stats'

export function MemoryPage() {
  const navigate = useNavigate()
  const [activeTab, setActiveTab] = useState<TabType>('memories')

  // 记忆列表相关状态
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
    if (activeTab === 'memories') {
      void refresh(offset, statusFilter)
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [offset, statusFilter, activeTab])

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

  function cancelEdit() {
    setEditing(null)
    setEditDraft('')
  }

  async function handleEdit() {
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
      setError(err instanceof Error ? err.message : '更新失败')
    } finally {
      setSubmitting(false)
    }
  }

  async function handleDelete(id: number) {
    if (submitting) return
    setSubmitting(true)
    setError('')
    try {
      await deleteMemory(id)
      await refresh(offset, statusFilter)
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="memory-page">
      <div className="memory-container">
        {/* 页面头部 */}
        <header className="memory-header">
          <button type="button" className="memory-back" onClick={() => navigate(-1)}>
            ← 长期记忆
          </button>
          <button type="button" className="memory-refresh" onClick={() => refresh()}>
            ↻ 刷新
          </button>
        </header>

        {/* 标签页导航 */}
        <nav className="memory-tabs">
          <button
            type="button"
            className={`memory-tab ${activeTab === 'memories' ? 'active' : ''}`}
            onClick={() => setActiveTab('memories')}
          >
            📝 长期记忆
          </button>
          <button
            type="button"
            className={`memory-tab ${activeTab === 'profile' ? 'active' : ''}`}
            onClick={() => setActiveTab('profile')}
          >
            👤 用户画像
          </button>
          <button
            type="button"
            className={`memory-tab ${activeTab === 'stats' ? 'active' : ''}`}
            onClick={() => setActiveTab('stats')}
          >
            📊 统计
          </button>
        </nav>

        {/* 标签页内容 */}
        <div className="memory-tab-content">
          {/* 长期记忆标签页 */}
          {activeTab === 'memories' && (
            <div className="memory-list-tab">
              {error && <div className="memory-error">{error}</div>}

              {/* 新增记忆表单 */}
              <section className="memory-section">
                <h2 className="memory-section-title">新增记忆</h2>
                <div className="memory-form">
                  <textarea
                    className="memory-textarea"
                    placeholder="记一条长期记忆，例如：回复尽量简洁"
                    rows={3}
                    value={draft}
                    onChange={(e) => setDraft(e.target.value)}
                    onKeyDown={(e) => {
                      if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
                        void handleCreate()
                      }
                    }}
                  />
                  <div className="memory-form-actions">
                    <select className="memory-select" value={draftType} onChange={(e) => setDraftType(e.target.value)}>
                      {Object.entries(TYPE_LABELS).map(([value, label]) => (
                        <option key={value} value={value}>
                          {label}
                        </option>
                      ))}
                    </select>
                    <button
                      type="button"
                      className="memory-primary"
                      onClick={handleCreate}
                      disabled={!draft.trim() || submitting}
                    >
                      添加
                    </button>
                  </div>
                </div>
              </section>

              {/* 记忆列表 */}
              <section className="memory-section">
                <div className="memory-list-header">
                  <h2 className="memory-section-title">记忆列表</h2>
                  <select
                    className="memory-filter-select"
                    value={statusFilter}
                    onChange={(e) => {
                      setStatusFilter(e.target.value)
                      setOffset(0)
                    }}
                  >
                    <option value="">全部状态</option>
                    <option value="active">生效中</option>
                    <option value="tentative">待确认</option>
                    <option value="retracted">已删除</option>
                  </select>
                </div>

                {loading && <div className="memory-loading">加载中...</div>}

                {!loading && items.length === 0 && (
                  <div className="memory-empty">
                    <p>暂无记忆，对话中表达的长期需求会自动沉淀，也可以线上手动添加。</p>
                  </div>
                )}

                {!loading && items.length > 0 && (
                  <div className="memory-list">
                    {items.map((item) => (
                      <div key={item.id}>
                        {editing?.id === item.id ? (
                          /* 编辑模式 */
                          <div className="memory-edit-card">
                            <textarea
                              className="memory-edit-textarea"
                              value={editDraft}
                              onChange={(e) => setEditDraft(e.target.value)}
                              rows={4}
                            />
                            <div className="memory-edit-actions">
                              <select
                                className="memory-select"
                                value={editType}
                                onChange={(e) => setEditType(e.target.value)}
                              >
                                {Object.entries(TYPE_LABELS).map(([value, label]) => (
                                  <option key={value} value={value}>
                                    {label}
                                  </option>
                                ))}
                              </select>
                              <button
                                type="button"
                                className="memory-secondary"
                                onClick={cancelEdit}
                              >
                                取消
                              </button>
                              <button
                                type="button"
                                className="memory-primary"
                                onClick={handleEdit}
                                disabled={!editDraft.trim() || submitting}
                              >
                                保存
                              </button>
                            </div>
                          </div>
                        ) : (
                          /* 展示模式 - 使用新的 MemoryCard 组件 */
                          <MemoryCard
                            memory={item}
                            onEdit={startEdit}
                            onDelete={handleDelete}
                          />
                        )}
                      </div>
                    ))}
                  </div>
                )}

                {/* 分页 */}
                {total > PAGE_SIZE && (
                  <div className="memory-pager">
                    <button
                      className="memory-secondary"
                      disabled={offset === 0}
                      onClick={() => setOffset(Math.max(0, offset - PAGE_SIZE))}
                    >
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
          )}

          {/* 用户画像标签页 */}
          {activeTab === 'profile' && <UserProfileTab />}

          {/* 统计标签页 */}
          {activeTab === 'stats' && <MemoryStatsTab />}
        </div>
      </div>
    </div>
  )
}
