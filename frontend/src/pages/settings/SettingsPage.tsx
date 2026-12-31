import { useEffect, useState } from 'react'
import { ChevronRight } from 'lucide-react'
import { Link } from 'react-router-dom'
import { AccountLayout } from '@/components/AccountLayout'
import { listLLMKeys } from '@/services/llmKey'
import { savePreferences, useLanguage } from '@/services/preferences'
import { useAuthStore } from '@/store/authStore'
import type { LLMKeyItem } from '@/types/llmKey'
import type { SendKeyPreference, ThemePreference, UpdateUserPayload } from '@/types/user'

export function SettingsPage() {
  const user = useAuthStore((s) => s.user)
  const t = useLanguage()
  const [models, setModels] = useState<LLMKeyItem[]>([])
  const [modelsLoading, setModelsLoading] = useState(true)
  const [modelsError, setModelsError] = useState('')
  const [busy, setBusy] = useState(false)
  const [notice, setNotice] = useState('')
  const [error, setError] = useState('')
  useEffect(() => {
    let cancelled = false
    void listLLMKeys().then(({ items }) => {
      if (!cancelled) setModels(items)
    }).catch((err) => {
      if (!cancelled) setModelsError(err instanceof Error ? err.message : '加载失败')
    }).finally(() => {
      if (!cancelled) setModelsLoading(false)
    })
    return () => { cancelled = true }
  }, [])
  if (!user) return null

  async function save(payload: UpdateUserPayload) {
    setBusy(true)
    setError('')
    setNotice('')
    try {
      await savePreferences(payload)
      setNotice(t('设置已保存', 'Settings saved'))
    } catch (err) {
      setError(err instanceof Error ? err.message : t('保存失败', 'Could not save'))
    } finally {
      setBusy(false)
    }
  }

  return (
    <AccountLayout title={t('设置', 'Settings')}>
      <p className="account-description">{t('偏好随账户保存，在重新登录时恢复。', 'Preferences are saved to your account.')}</p>
      <section className="account-section">
        <h2>{t('通用', 'General')}</h2>
        <label className="account-row">
          <span><strong>{t('语言', 'Language')}</strong><small>{t('对话、账户页面和 AI 的默认回答语言', 'Chat, account pages, and default AI response language')}</small></span>
          <select disabled={busy} value={user.lang === 'en' ? 'en' : 'zh'} onChange={(e) => void save({ lang: e.target.value })}><option value="zh">简体中文</option><option value="en">English</option></select>
        </label>
        <label className="account-row">
          <span><strong>{t('主题', 'Theme')}</strong><small>{t('所有页面使用的配色偏好', 'Appearance across pages')}</small></span>
          <select disabled={busy} value={user.theme ?? 'system'} onChange={(e) => void save({ theme: e.target.value as ThemePreference })}><option value="system">{t('跟随系统', 'System')}</option><option value="light">{t('亮色', 'Light')}</option><option value="dark">{t('暗色', 'Dark')}</option></select>
        </label>
      </section>
      <section className="account-section">
        <h2>{t('对话', 'Chat')}</h2>
        <label className="account-row">
          <span><strong>{t('默认模型', 'Default model')}</strong><small>{t('打开助手时预选的模型端点', 'Model preselected when opening chat')}</small></span>
          <select disabled={busy || modelsLoading || !!modelsError} value={models.some((m) => m.id === user.default_model_id) ? user.default_model_id : 0} onChange={(e) => void save({ default_model_id: Number(e.target.value) })}>
            <option value="0">{t('系统默认', 'System default')}</option>
            {models.map((m) => <option value={m.id} key={m.id}>{m.name} · {m.model}</option>)}
          </select>
        </label>
        {modelsError && <p className="account-error" role="alert">{modelsError}</p>}
        <label className="account-row">
          <span><strong>{t('发送快捷键', 'Send shortcut')}</strong><small>{t('控制输入框发送与换行', 'Control sending and new lines')}</small></span>
          <select disabled={busy} value={user.send_key ?? 'enter'} onChange={(e) => void save({ send_key: e.target.value as SendKeyPreference })}>
            <option value="enter">{t('Enter 发送', 'Enter to send')}</option>
            <option value="modifier">{t('Ctrl / ⌘ + Enter 发送', 'Ctrl / ⌘ + Enter to send')}</option>
          </select>
        </label>
      </section>
      <section className="account-section">
        <h2>{t('内容安全', 'Content safety')}</h2>
        <label className="account-row">
          <span><strong>{t('启用内容安全审核', 'Enable content safety checks')}</strong><small>{t('在问题理解和改写时判断是否需要拒绝；关闭后，模型仍可能按自身安全策略处理请求。', 'Checks request safety during intent understanding and rewriting. The model may still apply its own safety rules when this is off.')}</small></span>
          <input
            aria-label={t('启用内容安全审核', 'Enable content safety checks')}
            className="account-switch"
            type="checkbox"
            disabled={busy}
            checked={user.content_safety_enabled ?? true}
            onChange={(e) => void save({ content_safety_enabled: e.target.checked })}
          />
        </label>
        {notice && <p className="account-success" role="status">{notice}</p>}
        {error && <p className="account-error" role="alert">{error}</p>}
      </section>
      <section className="account-section">
        <h2>{t('能力配置', 'Capabilities')}</h2>
        {[
          ['/models', t('模型供应商', 'Model providers'), t('接入多协议模型并管理可切换的模型', 'Add multi-protocol providers and switchable models')],
          ['/tools', t('工具与 MCP', 'Tools and MCP'), t('开启、停用智能体工具', 'Enable and disable Agent tools')],
          ['/knowledge', t('知识库与检索', 'Knowledge and retrieval'), t('管理入库、召回和 RAG 参数', 'Manage ingestion and retrieval')],
          ['/memory', t('记忆', 'Memory'), t('管理长期记忆和用户画像', 'Manage memories and profile')],
          ['/usage', t('用量', 'Usage'), t('查看模型使用情况', 'Review model usage')],
        ].map(([path, label, desc]) => <Link className="account-row account-link-row" key={path} to={path}><span><strong>{label}</strong><small>{desc}</small></span><ChevronRight size={17} /></Link>)}
      </section>
    </AccountLayout>
  )
}
