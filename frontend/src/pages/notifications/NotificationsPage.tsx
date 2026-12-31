import { useCallback, useEffect, useRef, useState } from 'react'
import { Bell, CheckCircle2, CircleAlert, Clock, ShieldCheck, RefreshCw } from 'lucide-react'
import { useNavigate } from 'react-router-dom'
import { AccountLayout } from '@/components/AccountLayout'
import { listNotifications, markNotificationsRead, type Notification } from '@/services/notifications'
import { useLanguage } from '@/services/preferences'

export function NotificationsPage() {
  const t = useLanguage()
  const navigate = useNavigate()
  const [items, setItems] = useState<Notification[]>([])
  const [unread, setUnread] = useState(0)
  const [unreadOnly, setUnreadOnly] = useState(false)
  const [more, setMore] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const generation = useRef(0)

  const load = useCallback(async (before = 0) => {
    const id = ++generation.current
    setBusy(true)
    setError('')
    try {
      const response = await listNotifications(before, unreadOnly)
      if (id !== generation.current) return
      setItems((previous) => before ? [...previous, ...response.items] : response.items)
      setUnread(response.unread)
      setMore(response.items.length === 30)
    } catch (err) {
      if (id === generation.current) setError(err instanceof Error ? err.message : '加载消息失败')
    } finally {
      if (id === generation.current) setBusy(false)
    }
  }, [unreadOnly])

  useEffect(() => {
    void load()
    return () => { generation.current++ }
  }, [load])

  async function mark(item?: Notification, open = false) {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      if (item) {
        if (!item.read_at) await markNotificationsRead({ id: item.id })
        if (open) {
          navigate(item.target_id ? `/tasks?task=${encodeURIComponent(item.target_id)}` : '/account')
          return
        }
      } else if (items[0]) {
        await markNotificationsRead({ through: items[0].id })
      }
      await load()
    } catch (err) {
      setError(err instanceof Error ? err.message : t('操作失败', 'Action failed'))
      setBusy(false)
    }
  }

  function describe(item: Notification) {
    switch (item.kind) {
      case 'task_completed': return { Icon: CheckCircle2, title: t('任务已完成', 'Task completed'), detail: item.subject, tone: 'success' }
      case 'task_failed': return { Icon: CircleAlert, title: t('任务执行失败', 'Task failed'), detail: item.subject, tone: 'error' }
      case 'task_timeout': return { Icon: Clock, title: t('任务执行超时', 'Task timed out'), detail: item.subject, tone: 'error' }
      case 'password_changed': return { Icon: ShieldCheck, title: t('账户密码已修改', 'Password changed'), detail: t('其他设备的登录会话已注销。', 'Other devices have been signed out.'), tone: 'neutral' }
      default: return { Icon: Bell, title: t('系统消息', 'System notification'), detail: item.subject, tone: 'neutral' }
    }
  }

  return (
    <AccountLayout title={t('消息', 'Notifications')}>
      <div className="account-toolbar">
        <div className="account-tabs">
          <button className={!unreadOnly ? 'active' : ''} onClick={() => setUnreadOnly(false)}>{t('全部', 'All')}</button>
          <button className={unreadOnly ? 'active' : ''} onClick={() => setUnreadOnly(true)}>{t('未读', 'Unread')} {unread > 0 && `· ${unread}`}</button>
        </div>
        <button className="account-button" disabled={busy || !unread || !items.length} onClick={() => void mark()}>{t('全部已读', 'Mark all read')}</button>
        <button className="account-button account-icon-button" disabled={busy} title={t('刷新', 'Refresh')} onClick={() => void load()}><RefreshCw size={16} /></button>
      </div>
      {error && <p className="account-error" role="alert">{error}</p>}
      {busy && items.length === 0 ? <p role="status">{t('加载中…', 'Loading…')}</p> : (
        <section className="account-section notification-list">
          {!items.length ? <div className="notification-empty"><Bell size={30} /><p>{unreadOnly ? t('没有未读消息', 'No unread notifications') : t('暂时没有消息', 'No notifications yet')}</p><small>{t('后台任务完成、失败或密码修改时会在这里通知你。', 'Task updates and account security events appear here.')}</small></div> : items.map((item) => {
            const { Icon, title, detail, tone } = describe(item)
            return (
              <div key={item.id} className={`notification-row${item.read_at ? '' : ' unread'}`}>
                <div className={`notification-icon ${tone}`}><Icon size={20} /></div>
                <button className="notification-body" disabled={busy} onClick={() => void mark(item, true)}>
                  <strong>{title}{!item.read_at && <i />}</strong>
                  <span>{detail}</span>
                  <small>{new Date(item.created_at).toLocaleString()}</small>
                </button>
                {!item.read_at && <button className="account-button" disabled={busy} onClick={() => void mark(item)}>{t('标为已读', 'Mark read')}</button>}
              </div>
            )
          })}
        </section>
      )}
      {more && <button className="account-button" disabled={busy} onClick={() => void load(items.at(-1)?.id)}>{t('加载更多', 'Load more')}</button>}
    </AccountLayout>
  )
}
