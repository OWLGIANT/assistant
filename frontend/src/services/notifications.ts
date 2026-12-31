import { request } from './http'

export interface Notification {
  id: number
  kind: string
  subject: string
  target_id?: string
  created_at: string
  read_at: string | null
}

export function listNotifications(before = 0, unread = false) {
  return request<{ items: Notification[]; unread: number }>(
    `/v1/user/notifications?before=${before}&unread=${unread}`,
  )
}

export function unreadNotifications(signal?: AbortSignal) {
  return request<{ unread: number }>('/v1/user/notifications/unread', { signal })
}

export function markNotificationsRead(filter: { id: number } | { through: number }) {
  return request('/v1/user/notifications/read', { method: 'POST', body: filter })
}
