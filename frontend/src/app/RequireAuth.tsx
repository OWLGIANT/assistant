import { Navigate } from 'react-router-dom'
import type { ReactNode } from 'react'
import { useAuthStore } from '@/store/authStore'

/** 路由守卫:没有登录令牌的访问一律跳到登录页。后端对未登录请求返回 401。 */
export function RequireAuth({ children }: { children: ReactNode }) {
  const user = useAuthStore((s) => s.user)
  const token = useAuthStore((s) => s.token)
  if (!user || !token) return <Navigate to="/login" replace />
  return <>{children}</>
}
