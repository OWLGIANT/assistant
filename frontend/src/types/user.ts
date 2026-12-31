/** 用户模块类型:与后端 schemas/user.py 一一对应 */

export type ThemePreference = 'light' | 'dark' | 'system'
export type SendKeyPreference = 'enter' | 'modifier'

export interface User {
  id: string
  email: string
  lang: string
  theme?: ThemePreference
  send_key?: SendKeyPreference
  content_safety_enabled?: boolean
  default_model_id?: number
  created_at: string
  updated_at: string
}

export interface RegisterPayload {
  email: string
  password: string
  lang?: string
  /** 邮箱验证码：邮件服务启用时必填（见 /v1/user/config 的 email_verification_enabled） */
  code?: string
}

/** 发送验证码结果 */
export interface EmailCodeResult {
  message: string
  /** 距下次可发送的秒数 */
  retry_after: number
}

/** 用户侧公开配置：感知可选功能是否启用 */
export interface UserConfig {
  email_verification_enabled: boolean
  email_delivery_available?: boolean
  /** 服务端默认模型（LLM_PROVIDER/LLM_MODEL），聊天选择器的"默认"项展示用 */
  default_model?: {
    configured: boolean
    provider?: string
    model?: string
  }
}

export interface LoginPayload {
  email: string
  password: string
}

export interface LoginResult {
  user: User
  /** 登录令牌，后续请求通过 Authorization: Bearer <token> 携带 */
  token: string
  /** 令牌有效期（小时） */
  expires_in_hours?: number
}

export interface UpdateUserPayload {
  current_password?: string
  theme?: ThemePreference
  send_key?: SendKeyPreference
  content_safety_enabled?: boolean
  default_model_id?: number
  password?: string
  lang?: string
}

export interface MessageResult {
  message: string
}
