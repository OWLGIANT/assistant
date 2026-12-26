/** 用户/鉴权接口封装:全部走 request(自动携带令牌、超时、错误归一化) */
import { request } from '@/services/http'
import { useAuthStore } from '@/store/authStore'
import type {
  EmailCodeResult,
  LoginPayload,
  LoginResult,
  MessageResult,
  RegisterPayload,
  UpdateUserPayload,
  User,
  UserConfig,
} from '@/types/user'

/** 用户侧公开配置:感知注册是否需要邮箱验证码 */
export function getUserConfig(): Promise<UserConfig> {
  return request<UserConfig>('/v1/user/config', { method: 'GET' })
}

/** 发送注册邮箱验证码;触发限频时后端返回 429 与 retry_after 秒数 */
export function sendEmailCode(email: string): Promise<EmailCodeResult> {
  return request<EmailCodeResult>('/v1/user/email/code', {
    method: 'POST',
    body: { email },
  })
}

export function register(payload: RegisterPayload): Promise<User> {
  return request<User>('/v1/user/register', { method: 'POST', body: payload })
}

export function login(payload: LoginPayload): Promise<LoginResult> {
  return request<LoginResult>('/v1/user/login', { method: 'POST', body: payload })
}

/** 退出登录:通知后端注销当前令牌 */
export function logout(): Promise<MessageResult> {
  return request<MessageResult>('/v1/user/logout', { method: 'POST' })
}

/** 退出登录的完整流程:先注销后端令牌,再清空本地登录态。
 *  网络异常时后端令牌无法注销,但本地登录态仍会清空,页面照常回到登录页。 */
export async function signOut(): Promise<void> {
  try {
    await logout()
  } catch {
    // 忽略网络异常：本地登录态照常清空
  }
  useAuthStore.getState().clear()
}

/** 当前登录用户的资料只通过 /user/me 读写,不能在路径中指定他人 ID */
export function getCurrentUser(): Promise<User> {
  return request<User>('/v1/user/me', { method: 'GET' })
}

export function updateCurrentUser(
  payload: UpdateUserPayload,
): Promise<User> {
  return request<User>('/v1/user/me', { method: 'PATCH', body: payload })
}

export function deleteCurrentUser(): Promise<MessageResult> {
  return request<MessageResult>('/v1/user/me', { method: 'DELETE' })
}
