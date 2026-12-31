/** 任务管理页面 - 统一代码任务：需求 → AI 生成代码 → 确认 → 隔离执行 */
import { useCallback, useEffect, useState } from 'react'
import { request } from '@/services/http'
import './TasksPage.css'

interface TaskOutput {
  status?: string
  exit_code?: number | null
  detail?: string
  stdout_tail?: string
  stderr_tail?: string
}

interface BackgroundTask {
  id: string
  user_id: string
  template_id: string
  name?: string
  status: 'draft' | 'pending' | 'running' | 'completed' | 'failed' | 'timeout' | 'cancelled'
  requirement?: string
  code?: string
  mode?: 'one_shot' | 'recurring' | 'service'
  preflight_status?: string
  preflight_output?: TaskOutput
  fix_count: number
  runtime: 'docker' | 'k3s'
  image?: string
  memory_gb: number
  cpu: number
  timeout_minutes: number
  confirm_status: string
  output?: TaskOutput
  progress: number
  progress_message?: string
  logs?: string
  error?: string
  retry_count: number
  max_retries: number
  is_recurring: boolean
  schedule?: string
  enabled: boolean
  created_at: string
  started_at?: string
  completed_at?: string
  duration_ms?: number
}

interface TaskStats {
  total: number
  draft: number
  pending: number
  running: number
  completed: number
  failed: number
  timeout: number
}

interface TaskTemplate {
  id: string
  name: string
  category: string
  description: string
  image: string
  deps: string
  runtime: string
  guidance: string
}

type TaskFilter = 'all' | 'draft' | 'pending' | 'running' | 'completed' | 'failed'

function displayStatus(task: BackgroundTask): string {
  if (!task.is_recurring || task.status === 'draft') return task.status
  return task.enabled ? 'running' : 'disabled'
}

function statusLabel(status: string) {
  const map: Record<string, { text: string; emoji: string }> = {
    draft: { text: '待确认', emoji: '📝' },
    pending: { text: '等待中', emoji: '⏳' },
    running: { text: '运行中', emoji: '🔄' },
    completed: { text: '已完成', emoji: '✅' },
    failed: { text: '失败', emoji: '❌' },
    timeout: { text: '超时', emoji: '⏱️' },
    cancelled: { text: '已取消', emoji: '🚫' },
    disabled: { text: '已停用', emoji: '⏸️' },
  }
  return map[status] || { text: status, emoji: '❓' }
}

