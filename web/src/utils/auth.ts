// 两个 token 分开存，拦截器读 access 时不用解析 JSON。
// 键名带项目前缀，避免同域下其它应用互相覆盖。
const TOKEN_KEY = 'bank_queue_token'
const REFRESH_KEY = 'bank_queue_refresh_token'

// getToken 读 access token，未登录返回空串。
export function getToken(): string {
  return localStorage.getItem(TOKEN_KEY) || ''
}

// setToken 写 access token。
export function setToken(token: string): void {
  localStorage.setItem(TOKEN_KEY, token)
}

// getRefreshToken 读 refresh token，刷新接口用它换新的票据。
export function getRefreshToken(): string {
  return localStorage.getItem(REFRESH_KEY) || ''
}

// setRefreshToken 写刷新后的新票。
// 漏存会让下一次刷新拿旧票，服务端按重放撤销整条链。
export function setRefreshToken(token: string): void {
  localStorage.setItem(REFRESH_KEY, token)
}

// clearTokens 清空两个票据。登出与刷新失败都走这里。
export function clearTokens(): void {
  localStorage.removeItem(TOKEN_KEY)
  localStorage.removeItem(REFRESH_KEY)
}
