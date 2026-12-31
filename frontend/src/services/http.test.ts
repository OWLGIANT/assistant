/** 请求层与登录态的配合：令牌随请求发送，401 时清空登录态 */
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { downloadEvaluationDataset, getEvaluationRun } from './evaluation'
import { createMemory, updateMemory, updateUserProfile } from './memory'
import { createLLMKey } from './llmKey'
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

  it('记忆、画像和模型端点请求只编码一次 JSON', async () => {
    const memory = { content: '中文', memory_type: 'preference' }
    const profile = { user_id: user.id, skills: ['Go'] }
    const endpoint = { name: 'test', base_url: 'https://example.com', model: 'test', api_key: 'test' }
    const calls = [
      [() => createMemory(memory.content, memory.memory_type), memory],
      [() => updateMemory(1, memory.content, memory.memory_type), memory],
      [() => updateUserProfile(profile), profile],
      [() => createLLMKey(endpoint), endpoint],
    ] as const
    for (const [send, expected] of calls) {
      const fetchMock = mockFetch(200, {})
      await send()
      expect(JSON.parse(fetchMock.mock.calls[0][1].body)).toEqual(expected)
    }
  })

  it('将测评报告和逐条结果合并到页面使用的任务详情', async () => {
    const run = { id: 1, status: 'completed' }
    const report = { cases: 1 }
    const results = [{ query: '示例' }]
    mockFetch(200, { run, report, results })
    expect(await getEvaluationRun(1, user.id)).toEqual({ run: { ...run, report: { ...report, results } } })

    mockFetch(200, { run, report })
    expect((await getEvaluationRun(1, user.id)).run.report?.results).toEqual([])
  })

  it('下载测评集使用登录令牌和 JSONL 内容', async () => {
    useAuthStore.getState().setSession(user, 'test-token')
    const fetchMock = vi.fn().mockResolvedValue(new Response('{"query":"示例"}\n', {
      headers: { 'Content-Type': 'application/x-ndjson' },
    }))
    vi.stubGlobal('fetch', fetchMock)
    const createObjectURL = vi.fn().mockReturnValue('blob:test')
    vi.stubGlobal('URL', class extends URL {
      static createObjectURL = createObjectURL
      static revokeObjectURL = vi.fn()
    })
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {})
    vi.useFakeTimers()
    try {
      await downloadEvaluationDataset(1)
      expect(sentHeaders(fetchMock).get('Authorization')).toBe('Bearer test-token')
      expect(createObjectURL.mock.calls[0][0].type).toBe('application/x-ndjson')
      expect(click).toHaveBeenCalledOnce()
      vi.advanceTimersByTime(1000)
      expect(URL.revokeObjectURL).toHaveBeenCalledWith('blob:test')
    } finally {
      vi.useRealTimers()
    }
  })

  it('显示任务接口的错误信息', async () => {
    mockFetch(400, { error: '代码为空' })
    await expect(request('/v1/tasks/generate', { method: 'POST' })).rejects.toMatchObject({ message: '代码为空' })
  })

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
