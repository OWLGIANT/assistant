/** 模型供应商管理页：接入多协议模型服务（OpenAI 兼容 / Anthropic / Gemini），支持测试连接。 */
import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { deleteLLMKey, listLLMKeys } from '@/services/llmKey'
import type { LLMKeyItem } from '@/types/llmKey'
import type { ModelConfigItem, ModelProtocol, ProbeResult, ProviderWithModels } from '@/types/models'
import {
  createModelConfig,
  createModelProvider,
  deleteModelConfig,
  deleteModelProvider,
  listModelProviders,
  testModelConfig,
  testProvider,
  updateModelConfig,
  updateModelProvider,
} from '@/services/models'

function formatTime(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

const PROTOCOLS: { value: ModelProtocol; label: string; hint: string }[] = [
  { value: 'openai', label: 'OpenAI 兼容', hint: 'Chat Completions（/v1/chat/completions），适用 DeepSeek、Kimi、Qwen、各类网关' },
  { value: 'anthropic', label: 'Anthropic', hint: 'Messages API（/v1/messages），适用 Claude、BigModel Anthropic 端点' },
  { value: 'gemini', label: 'Gemini', hint: '暂未实现，仅保留配置' },
]

function probeText(result: ProbeResult): string {
  if (result.ok) {
    const usage = result.usage
    const usageText = usage ? `，输入 ${usage.input_tokens} / 输出 ${usage.output_tokens} tokens` : ''
    return `连接成功（${result.duration_ms} ms${usageText}）`
  }
  return `失败（${result.duration_ms} ms）：${result.error ?? '未知错误'}`
}

export function ModelsPage() {
  const navigate = useNavigate()
  const [providers, setProviderState] = useState<ProviderWithModels[]>([])
  const [items, setItems] = useState<LLMKeyItem[]>([])
  const [secretConfigured, setSecretConfigured] = useState(true)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')

  // 供应商表单
  const [name, setName] = useState('')
  const [protocol, setProtocol] = useState<ModelProtocol>('openai')
  const [baseUrl, setBaseUrl] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [submitting, setSubmitting] = useState(false)
  const [probing, setProbing] = useState(false)

  // 每个供应商下的模型条目表单（按供应商 ID 记录输入）
  const [modelDrafts, setModelDrafts] = useState<Record<number, { modelId: string; displayName: string }>>({})
  const [probeResults, setProbeResults] = useState<Record<string, string>>({})

  const refresh = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const [providers, legacy] = await Promise.all([
        listModelProviders(),
        listLLMKeys().catch(() => ({ items: [] as LLMKeyItem[], secret_configured: true })),
      ])
      setProviderState(providers.items)
      setSecretConfigured(providers.secret_configured && legacy.secret_configured)
      setItems(legacy.items)
    } catch (err) {
      setError(err instanceof Error ? err.message : '请求失败，请稍后重试')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  function setDraft(providerId: number, patch: Partial<{ modelId: string; displayName: string }>) {
    setModelDrafts((prev) => {
      const base = prev[providerId] ?? { modelId: '', displayName: '' }
      return { ...prev, [providerId]: { ...base, ...patch } }
    })
  }

  async function handleCreateProvider() {
    if (submitting) return
    if (!name.trim() || !baseUrl.trim() || !apiKey.trim()) {
      setError('名称、接口地址与 API Key 均不能为空')
      return
    }
    setSubmitting(true)
    setError('')
    setNotice('')
    try {
      await createModelProvider({
        name: name.trim(),
        protocol,
        base_url: baseUrl.trim(),
        api_key: apiKey.trim(),
      })
      setNotice('供应商已保存。API Key 已加密存储，仅保留末四位用于识别。')
      setName('')
      setBaseUrl('')
      setApiKey('')
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setSubmitting(false)
    }
  }

  async function handleProbeNewProvider() {
    if (probing) return
    if (!baseUrl.trim() || !apiKey.trim()) {
      setError('测试连接前请先填写接口地址与 API Key')
      return
    }
    setProbing(true)
    setError('')
    setNotice('')
    try {
      const result = await testProvider({
        protocol,
        base_url: baseUrl.trim(),
        api_key: apiKey.trim(),
        model_id: protocol === 'anthropic' ? 'claude-sonnet-5' : 'gpt-4o-mini',
      })
      setNotice(probeText(result))
    } catch (err) {
      setError(err instanceof Error ? err.message : '测试失败')
    } finally {
      setProbing(false)
    }
  }

  async function handleDeleteProvider(provider: ProviderWithModels) {
    if (!window.confirm(`确定删除供应商「${provider.name}」吗？其下所有模型条目会一并删除。`)) return
    setError('')
    try {
      await deleteModelProvider(provider.id)
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    }
  }

  async function handleToggleProvider(provider: ProviderWithModels) {
    setError('')
    try {
      await updateModelProvider(provider.id, {
        name: provider.name,
        protocol: provider.protocol,
        base_url: provider.base_url,
        enabled: !provider.enabled,
      })
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作失败')
    }
  }

  async function handleAddModel(provider: ProviderWithModels) {
    const draft = modelDrafts[provider.id]
    if (!draft?.modelId.trim()) {
      setError('请填写模型 ID')
      return
    }
    setError('')
    setNotice('')
    try {
      await createModelConfig(provider.id, {
        model_id: draft.modelId.trim(),
        display_name: draft.displayName.trim() || draft.modelId.trim(),
      })
      setNotice(`模型已添加到「${provider.name}」。`)
      setDraft(provider.id, { modelId: '', displayName: '' })
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '添加失败')
    }
  }

  async function handleTestModel(config: ModelConfigItem) {
    const key = `c${config.id}`
    setProbeResults((prev) => ({ ...prev, [key]: '测试中…' }))
    try {
      const result = await testModelConfig(config.id)
      setProbeResults((prev) => ({ ...prev, [key]: probeText(result) }))
    } catch (err) {
      setProbeResults((prev) => ({ ...prev, [key]: err instanceof Error ? err.message : '测试失败' }))
    }
  }

  async function handleToggleModel(config: ModelConfigItem) {
    setError('')
    try {
      await updateModelConfig(config.id, { model_id: config.model_id, enabled: !config.enabled })
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '操作失败')
    }
  }

  async function handleDeleteModel(config: ModelConfigItem) {
    if (!window.confirm(`确定删除模型「${config.display_name}」吗？`)) return
    setError('')
    try {
      await deleteModelConfig(config.id)
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    }
  }

  async function handleDeleteLegacy(item: LLMKeyItem) {
    if (!window.confirm(`确定删除端点「${item.name}」吗？`)) return
    setError('')
    try {
      await deleteLLMKey(item.id)
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    }
  }

  const activeProtocol = PROTOCOLS.find((p) => p.value === protocol)

  return (
    <div className="memory-root">
      <div className="trace-header">
        <button className="trace-back" onClick={() => navigate('/hub')}>←</button>
        <span className="trace-title">模型供应商</span>
        <button className="trace-refresh" onClick={() => void refresh()}>↻ 刷新</button>
      </div>

      <div className="memory-content">
        {error && <div className="trace-error">{error}</div>}
        {notice && <div className="trace-error memory-notice">{notice}</div>}
        {!secretConfigured && (
          <div className="trace-error">
            服务端未配置 APP_SECRET，无法加密保存 API Key。请在后端环境变量中设置后重启。
          </div>
        )}

        <section className="memory-panel">
          <div className="memory-panel-title"><span>添加供应商</span></div>
          <div className="memory-composer">
            <p className="memory-hint">{activeProtocol?.hint}。API Key 加密存储，不会回显。</p>
            <div className="models-form-row">
              <input className="memory-input" placeholder="名称，例如：官方 Claude" value={name} onChange={(e) => setName(e.target.value)} />
              <select className="memory-input" value={protocol} onChange={(e) => setProtocol(e.target.value as ModelProtocol)}>
                {PROTOCOLS.map((p) => <option key={p.value} value={p.value}>{p.label}</option>)}
              </select>
            </div>
            <div className="models-form-row">
              <input className="memory-input" placeholder={protocol === 'anthropic' ? '接口地址，例如：https://api.anthropic.com' : '接口地址，例如：https://api.deepseek.com/v1'} value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} />
              <input className="memory-input" type="password" placeholder="API Key" value={apiKey} onChange={(e) => setApiKey(e.target.value)} />
            </div>
            <div className="memory-composer-row">
              <button className="memory-secondary" disabled={probing} onClick={() => void handleProbeNewProvider()}>
                {probing ? '测试中…' : '测试连接'}
              </button>
              <button className="memory-primary" disabled={submitting} onClick={() => void handleCreateProvider()}>
                保存
              </button>
            </div>
          </div>
        </section>

        <section className="memory-panel">
          <div className="memory-panel-title"><span>已接入的供应商{providers.length > 0 ? `（共 ${providers.length} 个）` : ''}</span></div>
          {loading ? (
            <div className="memory-empty">加载中…</div>
          ) : providers.length === 0 ? (
            <div className="memory-empty">暂无供应商。添加后即可在对话输入框切换模型。</div>
          ) : (
            <div className="memory-list">
              {providers.map((provider) => (
                <div key={provider.id} className="memory-item">
                  <div className="memory-item-top">
                    <span className="memory-type">{provider.name}</span>
                    <span className={provider.enabled ? 'memory-status memory-status-active' : 'memory-status'}>
                      {provider.enabled ? '已启用' : '已禁用'} · {PROTOCOLS.find((p) => p.value === provider.protocol)?.label ?? provider.protocol} · ···{provider.key_last4}
                    </span>
                  </div>
                  <div className="memory-item-content">{provider.base_url}</div>
                  <div className="memory-item-meta">
                    <span>{formatTime(provider.created_at)}</span>
                    <span className="memory-item-actions">
                      <button className="memory-secondary" onClick={() => void handleToggleProvider(provider)}>{provider.enabled ? '禁用' : '启用'}</button>
                      <button className="memory-secondary memory-danger" onClick={() => void handleDeleteProvider(provider)}>删除</button>
                    </span>
                  </div>

                  {(provider.models?.length ?? 0) > 0 && (
                    <div className="memory-list" style={{ marginTop: 8 }}>
                      {provider.models.map((config) => (
                        <div key={config.id} className="memory-item">
                          <div className="memory-item-top">
                            <span className="memory-type">{config.display_name}</span>
                            <span className={config.enabled ? 'memory-status memory-status-active' : 'memory-status'}>
                              {config.enabled ? '可选' : '已禁用'} · {config.model_id}
                            </span>
                          </div>
                          <div className="memory-item-meta">
                            <span>上下文 {config.max_context > 0 ? `${Math.round(config.max_context / 1000)}k` : '未知'} · 输出上限 {config.max_output}</span>
                            <span className="memory-item-actions">
                              <button className="memory-secondary" onClick={() => void handleTestModel(config)}>测试</button>
                              <button className="memory-secondary" onClick={() => void handleToggleModel(config)}>{config.enabled ? '禁用' : '启用'}</button>
                              <button className="memory-secondary memory-danger" onClick={() => void handleDeleteModel(config)}>删除</button>
                            </span>
                          </div>
                          {probeResults[`c${config.id}`] && <div className="memory-hint">{probeResults[`c${config.id}`]}</div>}
                        </div>
                      ))}
                    </div>
                  )}

                  <div className="memory-composer" style={{ marginTop: 8 }}>
                    <div className="models-form-row">
                      <input className="memory-input" placeholder="模型 ID，例如：claude-sonnet-5"
                        value={modelDrafts[provider.id]?.modelId ?? ''}
                        onChange={(e) => setDraft(provider.id, { modelId: e.target.value })} />
                      <input className="memory-input" placeholder="显示名称（可选）"
                        value={modelDrafts[provider.id]?.displayName ?? ''}
                        onChange={(e) => setDraft(provider.id, { displayName: e.target.value })} />
                    </div>
                    <div className="memory-composer-row">
                      <button className="memory-primary" onClick={() => void handleAddModel(provider)}>添加模型</button>
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>

        <section className="memory-panel">
          <div className="memory-panel-title"><span>旧版自带端点（BYOK）{items.length > 0 ? `（共 ${items.length} 个）` : ''}</span></div>
          {loading ? (
            <div className="memory-empty">加载中…</div>
          ) : items.length === 0 ? (
            <div className="memory-empty">暂无旧版端点。新配置请使用上方的模型供应商。</div>
          ) : (
            <div className="memory-list">
              {items.map((item) => (
                <div key={item.id} className="memory-item">
                  <div className="memory-item-top">
                    <span className="memory-type">{item.name}</span>
                    <span className="memory-status memory-status-active">···{item.key_last4}</span>
                  </div>
                  <div className="memory-item-content">
                    {item.base_url}
                    <span className="memory-model-name"> · {item.model}</span>
                  </div>
                  <div className="memory-item-meta">
                    <span>{formatTime(item.created_at)}</span>
                    <span className="memory-item-actions">
                      <button className="memory-secondary memory-danger" onClick={() => void handleDeleteLegacy(item)}>删除</button>
                    </span>
                  </div>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>
    </div>
  )
}
