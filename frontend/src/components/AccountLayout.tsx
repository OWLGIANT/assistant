import type { ReactNode } from 'react'
import { ArrowLeft, Bell, Settings, UserRound } from 'lucide-react'
import { NavLink, useNavigate } from 'react-router-dom'
import { useLanguage } from '@/services/preferences'
import '@/styles/account.css'

export function AccountLayout({ title, children }: { title: string; children: ReactNode }) {
  const navigate = useNavigate()
  const t = useLanguage()
  return (
    <div className="account-shell">
      <header className="account-header">
        <button className="account-back" type="button" onClick={() => navigate('/')}><ArrowLeft size={17} />{t('返回助手', 'Back to chat')}</button>
        <span>Wise</span>
      </header>
      <div className="account-container">
        <nav className="account-nav" aria-label={t('账户与设置', 'Account and settings')}>
          <NavLink to="/account"><UserRound size={17} />{t('我的账户', 'My account')}</NavLink>
          <NavLink to="/notifications"><Bell size={17} />{t('消息', 'Notifications')}</NavLink>
          <NavLink to="/settings"><Settings size={17} />{t('设置', 'Settings')}</NavLink>
        </nav>
        <main className="account-content">
          <h1>{title}</h1>
          {children}
        </main>
      </div>
    </div>
  )
}
