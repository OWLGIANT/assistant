/** 工具与 MCP 管理台：三级开关、运行可用性、搜索筛选和参数预览。 */
import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { useAuthStore } from '@/store/authStore'
import { ApiError } from '@/services/http'
import {
  getToolConfig,
  resetToolConfig,
  updateToolConfig,
} from '@/services/tool'
import type {
  ToolConfig,
  ToolConfigScope,
  ToolItem,
  ToolSource,
} from '@/types/tool'

type SourceFilter = 'all' | ToolSource
type StatusFilter = 'all' | 'active' | 'disabled' | 'unavailable'
type SaveState = 'idle' | 'saving' | 'saved' | 'error'

const SOURCE_LABELS: Record<ToolSource, string> = {
  local: '内置工具',
  mcp: 'MCP 服务',
}

function errorMessage(error: unknown): string {
  return error instanceof ApiError ? error.message : '请求失败，请稍后重试'
}

function schemaProperties(tool: ToolItem): [string, Record<string, unknown>][] {
  return Object.entries(tool.input_schema.properties ?? {}) as [
    string,
    Record<string, unknown>,
  ][]
}

function Switch({
  checked,
  disabled,
  label,
  onChange,
}: {
  checked: boolean
  disabled?: boolean
  label: string
  onChange: () => void
}) {
  return (
    <button
      type="button"
      role="switch"
      aria-checked={checked}
      aria-label={label}
      className={`tools-switch${checked ? ' tools-switch-on' : ''}`}
      disabled={disabled}
      onClick={(event) => {
        event.stopPropagation()
        onChange()
      }}
    >
      <span className="tools-switch-knob" />
    </button>
  )
}

function ToolSchema({ tool }: { tool: ToolItem }) {
  const properties = schemaProperties(tool)
  const required = new Set(tool.input_schema.required ?? [])

  if (properties.length === 0) {
    return <div className="tools-schema-empty">此工具不需要输入参数</div>
  }

  return (
    <div className="tools-schema">
      <div className="tools-schema-head">模型入参 · JSON Schema</div>
      {properties.map(([name, schema]) => (
        <div className="tools-param" key={name}>
          <div className="tools-param-name">
            <code>{name}</code>
            <span>{String(schema.type ?? 'any')}</span>
            {required.has(name) && <em>必填</em>}
          </div>
          {typeof schema.description === 'string' && (
            <p>{schema.description}</p>
          )}
          {Array.isArray(schema.enum) && (
            <div className="tools-enum">
              {schema.enum.map((value) => (
                <code key={String(value)}>{String(value)}</code>
              ))}
            </div>
          )}
        </div>
      ))}
    </div>
  )
}

