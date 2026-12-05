import request from '@/utils/request'

export interface UserProfile {
  id: number
  username: string
  role: string
  status: string
}

export interface AuthResponse {
  user: UserProfile
  access_token: string
  refresh_token: string
  token_type: string
  expires_in: number
}

export interface RefreshResponse {
  access_token: string
  refresh_token: string
  expires_in: number
}

type Credentials = {
  username: string
  password: string
}

// register 注册并直接登录。
export function register(data: Credentials): Promise<AuthResponse> {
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
