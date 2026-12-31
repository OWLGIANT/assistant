import { useEffect, useState } from 'react'
import { RouterProvider } from 'react-router-dom'
import { ConfigProvider, theme as antdTheme } from 'antd'
import { useAuthStore } from '@/store/authStore'
import { getCurrentUser } from '@/services/auth'
import { router } from './router'

export function App() {
  const { user, token, setUser } = useAuthStore()
  const theme = user?.theme ?? 'system'
  const lang = user?.lang === 'en' ? 'en' : 'zh-CN'
  // antd 组件主题跟随 spark 主题（亮/暗），主色与 CSS 变量保持一致
  const [resolvedTheme, setResolvedTheme] = useState<'light' | 'dark'>(() =>
    theme === 'dark' || (theme === 'system' && window.matchMedia('(prefers-color-scheme: dark)').matches) ? 'dark' : 'light',
  )
  useEffect(() => {
    const media = window.matchMedia('(prefers-color-scheme: dark)')
    const apply = () => {
      const resolved = theme === 'system' ? (media.matches ? 'dark' : 'light') : theme
      document.documentElement.dataset.theme = resolved
      document.documentElement.style.colorScheme = resolved
      setResolvedTheme(resolved === 'dark' ? 'dark' : 'light')
    }
    apply()
    media.addEventListener('change', apply)
    return () => media.removeEventListener('change', apply)
  }, [theme])

  useEffect(() => { document.documentElement.lang = lang }, [lang])
  useEffect(() => {
    if (!token) return
    let cancelled = false
    void getCurrentUser().then((profile) => {
      if (!cancelled && useAuthStore.getState().token === token) setUser(profile)
    }).catch(() => {
      // 网络暂时不可用时使用已缓存的资料。
    })
    return () => { cancelled = true }
  }, [token, setUser])

  return (
    <ConfigProvider
      theme={{
        algorithm: resolvedTheme === 'dark' ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
        token: {
          colorPrimary: resolvedTheme === 'dark' ? '#e6e2d8' : '#1a1d21',
          borderRadius: 10,
          fontSize: 13,
        },
      }}
    >
      <RouterProvider router={router} />
    </ConfigProvider>
  )
}