export default function TasksPage() {
  const [allTasks, setTasks] = useState<BackgroundTask[]>([])
  const [stats, setStats] = useState<TaskStats | null>(null)
  const [filter, setFilter] = useState<TaskFilter>('all')
  const [loading, setLoading] = useState(true)
  const [linkedTaskId] = useState(() => new URLSearchParams(window.location.search).get('task'))
  const [selectedTaskId, setSelectedTaskId] = useState<string | null>(linkedTaskId)
  const [linkedTask, setLinkedTask] = useState<BackgroundTask | null>(null)
  const [linkedError, setLinkedError] = useState('')
  useEffect(() => {
    if (!linkedTaskId) return
    let cancelled = false
    void request<BackgroundTask>(`/v1/tasks/${encodeURIComponent(linkedTaskId)}`).then((task) => {
      if (!cancelled) setLinkedTask(task)
    }).catch((error) => {
      if (!cancelled) setLinkedError(error instanceof Error ? error.message : '任务详情加载失败')
    })
    return () => { cancelled = true }
  }, [linkedTaskId])
  const selectedTask = allTasks.find((task) => task.id === selectedTaskId) ?? (linkedTask?.id === selectedTaskId ? linkedTask : null)
  const tasks = filter === 'all' ? allTasks : allTasks.filter((task) => displayStatus(task) === filter)
  const [showCreateModal, setShowCreateModal] = useState(false)

  const loadTasks = useCallback(async () => {
    try {
      const queryParams = new URLSearchParams({ limit: '50' })
      const url = `/v1/tasks?${queryParams.toString()}`
      const res = await request<{ total: number; items: BackgroundTask[] }>(url)
      setTasks(res.items ?? [])
    } catch (err) {
      console.error('加载任务失败:', err)
    }
  }, [])

  const loadStats = useCallback(async () => {
    try {
      const res = await request<TaskStats>('/v1/tasks/stats')
      setStats(res)
    } catch (err) {
      console.error('加载统计失败:', err)
    }
  }, [])

  useEffect(() => {
    setLoading(true)
    Promise.all([loadTasks(), loadStats()]).finally(() => setLoading(false))
  }, [loadTasks, loadStats])

  useEffect(() => {
    const hasActive = allTasks.some((task) => ['running', 'pending'].includes(displayStatus(task)))
    if (!hasActive) return
    const timer = setInterval(() => {
      loadTasks()
      loadStats()
    }, 3000)
    return () => clearInterval(timer)
  }, [allTasks, loadTasks, loadStats])

  const cancelTask = async (id: string) => {
    try {
      await request(`/v1/tasks/${id}/cancel`, { method: 'POST' })
      await Promise.all([loadTasks(), loadStats()])
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : '取消失败')
    }
  }

  const retryTask = async (id: string) => {
    try {
      await request(`/v1/tasks/${id}/retry`, { method: 'POST' })
      await Promise.all([loadTasks(), loadStats()])
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : '重试失败')
    }
  }

  // AI 修复：读取失败日志重新生成代码，产生新草稿
  const fixTask = async (id: string) => {
    try {
      await request(`/v1/tasks/${id}/fix`, { method: 'POST' })
      await Promise.all([loadTasks(), loadStats()])
      alert('AI 已生成修复后的新草稿，请确认后执行')
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : '修复失败')
    }
  }

  const confirmTask = async (id: string) => {
    try {
      await request(`/v1/tasks/${id}/confirm`, { method: 'POST' })
      await Promise.all([loadTasks(), loadStats()])
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : '确认失败')
    }
  }

  const deleteTask = async (id: string) => {
    if (!confirm('确定删除此任务吗？')) return
    try {
      await request(`/v1/tasks/${id}`, { method: 'DELETE' })
      await Promise.all([loadTasks(), loadStats()])
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : '删除失败')
    }
  }

  const toggleTask = async (id: string, enabled: boolean) => {
    try {
      await request(`/v1/tasks/${id}/${enabled ? 'enable' : 'disable'}`, { method: 'POST' })
      await Promise.all([loadTasks(), loadStats()])
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : (enabled ? '启用失败' : '停用失败'))
    }
  }

  const formatTime = (time?: string) => {
    if (!time) return '-'
    const date = new Date(time)
    const now = new Date()
    const diff = now.getTime() - date.getTime()
    const mins = Math.floor(diff / 60000)
    if (mins < 1) return '刚刚'
    if (mins < 60) return `${mins}分钟前`
    const hours = Math.floor(mins / 60)
    if (hours < 24) return `${hours}小时前`
    const days = Math.floor(hours / 24)
    return `${days}天前`
  }

  const formatDuration = (ms?: number) => {
    if (!ms) return '-'
    if (ms < 1000) return `${ms}ms`
    const sec = Math.floor(ms / 1000)
    if (sec < 60) return `${sec}秒`
    const min = Math.floor(sec / 60)
    return `${min}分${sec % 60}秒`
  }

  if (loading) {
    return (
      <div className="tasks-page">
        <div className="tasks-loading">加载中...</div>
      </div>
    )
  }

  return (
    <div className="tasks-page">
      <div className="tasks-header">
        <h1>📋 任务管理</h1>
        <button className="btn-primary" onClick={() => setShowCreateModal(true)}>
          + 新建任务
        </button>
      </div>

      <p className="tasks-subtitle">
        一次性任务适合量化回测；周期任务会按计划创建独立的短时运行，适合行情播报。Python 代码不会作为常驻进程运行。
      </p>

      {stats && (
        <div className="tasks-stats">
          <div className="stat-item">
            <span className="stat-label">全部</span>
            <span className="stat-value">{stats.total}</span>
          </div>
          <div className="stat-item">
            <span className="stat-label">待确认</span>
            <span className="stat-value stat-draft">{stats.draft}</span>
          </div>
          <div className="stat-item">
            <span className="stat-label">运行中</span>
            <span className="stat-value stat-running">{stats.running}</span>
          </div>
          <div className="stat-item">
            <span className="stat-label">已完成</span>
            <span className="stat-value stat-completed">{stats.completed}</span>
          </div>
          <div className="stat-item">
            <span className="stat-label">失败</span>
            <span className="stat-value stat-failed">{stats.failed}</span>
          </div>
        </div>
      )}

      <div className="tasks-filters">
        {(['all', 'draft', 'pending', 'running', 'completed', 'failed'] as TaskFilter[]).map((f) => (
          <button
            key={f}
            className={`filter-btn ${filter === f ? 'active' : ''}`}
            onClick={() => setFilter(f)}
          >
            {f === 'all' ? '全部' : statusLabel(f).text}
          </button>
        ))}
      </div>

      <div className="tasks-list">
        {tasks.length === 0 ? (
          <div className="tasks-empty">暂无任务，点击「新建任务」开始</div>
        ) : (
          tasks.map((task) => {
            const visibleStatus = displayStatus(task)
            const label = statusLabel(visibleStatus)
            return (
              <div key={task.id} className="task-card">
                <div className="task-card-header">
                  <span className="task-icon">{task.runtime === 'k3s' ? '☸️' : '🐳'}</span>
                  <span className="task-name">{task.name || task.template_id}</span>
                  <span className={`task-status status-${visibleStatus}`}>
                    {label.emoji} {label.text}
                  </span>
                </div>

                {task.requirement && <div className="task-requirement">{task.requirement}</div>}

                <div className="task-meta">
                  <span>ID: {task.id.slice(0, 8)}</span>
                  <span>环境: {task.runtime}</span>
                  <span>创建: {formatTime(task.created_at)}</span>
                  {(task.mode === 'recurring' || task.is_recurring) && (
                    <span>循环任务</span>
                  )}
                  {task.mode === 'service' && <span>持续运行</span>}
                  {task.fix_count > 0 && <span>🔧 已修复 {task.fix_count} 次</span>}
                </div>

                {task.status === 'running' && !task.is_recurring && task.mode !== 'service' && (
                  <div className="task-progress">
                    <div className="progress-bar">
                      <div className="progress-fill" style={{ width: `${task.progress}%` }} />
                    </div>
                    <span className="progress-text">{task.progress_message || `${task.progress}%`}</span>
                  </div>
                )}

                <div className="task-info">
                  {!task.is_recurring && task.mode !== 'service' && task.duration_ms && <span>耗时: {formatDuration(task.duration_ms)}</span>}
                </div>

                {task.error && <div className="task-error">❌ {task.error}</div>}

                <div className="task-actions">
                  <button className="btn-secondary" onClick={() => setSelectedTaskId(task.id)}>
                    查看详情
                  </button>
                  {task.status === 'draft' && (
                    <button className="btn-primary" onClick={() => confirmTask(task.id)}>
                      ✓ 确认执行
                    </button>
                  )}
                  {task.is_recurring && task.status !== 'draft' && (
                    <button
                      className={task.enabled ? 'btn-danger' : 'btn-primary'}
                      onClick={() => toggleTask(task.id, !task.enabled)}
                    >
                      {task.enabled ? '停用' : '启用'}
                    </button>
                  )}
                  {!task.is_recurring && (task.status === 'pending' || task.status === 'running') && (
                    <button className="btn-danger" onClick={() => cancelTask(task.id)}>
                      {task.mode === 'service' ? '停止服务' : '取消'}
                    </button>
                  )}
                  {(task.status === 'failed' || task.status === 'timeout') && (
                    <>
                      <button className="btn-primary" onClick={() => fixTask(task.id)}>
                        🔧 AI 修复
                      </button>
                      <button className="btn-secondary" onClick={() => retryTask(task.id)}>
                        原样重试
                      </button>
                    </>
                  )}
                  {['completed', 'failed', 'timeout', 'cancelled', 'draft'].includes(task.status) && (
                    <button className="btn-danger" onClick={() => deleteTask(task.id)}>
                      删除
                    </button>
                  )}
                </div>
              </div>
            )
          })
        )}
      </div>

      {linkedError && <p role="alert">{linkedError}</p>}
      {selectedTask && <TaskDetailModal task={selectedTask} onClose={() => setSelectedTaskId(null)} />}

      {showCreateModal && (
        <CreateTaskModal
          onClose={() => setShowCreateModal(false)}
          onSuccess={() => {
            setShowCreateModal(false)
            loadTasks()
            loadStats()
          }}
        />
      )}
    </div>
  )
}

