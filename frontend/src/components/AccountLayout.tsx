import type { ReactNode } from 'react'
import { ArrowLeft, Bell, Settings, UserRound } from 'lucide-react'
import TabBar from 'antd-mobile/es/components/tab-bar'
import { useMobile } from '@/lib/useMobile'
import { NavLink, useLocation, useNavigate } from 'react-router-dom'
import { useLanguage } from '@/services/preferences'
import '@/styles/account.css'

export function AccountLayout({ title, children }: { title: string; children: ReactNode }) {
  const navigate = useNavigate()
  const t = useLanguage()
  const mobile = useMobile()
  const { pathname } = useLocation()
  const links = [
    { path: '/account', icon: UserRound, label: t('我的账户', 'My account') },
    { path: '/notifications', icon: Bell, label: t('消息', 'Notifications') },
    { path: '/settings', icon: Settings, label: t('设置', 'Settings') },
  ]
  return (
    <div className="account-shell">
      <header className="account-header">
        <button className="account-back" type="button" onClick={() => navigate('/')}><ArrowLeft size={17} />{t('返回助手', 'Back to chat')}</button>
        <span>Wise</span>
      </header>
      <div className="account-container">
        <nav className="account-nav" aria-label={t('账户与设置', 'Account and settings')}>
          {mobile ? (
            <TabBar activeKey={pathname} onChange={(path) => navigate(path)}>
              {links.map(({ path, icon: Icon, label }) => (
                <TabBar.Item key={path} icon={<Icon size={21} />} title={label} />
              ))}
            </TabBar>
          ) : links.map(({ path, icon: Icon, label }) => (
            <NavLink key={path} to={path}><Icon size={17} />{label}</NavLink>
          ))}
        </nav>
        <main className="account-content">
          <h1>{title}</h1>
          {children}
        </main>
      </div>
    </div>
  )
}
