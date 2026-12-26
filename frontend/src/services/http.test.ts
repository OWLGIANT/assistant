/** 请求层与登录态的配合：令牌随请求发送，401 时清空登录态 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { request } from './http'
import { useAuthStore } from '@/store/authStore'

const user = {
  id: 'user_1',
  email: 'test@example.com',
  lang: 'zh',
  created_at: '',
  updated_at: '',
}

function mockFetch(status: number, body: unknown) {
  const fetchMock = vi.fn().mockResolvedValue(
    new Response(JSON.stringify(body), {
      status,
      headers: { 'content-type': 'application/json' },
    }),
  )
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

function sentHeaders(fetchMock: ReturnType<typeof vi.fn>): Headers {
  return new Headers(fetchMock.mock.calls[0][1].headers)
}

describe('request 携带登录令牌', () => {
  beforeEach(() => {
    localStorage.clear()
    useAuthStore.getState().clear()
  })
  afterEach(() => vi.unstubAllGlobals())

  it('登录后在请求头中携带 Authorization', async () => {
    useAuthStore.getState().setSession(user, 'token-abc')
    const fetchMock = mockFetch(200, { ok: true })

    await request('/v1/tools')

    expect(sentHeaders(fetchMock).get('Authorization')).toBe('Bearer token-abc')
  })

  it('未登录时不发送 Authorization', async () => {
    const fetchMock = mockFetch(200, { ok: true })

    await request('/v1/ping')

    expect(sentHeaders(fetchMock).has('Authorization')).toBe(false)
  })

  it('收到 401 时清空本地登录态并抛出错误', async () => {
    useAuthStore.getState().setSession(user, 'expired-token')
    mockFetch(401, { code: 'UNAUTHORIZED', detail: '未登录或登录已过期，请重新登录' })

    await expect(request('/v1/tools')).rejects.toMatchObject({ status: 401 })

    expect(useAuthStore.getState().token).toBeNull()
    expect(useAuthStore.getState().user).toBeNull()
    expect(localStorage.getItem('assistant_token')).toBeNull()
  })

  it('登录接口密码错误返回 401 时保留已有的错误信息', async () => {
    mockFetch(401, { detail: '邮箱或密码错误' })

    await expect(
      request('/v1/user/login', { method: 'POST', body: {} }),
    ).rejects.toMatchObject({ status: 401, message: '邮箱或密码错误' })
  })
})
