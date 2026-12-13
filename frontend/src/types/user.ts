/** 用户模块类型:与后端 schemas/user.py 一一对应 */

export interface User {
  id: string
  email: string
  lang: string
  created_at: string
  updated_at: string
}

export interface RegisterPayload {
  email: string
  password: string
  lang?: string
}

export interface LoginPayload {
  email: string
  password: string
}

export interface LoginResult {
  user: User
}

export interface UpdateUserPayload {
  password?: string
  lang?: string
}

export interface MessageResult {
  message: string
}