export function ToolsPage() {
  const navigate = useNavigate()
  const user = useAuthStore((state) => state.user)
  const userId = user?.id ?? ''

  const [config, setConfig] = useState<ToolConfig | null>(null)
  const [loading, setLoading] = useState(true)
  const [loadError, setLoadError] = useState('')
  const [source, setSource] = useState<SourceFilter>('all')
  const [status, setStatus] = useState<StatusFilter>('all')
  const [query, setQuery] = useState('')
  const [expanded, setExpanded] = useState<string | null>(null)
  const [saveState, setSaveState] = useState<SaveState>('idle')
  const [actionError, setActionError] = useState('')
  const [resetConfirm, setResetConfirm] = useState(false)
  const [pendingKeys, setPendingKeys] = useState<Map<string, number>>(new Map())
  const mutationQueue = useRef<Promise<void>>(Promise.resolve())
  const mutationSequence = useRef(0)

  const refresh = useCallback(async () => {
    setLoading(true)
    setLoadError('')
    try {
      setConfig(await getToolConfig(userId))
    } catch (error) {
      setLoadError(errorMessage(error))
    } finally {
      setLoading(false)
    }
  }, [userId])

  useEffect(() => {
    if (!user) {
      navigate('/login', { replace: true })
      return
    }
    void refresh()
  }, [user, navigate, refresh])

  const totalTools = config?.tools.length ?? 0
  const activeTools = config?.tools.filter((tool) => tool.effective_enabled).length ?? 0
  const unavailableTools = config?.tools.filter((tool) => !tool.available).length ?? 0
  const disabledTools = config?.tools.filter(
    (tool) => tool.available && !tool.effective_enabled,
  ).length ?? 0

  const filteredServices = useMemo(() => {
    if (!config) return []
    const keyword = query.trim().toLowerCase()
    return config.services
      .map((service) => ({
        ...service,
        tools: config.tools.filter((tool) => tool.service === service.id),
      }))
      .filter((service) => source === 'all' || service.source === source)
      .map((service) => ({
        ...service,
        tools: service.tools.filter((tool) => {
          const matchesQuery =
            !keyword ||
            `${tool.name} ${tool.title} ${tool.description} ${service.name}`
              .toLowerCase()
              .includes(keyword)
          const matchesStatus =
            status === 'all' ||
            (status === 'active' && tool.effective_enabled) ||
            (status === 'disabled' &&
              tool.available &&
              (!tool.effective_enabled ||
                !tool.enabled ||
                !tool.category_enabled ||
                !tool.service_enabled)) ||
            (status === 'unavailable' && !tool.available)
          return matchesQuery && matchesStatus
        }),
      }))
      .filter((service) => service.tools.length > 0)
  }, [config, query, source, status])

  function applyChanges(current: ToolConfig, changes: {
    scope: ToolConfigScope
    target: string
    enabled: boolean
  }[]): ToolConfig {
    const next = structuredClone(current)
    for (const change of changes) {
      if (change.scope === 'category') {
        const category = next.categories.find((item) => item.source === change.target)
        if (category) category.enabled = change.enabled
        for (const tool of next.tools) {
          if (tool.source === change.target) tool.category_enabled = change.enabled
        }
      } else if (change.scope === 'service') {
        const service = next.services.find((item) => item.id === change.target)
        if (service) service.enabled = change.enabled
        for (const tool of next.tools) {
          if (tool.service === change.target) tool.service_enabled = change.enabled
        }
      } else {
        const tool = next.tools.find((item) => item.name === change.target)
        if (tool) tool.enabled = change.enabled
      }
    }
    for (const tool of next.tools) {
      tool.effective_enabled =
        tool.enabled && tool.category_enabled && tool.service_enabled && tool.available
    }
    for (const service of next.services) {
      service.active_count = next.tools.filter(
        (tool) => tool.service === service.id && tool.effective_enabled,
      ).length
    }
    for (const category of next.categories) {
      category.active_count = next.tools.filter(
        (tool) => tool.source === category.source && tool.effective_enabled,
      ).length
    }
    return next
  }

  function patchConfig(changes: {
    scope: ToolConfigScope
    target: string
    enabled: boolean
  }[]) {
    if (!config || changes.length === 0) return
    const keys = changes.map((change) => `${change.scope}:${change.target}`)
    const sequence = ++mutationSequence.current
    setPendingKeys((current) => {
      const next = new Map(current)
      for (const key of keys) next.set(key, sequence)
      return next
    })
    setSaveState('saving')
    setActionError('')
    setConfig((current) => current ? applyChanges(current, changes) : current)

    // 串行提交，且只有最后一次操作的响应可以替换当前界面快照。
    mutationQueue.current = mutationQueue.current.then(async () => {
      try {
        const latest = await updateToolConfig(userId, changes)
        if (sequence === mutationSequence.current) {
          setConfig(latest)
          setSaveState('saved')
          window.setTimeout(() => setSaveState('idle'), 1800)
        }
      } catch (error) {
        setActionError(errorMessage(error))
        if (sequence === mutationSequence.current) {
          const latest = await getToolConfig(userId).catch(() => null)
          if (latest) setConfig(latest)
          setSaveState('error')
        }
      } finally {
        setPendingKeys((current) => {
          const next = new Map(current)
          for (const key of keys) {
            if (next.get(key) === sequence) next.delete(key)
          }
          return next
        })
      }
    })
  }

  async function handleReset() {
    const sequence = ++mutationSequence.current
    setSaveState('saving')
    setActionError('')
    await mutationQueue.current
    try {
      const latest = await resetToolConfig(userId)
      if (sequence === mutationSequence.current) {
        setConfig(latest)
        setResetConfirm(false)
        setSaveState('saved')
      }
    } catch (error) {
      setActionError(errorMessage(error))
      setSaveState('error')
    }
  }

  if (!user) return null

  return (
    <div className="tools-root">
      <header className="hub-header tools-header">
        <button className="hub-back" onClick={() => navigate('/hub')}>←</button>
        <span className="hub-title">工具与 MCP</span>
        <span className="tools-header-hint">按用户独立保存 · 对下一轮对话生效</span>
        <span className={`tools-save-state tools-save-${saveState}`}>
          {saveState === 'saving' && '保存中…'}
          {saveState === 'saved' && '✓ 已保存'}
          {saveState === 'error' && '保存失败'}
        </span>
      </header>

      <main className="tools-content">
        <section className="tools-hero">
          <div className="tools-hero-copy">
            <span className="tools-eyebrow">CAPABILITY CONTROL</span>
            <h1>让 Agent 只使用你允许的能力</h1>
            <p>从 MCP 服务到单个工具精细控制。关闭父级会暂时停用整组，重新开启后恢复原有子项选择。</p>
          </div>
          <div className="tools-hero-icon" aria-hidden="true">
            <span>⌘</span>
          </div>
        </section>

        <section className="tools-stats" aria-label="工具状态概览">
          <div className="tools-stat">
            <span className="tools-stat-label">全部工具</span>
            <strong>{totalTools}</strong>
            <small>{config?.services.length ?? 0} 个服务 / 能力组</small>
          </div>
          <div className="tools-stat tools-stat-active">
            <span className="tools-stat-label">当前可调用</span>
            <strong>{activeTools}</strong>
            <small>已注入模型并允许执行</small>
          </div>
          <div className="tools-stat">
            <span className="tools-stat-label">已停用</span>
            <strong>{disabledTools}</strong>
            <small>包含跟随父级停用的工具</small>
          </div>
          <div className="tools-stat tools-stat-warning">
            <span className="tools-stat-label">待配置</span>
            <strong>{unavailableTools}</strong>
            <small>运行条件或密钥未就绪</small>
          </div>
        </section>

        {actionError && <div className="tools-error">{actionError}</div>}
        {loadError && (
          <div className="tools-error">
            {loadError}
            <button onClick={() => void refresh()}>重新加载</button>
          </div>
        )}

        <section className="tools-toolbar">
          <div className="tools-tabs-row">
            <div className="tools-tabs" role="tablist" aria-label="工具来源筛选">
              <button
                role="tab"
                aria-selected={source === 'all'}
                className={source === 'all' ? 'tools-tab-active' : ''}
                onClick={() => setSource('all')}
              >
                全部来源
                <span>{totalTools}</span>
              </button>
              {config?.categories.map((category) => (
                <button
                  key={category.source}
                  role="tab"
                  aria-selected={source === category.source}
                  className={source === category.source ? 'tools-tab-active' : ''}
                  onClick={() => setSource(category.source)}
                >
                  {category.name}
                  <span>{category.tool_count}</span>
                </button>
              ))}
            </div>
            <div className="tools-category-switches">
              {config?.categories.map((category) => (
                <div className="tools-category-switch" key={category.source}>
                  <span>{category.name}总开关</span>
                  <Switch
                    checked={category.enabled}
                    disabled={pendingKeys.has(`category:${category.source}`)}
                    label={`${category.enabled ? '停用' : '启用'}${category.name}`}
                    onChange={() => void patchConfig([{
                      scope: 'category',
                      target: category.source,
                      enabled: !category.enabled,
                    }])}
                  />
                </div>
              ))}
            </div>
          </div>

          <div className="tools-filter-row">
            <label className="tools-search">
              <span>⌕</span>
              <input
                value={query}
                onChange={(event) => setQuery(event.target.value)}
                placeholder="搜索工具名称、用途或服务…"
                aria-label="搜索工具"
              />
              {query && <button onClick={() => setQuery('')} aria-label="清空搜索">×</button>}
            </label>
            <select
              className="tools-status-select"
              value={status}
              onChange={(event) => setStatus(event.target.value as StatusFilter)}
              aria-label="按状态筛选"
            >
              <option value="all">全部状态</option>
              <option value="active">可调用</option>
              <option value="disabled">已停用</option>
              <option value="unavailable">待配置</option>
            </select>
            {resetConfirm ? (
              <div className="tools-reset-confirm">
                <span>恢复全部默认开关？</span>
                <button className="tools-button tools-button-danger" onClick={() => void handleReset()}>确认重置</button>
                <button className="tools-button" onClick={() => setResetConfirm(false)}>取消</button>
              </div>
            ) : (
              <button className="tools-button tools-reset" onClick={() => setResetConfirm(true)}>
                恢复默认
              </button>
            )}
          </div>
        </section>

        {loading && !config ? (
          <div className="tools-loading">
            <span className="tools-spinner" />
            正在读取工具注册表…
          </div>
        ) : filteredServices.length === 0 ? (
          <div className="tools-empty">
            <span>⌕</span>
            <strong>没有匹配的工具</strong>
            <p>试试其他关键词或状态筛选。</p>
          </div>
        ) : (
          <div className="tools-service-list">
            {filteredServices.map((service) => {
              const servicePending = pendingKeys.has(`service:${service.id}`)
              const category = config?.categories.find((item) => item.source === service.source)
              const allServiceTools = config?.tools.filter(
                (tool) => tool.service === service.id,
              ) ?? []
              const allToolsEnabled = allServiceTools.every((tool) => tool.enabled)
              return (
                <section className="tools-service-card" key={service.id}>
                  <header className="tools-service-head">
                    <div className={`tools-service-icon tools-service-${service.source}`}>
                      {service.source === 'mcp' ? '⬡' : '⌘'}
                    </div>
                    <div className="tools-service-copy">
                      <div className="tools-service-title-row">
                        <h2>{service.name}</h2>
                        <span className={`tools-badge tools-badge-${service.source}`}>
                          {SOURCE_LABELS[service.source]}
                        </span>
                        <span className={`tools-badge ${service.available ? 'tools-badge-ready' : 'tools-badge-warn'}`}>
                          {service.available ? '运行条件就绪' : '待配置'}
                        </span>
                      </div>
                      <p>{service.description}</p>
                    </div>
                    <div className="tools-service-meta">
                      <span><strong>{service.active_count}</strong> / {service.tool_count} 可用</span>
                      <Switch
                        checked={service.enabled}
                        disabled={servicePending}
                        label={`${service.enabled ? '停用' : '启用'}${service.name}`}
                        onChange={() => void patchConfig([{
                          scope: 'service',
                          target: service.id,
                          enabled: !service.enabled,
                        }])}
                      />
                    </div>
                  </header>

                  {!service.enabled && (
                    <div className="tools-inherited-note">
                      此服务已由上级开关停用；下方工具保留各自设置，重新启用服务后恢复。
                      {category && !category.enabled && ' 当前来源分类也处于停用状态。'}
                    </div>
                  )}
                  {!service.available && service.unavailable_reason && (
                    <div className="tools-unavailable-note">{service.unavailable_reason}</div>
                  )}

                  <div className="tools-item-list">
                    {service.tools.map((tool) => {
                      const isOpen = expanded === tool.name
                      const pending = pendingKeys.has(`tool:${tool.name}`)
                      const inheritedOff = !tool.category_enabled || !tool.service_enabled
                      const statusText = !tool.available
                        ? '待配置'
                        : tool.effective_enabled
                          ? '可调用'
                          : inheritedOff
                            ? '随上级停用'
                            : '已停用'
                      return (
                        <article className={`tools-item${isOpen ? ' tools-item-open' : ''}`} key={tool.name}>
                          <div className="tools-item-main">
                            <button
                              className="tools-item-info"
                              onClick={() => setExpanded(isOpen ? null : tool.name)}
                              aria-expanded={isOpen}
                            >
                              <span className="tools-item-title-row">
                                <strong>{tool.title}</strong>
                                <code>{tool.name}</code>
                              </span>
                              <span className="tools-item-description">{tool.description}</span>
                            </button>
                            <span className={`tools-status tools-status-${tool.effective_enabled ? 'active' : !tool.available ? 'warn' : 'off'}`}>
                              <i />
                              {statusText}
                            </span>
                            <button
                              className={`tools-detail-toggle${isOpen ? ' tools-detail-toggle-open' : ''}`}
                              onClick={() => setExpanded(isOpen ? null : tool.name)}
                              aria-label={`${isOpen ? '收起' : '展开'}${tool.title}参数`}
                            >
                              ⌄
                            </button>
                            <Switch
                              checked={tool.enabled}
                              disabled={pending}
                              label={`${tool.enabled ? '停用' : '启用'}${tool.title}`}
                              onChange={() => void patchConfig([{
                                scope: 'tool',
                                target: tool.name,
                                enabled: !tool.enabled,
                              }])}
                            />
                          </div>
                          {isOpen && (
                            <div className="tools-item-detail">
                              {tool.unavailable_reason && (
                                <div className="tools-item-warning">{tool.unavailable_reason}</div>
                              )}
                              <ToolSchema tool={tool} />
                            </div>
                          )}
                        </article>
                      )
                    })}
                  </div>

                  <footer className="tools-service-foot">
                    <button
                      onClick={() => void patchConfig(allServiceTools.map((tool) => ({
                        scope: 'tool',
                        target: tool.name,
                        enabled: !allToolsEnabled,
                      })))}
                    >
                      {allToolsEnabled ? '全部停用此组工具' : '全部启用此组工具'}
                    </button>
                    <span>
                      单工具开关会保留偏好；服务总开关只控制整组是否生效。
                    </span>
                  </footer>
                </section>
              )
            })}
          </div>
        )}

        <footer className="tools-page-foot">
          <span>修改仅影响当前账号的新对话与答题续跑，不会删除历史消息或工具调用记录。</span>
          <span>{config?.updated_at ? `最近保存 ${new Date(config.updated_at).toLocaleString()}` : '尚未保存过自定义配置'}</span>
        </footer>
      </main>
    </div>
  )
}
