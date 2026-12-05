import axios, {
  type AxiosInstance,
  type AxiosRequestConfig,
  type AxiosResponse,
  type InternalAxiosRequestConfig,
} from 'axios'
import { ElMessage } from 'element-plus'
import { getToken, setToken, getRefreshToken, setRefreshToken, clearTokens } from '@/utils/auth'
import router from '@/router'
import { useUserStore } from '@/store/modules/user'

// 后端响应约定：成功 code 为 0，data 是业务数据；失败用非 2xx 状态码。
// 拦截器成功时直接返回 data，页面拿到的就是业务对象本身。
const baseURL = import.meta.env.VITE_API_BASE_URL || '/api'

const service: AxiosInstance = axios.create({
  baseURL,
  timeout: 10000,
})

// 给 axios 配置加一个重放标记。
// 不标的话，刷新后重放的请求再拿到 401 会触发新一轮刷新，形成死循环。
interface RetryableConfig extends InternalAxiosRequestConfig {
  _retried?: boolean
}

// quiet 让轮询接口失败时只更新页面状态，不弹全局提示。
declare module 'axios' {
  export interface AxiosRequestConfig {
    quiet?: boolean
  }
}

// 认证接口的 401 有确定含义，不能走刷新流程。
function isAuthEndpoint(url: string | undefined): boolean {
  if (!url) {
    return false
  }
  return url === '/login' || url === '/register' || url.startsWith('/auth/')
}

// 并发 401 只发一次刷新，其余等待。
let refreshing = false

interface RefreshOutcome {
  token: string | null
  fatal: boolean
}

let waiters: Array<(outcome: RefreshOutcome) => void> = []

// flushWaiters 一次性唤醒所有等待中的请求。
function flushWaiters(outcome: RefreshOutcome): void {
  const pending = waiters
  waiters = []
  for (let i = 0; i < pending.length; i++) {
    pending[i](outcome)
  }
}

// waitForToken 保证同一时刻只有一次刷新请求。
function waitForToken(): Promise<RefreshOutcome> {
  if (refreshing) {
    return new Promise<RefreshOutcome>((resolve) => {
      waiters.push(resolve)
    })
  }
  refreshing = true
  return doRefresh().then((outcome) => {
    refreshing = false
    flushWaiters(outcome)
    return outcome
  })
}

// doRefresh 用 refresh token 换一对新票。
// 只有 400 与 401 算致命失败，网络抖动保留登录态，恢复后下次请求会自然重试。
//
// 这里必须走 request 而不是 service.post：响应拦截器已经把 Envelope 拆包成 data，
// 直接读 response.data.data 会拿到 undefined，刷新永远失败，用户 15 分钟后被强制重登。
async function doRefresh(): Promise<RefreshOutcome> {
  const token = getRefreshToken()
  if (!token) {
    return { token: null, fatal: true }
  }
  try {
    const data = await request<{ access_token: string; refresh_token: string }>({
      url: '/auth/refresh',
      method: 'POST',
      data: { refresh_token: token },
      quiet: true,
      _retried: true,
    } as AxiosRequestConfig)
    setToken(data.access_token)
    setRefreshToken(data.refresh_token)
    return { token: data.access_token, fatal: false }
  } catch (error) {
    const status = (error as { response?: { status?: number } }).response?.status
    return { token: null, fatal: status === 400 || status === 401 }
  }
}

let logoutNotified = false

// forceLogout 清登录态并跳回登录页。
function forceLogout(message: string): void {
  clearTokens()
  useUserStore().resetToken()
  if (logoutNotified) {
    return
  }
  logoutNotified = true
  ElMessage.error(message)
  if (router.currentRoute.value.path !== '/login') {
    void router.replace('/login')
  }
  window.setTimeout(() => {
    logoutNotified = false
  }, 3000)
}

service.interceptors.request.use(
  (config: InternalAxiosRequestConfig) => {
    const token = getToken()
    if (token) {
      config.headers.set('Authorization', `Bearer ${token}`)
    }
    return config
  },
  (error) => Promise.reject(error),
)

service.interceptors.response.use(
  (response: AxiosResponse) => {
    const res = response.data
    if (res && res.code === 0) {
      return res.data
    }
    if (!response.config.quiet) {
      ElMessage.error(res?.message || '请求失败')
    }
    return Promise.reject(new Error(res?.message || 'Error'))
  },
  async (error) => {
    const resp = error.response
    const status = resp?.status
    const message = resp?.data?.message || error.message || '请求失败'
    const config = error.config as RetryableConfig | undefined

    if (status === 401 && config && !isAuthEndpoint(config.url) && !config._retried) {
      config._retried = true
      if (!getRefreshToken()) {
        forceLogout('请先登录')
        return Promise.reject(error)
      }
      const outcome = await waitForToken()
      if (outcome.token) {
        // 请求拦截器会读刚写进 localStorage 的新 access，这里不重复设置请求头。
        return service(config)
      }
      if (outcome.fatal) {
        forceLogout('登录已过期，请重新登录')
      }
      return Promise.reject(error)
    }

    if (status === 401) {
      if (config && config._retried) {
        forceLogout('登录已过期，请重新登录')
      } else {
        ElMessage.error(message)
      }
    } else if (status === 429) {
      const retryAfter = resp?.headers?.['retry-after']
      if (!config?.quiet) {
        ElMessage.error(
          retryAfter ? `请求过于频繁，请 ${retryAfter} 秒后重试` : '请求过于频繁，请稍后重试',
        )
      }
    } else if (!config?.quiet) {
      ElMessage.error(message)
    }

    Object.assign(error, {
      errorCode: resp?.data?.error_code,
      requestId: resp?.data?.request_id || resp?.headers?.['x-request-id'],
    })
    return Promise.reject(error)
  },
)

// request 是页面直接用的带类型入口。
function request<T = any>(config: AxiosRequestConfig): Promise<T> {
  return service(config) as unknown as Promise<T>
}

// httpClient 暴露给测试注入假 adapter，业务代码请用下面的 request。
export { service as httpClient }

export default request
