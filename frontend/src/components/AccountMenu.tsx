import { useEffect, useRef, useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { Bell, Check, ChevronDown, ChevronLeft, ChevronRight, Globe, LogOut, Monitor, Moon, Settings, Sun, UserRound } from 'lucide-react'
import { signOut } from '@/services/auth'
import { unreadNotifications } from '@/services/notifications'
import { savePreferences, useLanguage } from '@/services/preferences'
import type { ThemePreference, UpdateUserPayload, User } from '@/types/user'

type Panel = 'main' | 'lang' | 'theme'

export function AccountMenu({ user }: { user: User }) {
  const t = useLanguage()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [panel, setPanel] = useState<Panel>('main')
  const [unread, setUnread] = useState(0)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const root = useRef<HTMLDivElement>(null)
  const trigger = useRef<HTMLButtonElement>(null)
  const theme = user.theme ?? 'system'
  const themeChoices: { value: ThemePreference; label: string; Icon: typeof Sun }[] = [
    { value: 'light', label: t('亮色', 'Light'), Icon: Sun },
    { value: 'dark', label: t('暗色', 'Dark'), Icon: Moon },
    { value: 'system', label: t('跟随系统', 'System'), Icon: Monitor },
  ]
  const language = user.lang === 'en' ? 'English' : '简体中文'

  useEffect(() => {
    const controller = new AbortController()
    const refresh = () => {
      void unreadNotifications(controller.signal).then((response) => {
        if (!controller.signal.aborted) setUnread(response.unread)
      }).catch(() => { /* 保留最近成功读取的未读数 */ })
    }
    refresh()
    const timer = window.setInterval(refresh, 30000)
    window.addEventListener('focus', refresh)
    return () => {
      controller.abort()
      window.clearInterval(timer)
      window.removeEventListener('focus', refresh)
    }
  }, [user.id, open])

  useEffect(() => {
    if (!open) return
    function outside(event: PointerEvent) {
      if (!root.current?.contains(event.target as Node)) setOpen(false)
    }
    function escape(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        setOpen(false)
        trigger.current?.focus()
      }
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [open])

  async function choose(payload: UpdateUserPayload) {
    if (busy) return
    setBusy(true)
    setError('')
    try {
      await savePreferences(payload)
      setPanel('main')
    } catch (err) {
      setError(err instanceof Error ? err.message : t('保存失败', 'Could not save'))
    } finally {
      setBusy(false)
    }
  }

  function visit(path: string) {
    setOpen(false)
    navigate(path)
  }

  async function logout() {
    if (busy) return
    setBusy(true)
    await signOut()
    navigate('/login', { replace: true })
  }

  return (
    <div className="as-side-foot" ref={root}>
      {open && (
        <div className="as-menu as-menu-open" role="group" aria-label={t('账户菜单', 'Account menu')}>
          {panel === 'main' ? (
            <>
              <div className="as-menu-header">
                <span className="as-avatar"><UserRound size={16} /></span>
                <span className="as-user-email" title={user.email}>{user.email}</span>
              </div>
              <button className="as-menu-item" onClick={() => visit('/account')}><UserRound size={16} className="as-menu-icon" />{t('我的账户', 'My account')}<ChevronRight size={14} className="as-menu-arrow" /></button>
              <button className="as-menu-item" onClick={() => visit('/notifications')}><Bell size={16} className="as-menu-icon" />{t('消息', 'Notifications')}{unread > 0 ? <span className="as-menu-dot">{unread > 99 ? '99+' : unread}</span> : <ChevronRight size={14} className="as-menu-arrow" />}</button>
              <div className="as-menu-divider" />
              <button className="as-menu-item" onClick={() => setPanel('lang')}><Globe size={16} className="as-menu-icon" />{t('语言', 'Language')}<span className="as-menu-value">{language}</span><ChevronRight size={14} className="as-menu-arrow" /></button>
              <button className="as-menu-item" onClick={() => setPanel('theme')}><Monitor size={16} className="as-menu-icon" />{t('主题', 'Theme')}<span className="as-menu-value">{themeChoices.find((item) => item.value === theme)?.label}</span><ChevronRight size={14} className="as-menu-arrow" /></button>
              <button className="as-menu-item" onClick={() => visit('/settings')}><Settings size={16} className="as-menu-icon" />{t('设置', 'Settings')}<ChevronRight size={14} className="as-menu-arrow" /></button>
              <div className="as-menu-divider" />
              <button className="as-menu-logout" disabled={busy} onClick={() => void logout()}><LogOut size={16} />{t('退出登录', 'Sign out')}</button>
            </>
          ) : (
            <>
              <button className="as-menu-item as-menu-back" onClick={() => { setError(''); setPanel('main') }}><ChevronLeft size={16} />{panel === 'lang' ? t('语言', 'Language') : t('主题', 'Theme')}</button>
              <div className="as-menu-divider" />
              {panel === 'lang' ? (['zh', 'en'] as const).map((value) => (
                <button key={value} className="as-menu-item" disabled={busy} onClick={() => void choose({ lang: value })}>
                  {value === 'zh' ? '简体中文' : 'English'}{(user.lang === value || value === 'zh' && user.lang !== 'en') && <Check size={16} className="as-menu-check" />}
                </button>
              )) : themeChoices.map(({ value, label, Icon }) => (
                <button key={value} className="as-menu-item" disabled={busy} onClick={() => void choose({ theme: value })}><Icon size={16} className="as-menu-icon" />{label}{theme === value && <Check size={16} className="as-menu-check" />}</button>
              ))}
            </>
          )}
          {error && <p role="alert" className="as-menu-error">{error}</p>}
        </div>
      )}
      <button ref={trigger} className="as-user" aria-expanded={open} aria-label={t('账户菜单', 'Account menu')} onClick={() => { setPanel('main'); setError(''); setOpen(!open) }}>
        <span className="as-avatar"><UserRound size={16} /></span>
        <span className="as-user-email" title={user.email}>{user.email}</span>
        {unread > 0 && <span className="as-unread-indicator" aria-label={t('有未读消息', 'Unread notifications')} />}
        <ChevronDown size={14} className="as-menu-icon" />
      </button>
    </div>
  )
}
