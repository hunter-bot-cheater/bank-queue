import request from '@/utils/request'

// 用户相关的 HTTP 封装。
// 所有函数只声明请求形状与返回类型，鉴权头与错误提示由 request 拦截器统一处理。

// UserProfile 是 /users/me 与登录响应里的用户资料。
// 角色决定前端展示哪个入口，真正的权限判定在后端。
export interface UserProfile {
  id: number
  username: string
  role: string
  status: string
}

// AuthResponse 是注册与登录共用的返回结构。
// refresh_token 只在刷新接口使用，前端存在独立的 localStorage 键里。
export interface AuthResponse {
  user: UserProfile
  access_token: string
  refresh_token: string
  token_type: string
  expires_in: number
}

// RefreshResponse 只换新票，不带用户资料。
export interface RefreshResponse {
  access_token: string
  refresh_token: string
  expires_in: number
}

// 登录只需要账号密码，角色由服务端按用户名查库决定。
type Credentials = {
  username: string
  password: string
}

// RegisterPayload 比登录多两个字段。
// role 决定账号能做什么，invite_code 只在 VIP、柜员、管理员三种角色下必填。
export type RegisterPayload = {
  username: string
  password: string
  role: string
  invite_code: string
}

// register 注册并直接登录，返回的 user.role 决定前端跳转到哪个页面。
export function register(data: RegisterPayload): Promise<AuthResponse> {
  return request({ url: '/register', method: 'POST', data })
}

// login 校验账号密码，返回一对 token。
export function login(data: Credentials): Promise<AuthResponse> {
  return request({ url: '/login', method: 'POST', data })
}

// refresh 用 refresh token 换一对新票。
export function refresh(refreshToken: string): Promise<RefreshResponse> {
  return request({
    url: '/auth/refresh',
    method: 'POST',
    data: { refresh_token: refreshToken },
    quiet: true,
  })
}

// logout 撤销整条刷新链。
export function logout(refreshToken: string): Promise<unknown> {
  return request({
    url: '/auth/logout',
    method: 'POST',
    data: { refresh_token: refreshToken },
    quiet: true,
  })
}

// getMe 拉当前登录者资料。
export function getMe(): Promise<UserProfile> {
  return request({ url: '/users/me', method: 'GET' })
}