// 任务详情弹窗：代码 / 输出 / 日志
function TaskDetailModal({ task: initialTask, onClose }: { task: BackgroundTask; onClose: () => void }) {
  const [detailTask, setDetailTask] = useState(initialTask)

  useEffect(() => {
    let active = true
    request<BackgroundTask>(`/v1/tasks/${initialTask.id}`)
      .then((latest) => { if (active) setDetailTask(latest) })
      .catch((err) => console.error('加载任务详情失败:', err))
    return () => { active = false }
  }, [initialTask.id])

  const task = detailTask
  return (
    <div className="modal-overlay" onClick={onClose}>
      <div className="modal-content modal-large" onClick={(e) => e.stopPropagation()}>
        <div className="modal-header">
          <h2>任务详情</h2>
          <button className="modal-close" onClick={onClose}>✕</button>
        </div>
        <div className="modal-body">
          <div className="detail-section">
            <h3>基本信息</h3>
            <div className="detail-grid">
              <div><strong>任务 ID:</strong> {task.id}</div>
              <div><strong>模板:</strong> {task.template_id}</div>
              <div><strong>状态:</strong> {statusLabel(displayStatus(task)).text}</div>
              <div><strong>运行方式:</strong> {task.mode === 'service' ? '持续运行' : task.mode === 'recurring' || task.is_recurring ? '循环运行' : '单次运行'}</div>
              <div><strong>执行环境:</strong> {task.runtime}{task.image ? `（${task.image}）` : ''}</div>
              <div><strong>资源:</strong> {task.memory_gb}GB 内存 / {task.cpu} 核 / 超时 {task.timeout_minutes} 分钟</div>
              <div><strong>创建时间:</strong> {new Date(task.created_at).toLocaleString()}</div>
              {task.completed_at && <div><strong>完成时间:</strong> {new Date(task.completed_at).toLocaleString()}</div>}
            </div>
          </div>

          {task.requirement && (
            <div className="detail-section">
              <h3>需求描述</h3>
              <pre className="detail-logs">{task.requirement}</pre>
            </div>
          )}

          {task.code && (
            <div className="detail-section">
              <h3>AI 生成的代码</h3>
              <pre className="detail-code">{task.code}</pre>
            </div>
          )}

          {task.output && (
            <div className="detail-section">
              <h3>输出结果</h3>
              {task.output.stdout_tail && <pre className="detail-code">{task.output.stdout_tail}</pre>}
              <pre className="detail-logs">{JSON.stringify(task.output, null, 2)}</pre>
            </div>
          )}

          {task.logs && (
            <div className="detail-section">
              <h3>执行日志</h3>
              <pre className="detail-logs">{task.logs}</pre>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

// 新建任务弹窗：选模板 → 填需求与环境 → 生成代码 → 确认
function CreateTaskModal({ onClose, onSuccess }: { onClose: () => void; onSuccess: () => void }) {
  const [templates, setTemplates] = useState<Record<string, TaskTemplate[]>>({})
  const [selectedTemplate, setSelectedTemplate] = useState<TaskTemplate | null>(null)
  const [requirement, setRequirement] = useState('')
  const [name, setName] = useState('')
  const [runtime, setRuntime] = useState<'docker' | 'k3s'>('docker')
  const [memoryGB, setMemoryGB] = useState(1)
  const [cpu, setCpu] = useState(1)
  const [timeoutMinutes, setTimeoutMinutes] = useState(30)
  const [generated, setGenerated] = useState<BackgroundTask | null>(null)
  const [editableCode, setEditableCode] = useState('')
  const [preflightResult, setPreflightResult] = useState<TaskOutput | null>(null)
  const [submitting, setSubmitting] = useState(false)

  useEffect(() => {
    request<{ categories: Record<string, TaskTemplate[]> }>('/v1/tasks/templates')
      .then((res) => setTemplates(res.categories || {}))
      .catch((err) => console.error('加载模板失败:', err))
  }, [])

  const pickTemplate = (t: TaskTemplate) => {
    setSelectedTemplate(t)
    setRuntime(t.runtime === 'k3s' ? 'k3s' : 'docker')
  }

  // 调用大模型生成代码 → 草稿
  const handleGenerate = async () => {
    if (!selectedTemplate) return
    setSubmitting(true)
    try {
      const payload = {
        template_id: selectedTemplate.id,
        name: name || selectedTemplate.name,
        requirement,
        runtime,
        memory_gb: memoryGB,
        cpu,
        timeout_minutes: timeoutMinutes,
      }
      const task = await request<BackgroundTask>('/v1/tasks/generate', {
        method: 'POST',
        body: payload,
      })
      setGenerated(task)
      setEditableCode(task.code || '')
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : '生成失败')
    } finally {
      setSubmitting(false)
    }
  }

  // 保存修改后的代码并确认执行
  const handleConfirm = async () => {
    if (!generated) return
    setSubmitting(true)
    try {
      if (editableCode && editableCode !== generated.code) {
        await request(`/v1/tasks/${generated.id}/code`, {
          method: 'PUT',
          body: { code: editableCode },
        })
      }
      await request(`/v1/tasks/${generated.id}/confirm`, { method: 'POST' })
      onSuccess()
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : '确认失败')
    } finally {
      setSubmitting(false)
    }
  }

  const handlePreflight = async () => {
    if (!generated) return
    setSubmitting(true)
    setPreflightResult(null)
    try {
      if (editableCode !== generated.code) {
        await request(`/v1/tasks/${generated.id}/code`, {
          method: 'PUT',
          body: { code: editableCode },
        })
        setGenerated({ ...generated, code: editableCode, preflight_status: '' })
      }
      const result = await request<TaskOutput>(`/v1/tasks/${generated.id}/preflight`, { method: 'POST' })
      setPreflightResult(result)
      setGenerated({ ...generated, code: editableCode, preflight_status: result.status === 'completed' && result.exit_code === 0 ? 'passed' : 'failed' })
    } catch (err) {
      alert(err instanceof Error && err.message ? err.message : '预检失败')
    } finally {
      setSubmitting(false)
    }
  }

  return (
    <div className="modal-overlay" onClick={onClose}>
      <div className="modal-content modal-large" onClick={(e) => e.stopPropagation()}>
        <div className="modal-header">
          <h2>新建任务</h2>
          <button className="modal-close" onClick={onClose}>✕</button>
        </div>
        <div className="modal-body">
          {!selectedTemplate ? (
            <>
              <h3>选择任务模板</h3>
              <div className="type-grid">
                {Object.entries(templates).map(([category, items]) => (
                  <div key={category} className="type-category">
                    <h4>{category}</h4>
                    <div className="type-items">
                      {items.map((t) => (
                        <button key={t.id} className="type-card" onClick={() => pickTemplate(t)}>
                          <span className="type-name">{t.name}</span>
                          <span className="type-desc">{t.description}</span>
                          <span className="type-meta">镜像: {t.image}</span>
                        </button>
                      ))}
                    </div>
                  </div>
                ))}
              </div>
            </>
          ) : !generated ? (
            <>
              <h3>描述需求：{selectedTemplate.name}</h3>
              <div className="form-group">
                <label>任务名称（可选）</label>
                <input
                  type="text"
                  placeholder="例如：双均线策略回测"
                  value={name}
                  onChange={(e) => setName(e.target.value)}
                />
              </div>
              <div className="form-group">
                <label>需求描述 *（AI 将据此生成 Python 代码）</label>
                <textarea
                  rows={5}
                  placeholder={'例如：\n回测一个双均线策略（5 日均线上穿 20 日均线买入，下穿卖出），\n初始资金 10 万，输出收益率、最大回撤、夏普比率。\n\n也可以描述循环计划，例如：每个工作日上午 9:30 获取行情并播报。'}
                  value={requirement}
                  onChange={(e) => setRequirement(e.target.value)}
                />
                <small>循环计划或持续运行需求直接写在需求里；普通脚本和回测只执行一次。</small>
              </div>
              <div className="form-row">
                <div className="form-group">
                  <label>执行环境</label>
                  <select value={runtime} onChange={(e) => setRuntime(e.target.value as 'docker' | 'k3s')}>
                    <option value="docker">Docker 沙箱（轻量快速）</option>
                    <option value="k3s">K8s 集群（重负载）</option>
                  </select>
                </div>
                <div className="form-group">
                  <label>内存 (GB)</label>
                  <input type="number" step="0.5" min="0.5" max="4" value={memoryGB}
                    onChange={(e) => setMemoryGB(parseFloat(e.target.value))} />
                </div>
                <div className="form-group">
                  <label>CPU (核)</label>
                  <input type="number" step="0.5" min="0.5" max="2" value={cpu}
                    onChange={(e) => setCpu(parseFloat(e.target.value))} />
                </div>
                <div className="form-group">
                  <label>超时 (分钟)</label>
                  <input type="number" min="1" max="120" value={timeoutMinutes}
                    onChange={(e) => setTimeoutMinutes(parseInt(e.target.value))} />
                </div>
              </div>
              <div className="modal-footer">
                <button className="btn-secondary" disabled={submitting} onClick={() => setSelectedTemplate(null)}>返回</button>
                <button className="btn-primary" disabled={submitting || !requirement.trim()} onClick={handleGenerate}>
                  {submitting ? 'AI 生成中...' : '🤖 生成代码'}
                </button>
              </div>
            </>
          ) : (
            <>
              <h3>确认代码（可修改后执行）</h3>
              <p className="tasks-subtitle">
                先试运行当前代码，检查能否正常启动。通过后可以确认任务。
                {generated.mode === 'recurring' && ' 已识别循环计划；任务启用期间显示运行状态，不显示执行进度。'}
                {generated.mode === 'service' && ' 已识别为持续运行服务；页面显示服务状态，不显示百分比进度。'}
              </p>
              <div className="form-group">
                <textarea
                  className="code-editor"
                  rows={16}
                  value={editableCode}
                  disabled={submitting}
                  onChange={(e) => { setEditableCode(e.target.value); setPreflightResult(null); setGenerated({ ...generated, preflight_status: '' }) }}
                  spellCheck={false}
                />
              </div>
              {preflightResult && (
                <div className={`preflight-result ${preflightResult.status === 'completed' && preflightResult.exit_code === 0 ? 'preflight-passed' : 'preflight-failed'}`}>
                  <strong>{preflightResult.status === 'completed' && preflightResult.exit_code === 0 ? '预检通过' : '预检未通过'}</strong>
                  {preflightResult.detail && <p>{preflightResult.detail}</p>}
                  {preflightResult.stdout_tail && <pre>{preflightResult.stdout_tail}</pre>}
                  {preflightResult.stderr_tail && <pre>{preflightResult.stderr_tail}</pre>}
                </div>
              )}
              <div className="modal-footer">
                <button className="btn-secondary" disabled={submitting} onClick={() => { setGenerated(null); setPreflightResult(null) }}>重新生成</button>
                <button className="btn-secondary" disabled={submitting || !editableCode.trim()} onClick={handlePreflight}>
                  {submitting ? '检查中...' : '🧪 试运行检查'}
                </button>
                <button className="btn-primary" disabled={submitting || generated.preflight_status !== 'passed'} onClick={handleConfirm}>
                  {submitting ? '提交中...' : '✓ 确认执行'}
                </button>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  )
}
