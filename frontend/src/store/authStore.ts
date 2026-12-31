/** 登录态管理:当前用户与登录令牌存在 localStorage,刷新不丢 */
import { create } from 'zustand'
import { useChatStore } from './chatStore'
import type { User } from '@/types/user'

const USER_STORAGE_KEY = 'assistant_current_user'
const TOKEN_STORAGE_KEY = 'assistant_token'

function loadUser(): User | null {
  try {
    const raw = localStorage.getItem(USER_STORAGE_KEY)
    return raw ? (JSON.parse(raw) as User) : null
  } catch {
    return null
  }
}

function loadToken(): string | null {
  return localStorage.getItem(TOKEN_STORAGE_KEY)
}

interface AuthState {
  user: User | null
  /** 登录令牌,由后端在登录成功时签发,请求时放在 Authorization 头 */
  token: string | null
  /** 登录成功后同时保存用户与令牌 */
  setSession: (user: User, token: string) => void
  /** 只更新用户信息(如修改资料后),令牌不变 */
  setUser: (user: User) => void
  /** 退出登录或登录失效时清空 */
  clear: () => void
}

export const useAuthStore = create<AuthState>((set) => ({
  user: loadUser(),
  token: loadToken(),
  setSession: (user, token) => {
    localStorage.setItem(USER_STORAGE_KEY, JSON.stringify(user))
    localStorage.setItem(TOKEN_STORAGE_KEY, token)
    set({ user, token })
  },
  setUser: (user) => {
    localStorage.setItem(USER_STORAGE_KEY, JSON.stringify(user))
    set({ user })
  },
  clear: () => {
    useChatStore.setState({ conversations: [], activeConversationId: null, isSending: false })
    localStorage.removeItem(USER_STORAGE_KEY)
    localStorage.removeItem(TOKEN_STORAGE_KEY)
    set({ user: null, token: null })
  },
}))
