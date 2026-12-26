/** 模型端点管理页:接入用户自带的 OpenAI 兼容服务（BYOK）。 */
import { useCallback, useEffect, useState } from 'react'
import { useNavigate } from 'react-router-dom'

import { createLLMKey, deleteLLMKey, listLLMKeys } from '@/services/llmKey'
import type { LLMKeyItem } from '@/types/llmKey'

function formatTime(value: string): string {
  const date = new Date(value)
  return Number.isNaN(date.getTime()) ? value : date.toLocaleString()
}

export function ModelsPage() {
  const navigate = useNavigate()
  const [items, setItems] = useState<LLMKeyItem[]>([])
  const [secretConfigured, setSecretConfigured] = useState(true)
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [name, setName] = useState('')
  const [baseUrl, setBaseUrl] = useState('')
  const [apiKey, setApiKey] = useState('')
  const [model, setModel] = useState('')
  const [submitting, setSubmitting] = useState(false)

  const refresh = useCallback(async () => {
    setLoading(true)
    setError('')
    try {
      const result = await listLLMKeys()
      setItems(result.items)
      setSecretConfigured(result.secret_configured)
    } catch (err) {
      setError(err instanceof Error ? err.message : '请求失败，请稍后重试')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    void refresh()
  }, [refresh])

  async function handleCreate() {
    if (submitting) return
    if (!name.trim() || !baseUrl.trim() || !apiKey.trim() || !model.trim()) {
      setError('名称、接口地址、API Key 与模型名均不能为空')
      return
    }
    setSubmitting(true)
    setError('')
    setNotice('')
    try {
      await createLLMKey({
        name: name.trim(),
        base_url: baseUrl.trim(),
        api_key: apiKey.trim(),
        model: model.trim(),
      })
      setNotice('已保存。API Key 已加密存储，仅保留末四位用于识别。')
      setName('')
      setBaseUrl('')
      setApiKey('')
      setModel('')
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '保存失败')
    } finally {
      setSubmitting(false)
    }
  }

  async function handleDelete(item: LLMKeyItem) {
    if (!window.confirm(`确定删除端点「${item.name}」吗？`)) return
    setError('')
    try {
      await deleteLLMKey(item.id)
      await refresh()
    } catch (err) {
      setError(err instanceof Error ? err.message : '删除失败')
    }
  }

  return (
    <div className="memory-root">
      <div className="trace-header">
        <button className="trace-back" onClick={() => navigate('/hub')}>←</button>
        <span className="trace-title">模型端点（BYOK）</span>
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
          <div className="memory-panel-title"><span>接入新的模型服务</span></div>
          <div className="memory-composer">
            <p className="memory-hint">
              支持 OpenAI 兼容接口（/v1/chat/completions）。API Key 加密存储，不会回显。
            </p>
            <div className="models-form-row">
              <input className="memory-input" placeholder="名称，例如：公司内部网关" value={name} onChange={(e) => setName(e.target.value)} />
              <input className="memory-input" placeholder="接口地址，例如：https://api.example.com/v1" value={baseUrl} onChange={(e) => setBaseUrl(e.target.value)} />
            </div>
            <div className="models-form-row">
              <input className="memory-input" type="password" placeholder="API Key" value={apiKey} onChange={(e) => setApiKey(e.target.value)} />
              <input className="memory-input" placeholder="模型名，例如：gpt-4o-mini" value={model} onChange={(e) => setModel(e.target.value)} />
            </div>
            <div className="memory-composer-row">
              <button className="memory-primary" disabled={submitting} onClick={() => void handleCreate()}>
                保存
              </button>
            </div>
          </div>
        </section>

        <section className="memory-panel">
          <div className="memory-panel-title"><span>已接入的端点{items.length > 0 ? `（共 ${items.length} 个）` : ''}</span></div>
          {loading ? (
            <div className="memory-empty">加载中…</div>
          ) : items.length === 0 ? (
            <div className="memory-empty">暂无端点配置。保存后可在对话中选择使用自带模型。</div>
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
                      <button className="memory-secondary memory-danger" onClick={() => void handleDelete(item)}>删除</button>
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
