import { env } from '@/config/env'
import { useAuthStore } from '@/store/authStore'

/** 登录令牌对应的请求头；未登录时为空对象 */
export function authHeaders(): Record<string, string> {
  const token = useAuthStore.getState().token
  return token ? { Authorization: `Bearer ${token}` } : {}
}

/** 收到 401 说明令牌已失效，清空本地登录态后由路由守卫跳转到登录页 */
export function handleUnauthorized(status: number): void {
  if (status === 401 && useAuthStore.getState().token) {
    useAuthStore.getState().clear()
  }
}

export class ApiError extends Error {
  readonly status: number
  readonly code?: string
  readonly details?: unknown

  constructor(
    message: string,
    options: { status: number; code?: string; details?: unknown },
  ) {
    super(message)
    this.name = 'ApiError'
    this.status = options.status
    this.code = options.code
    this.details = options.details
  }
}

export interface RequestOptions extends Omit<RequestInit, 'body'> {
  body?: unknown
  timeoutMs?: number
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === 'object' && value !== null
}

function getErrorMessage(payload: unknown, status: number): string {
  if (typeof payload === 'string' && payload) {
    return payload
  }

  if (isRecord(payload)) {
    if (typeof payload.message === 'string' && payload.message) {
      return payload.message
    }

    if (typeof payload.detail === 'string' && payload.detail) {
      return payload.detail
    }

    if (typeof payload.error === 'string' && payload.error) {
      return payload.error
    }

    // FastAPI 422 校验错误:detail 为字段错误数组，提取 loc/msg 拼成可读信息
    if (Array.isArray(payload.detail)) {
      const messages = payload.detail
        .map((item) => {
          if (!isRecord(item)) return ''
          const loc = Array.isArray(item.loc)
            ? item.loc.filter((part) => part !== 'body').join('.')
            : ''
          return loc ? `${loc}: ${String(item.msg ?? '参数错误')}` : String(item.msg ?? '')
        })
        .filter(Boolean)
      if (messages.length > 0) return messages.join('；')
    }
  }

  return `请求失败（HTTP ${status}）`
}

function buildUrl(path: string): string {
  if (/^https?:\/\//.test(path)) {
    return path
  }

  return `${env.apiBaseUrl.replace(/\/$/, '')}/${path.replace(/^\//, '')}`
}

export async function request<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const { body, headers, timeoutMs = 30_000, signal, ...init } = options
  const isFormData = body instanceof FormData
  const controller = new AbortController()
  const timeoutId = window.setTimeout(() => controller.abort(), timeoutMs)

  const abort = () => controller.abort(signal?.reason)

  if (signal?.aborted) {
    abort()
  } else {
    signal?.addEventListener('abort', abort, { once: true })
  }

  const requestHeaders = new Headers(headers)
  requestHeaders.set('Accept', 'application/json')
  for (const [name, value] of Object.entries(authHeaders())) {
    requestHeaders.set(name, value)
  }

  if (body !== undefined && !isFormData) {
    requestHeaders.set('Content-Type', 'application/json')
  }

  try {
    const response = await fetch(buildUrl(path), {
      ...init,
      headers: requestHeaders,
      // FormData 必须原样透传，由浏览器自动生成带 boundary 的 multipart 头；
      // 不能 JSON.stringify，否则文件字段会丢失导致后端 422
      body:
        body === undefined
          ? undefined
          : isFormData
            ? (body as FormData)
            : JSON.stringify(body),
      signal: controller.signal,
    })

    const contentType = response.headers.get('content-type') || ''
    const payload =
      response.status === 204
        ? undefined
        : contentType.includes('application/json')
          ? await response.json()
          : await response.text()

    handleUnauthorized(response.status)

    if (!response.ok) {
      const code =
        isRecord(payload) && typeof payload.code === 'string'
          ? payload.code
          : undefined

      throw new ApiError(getErrorMessage(payload, response.status), {
        status: response.status,
        code,
        details: payload,
      })
    }

    return payload as T
  } catch (error) {
    if (error instanceof ApiError) {
      throw error
    }

    if (error instanceof DOMException && error.name === 'AbortError') {
      throw new ApiError('请求已取消或超时', {
        status: 0,
        code: 'REQUEST_ABORTED',
      })
    }

    throw new ApiError('网络异常，请检查后端服务是否可用', {
      status: 0,
      code: 'NETWORK_ERROR',
      details: error,
    })
  } finally {
    window.clearTimeout(timeoutId)
    signal?.removeEventListener('abort', abort)
  }
}
