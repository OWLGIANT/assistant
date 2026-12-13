/** 用户/鉴权接口封装:全部走 request(自动超时、错误归一化) */
import { request } from '@/services/http'
import type {
  LoginPayload,
  LoginResult,
  MessageResult,
  RegisterPayload,
  UpdateUserPayload,
  User,
} from '@/types/user'

export function register(payload: RegisterPayload): Promise<User> {
  return request<User>('/v1/user/register', { method: 'POST', body: payload })
}

export function login(payload: LoginPayload): Promise<LoginResult> {
  return request<LoginResult>('/v1/user/login', { method: 'POST', body: payload })
}

export function getUser(userId: string): Promise<User> {
  return request<User>(`/v1/user/${userId}`, { method: 'GET' })
}

export function updateUser(
  userId: string,
  payload: UpdateUserPayload,
): Promise<User> {
  return request<User>(`/v1/user/${userId}`, { method: 'PATCH', body: payload })
}

export function deleteUser(userId: string): Promise<MessageResult> {
  return request<MessageResult>(`/v1/user/${userId}`, { method: 'DELETE' })
}
