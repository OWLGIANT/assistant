import { useAuthStore } from '@/store/authStore'
import { updateCurrentUser } from './auth'
import type { UpdateUserPayload } from '@/types/user'

// 仅当请求仍属于当前登录会话时，才应用返回的用户资料。
export async function savePreferences(payload: UpdateUserPayload) {
  const token = useAuthStore.getState().token
  const updated = await updateCurrentUser(payload)
  if (useAuthStore.getState().token === token) {
    useAuthStore.getState().setUser(updated)
  }
  return updated
}

export function useLanguage() {
  const lang = useAuthStore((state) => state.user?.lang)
  return (zh: string, en: string) => lang === 'en' ? en : zh
}
