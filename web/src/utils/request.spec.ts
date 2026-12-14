import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import type { AxiosResponse, InternalAxiosRequestConfig } from 'axios'
import request, { httpClient } from '@/utils/request'
import { getRefreshToken, getToken } from '@/utils/auth'

// envelope 包一层后端统一响应，测试里只说业务数据。
function envelope(data: unknown): AxiosResponse {
  return {
    data: { code: 0, message: 'ok', data },
    status: 200,
    statusText: 'OK',
    headers: {},
    config: {} as InternalAxiosRequestConfig,
  }
}

// reject401 造一个带 response 的失败，拦截器靠这个字段判断状态码。
function reject401(config: InternalAxiosRequestConfig): Promise<never> {
  const error = new Error('401') as Error & {
    config: InternalAxiosRequestConfig
    response: { status: number; data: { message: string }; headers: Record<string, string> }
  }
  error.config = config
  error.response = { status: 401, data: { message: '登录已过期' }, headers: {} }
  return Promise.reject(error)
}

const TOKEN_KEY = 'bank_queue_token'
const REFRESH_KEY = 'bank_queue_refresh_token'

describe('request 拦截器', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
    sessionStorage.clear()
  })

  afterEach(() => {
    sessionStorage.clear()
    vi.restoreAllMocks()
  })

  it('成功响应直接返回业务数据', async () => {
    httpClient.defaults.adapter = () => Promise.resolve(envelope({ waiting: 3 }))

    const data = await request<{ waiting: number }>({ url: '/queue', method: 'GET' })
    expect(data.waiting).toBe(3)
  })

  it('401 后自动刷新并重放原请求', async () => {
    sessionStorage.setItem(TOKEN_KEY, 'old-token')
    sessionStorage.setItem(REFRESH_KEY, 'old-refresh')

    let refreshCalls = 0
    httpClient.defaults.adapter = (config) => {
      const url = config.url ?? ''
      if (url === '/auth/refresh') {
        refreshCalls++
        return Promise.resolve(envelope({ access_token: 'new-token', refresh_token: 'new-refresh' }))
      }
      const auth = String(config.headers?.Authorization ?? '')
      if (auth === 'Bearer old-token') {
        return reject401(config)
      }
      if (auth === 'Bearer new-token') {
        return Promise.resolve(envelope({ waiting: 7 }))
      }
      return reject401(config)
    }

    const data = await request<{ waiting: number }>({ url: '/queue', method: 'GET' })

    expect(data.waiting).toBe(7)
    expect(refreshCalls).toBe(1)
    // 刷新结果必须写回本地，后续请求才能用上新 access。
    expect(getToken()).toBe('new-token')
    expect(getRefreshToken()).toBe('new-refresh')
  })

  it('并发 401 只触发一次刷新', async () => {
    sessionStorage.setItem(TOKEN_KEY, 'old-token')
    sessionStorage.setItem(REFRESH_KEY, 'old-refresh')

    let refreshCalls = 0
    httpClient.defaults.adapter = (config) => {
      const url = config.url ?? ''
      if (url === '/auth/refresh') {
        refreshCalls++
        return Promise.resolve(envelope({ access_token: 'new-token', refresh_token: 'new-refresh' }))
      }
      const auth = String(config.headers?.Authorization ?? '')
      if (auth === 'Bearer old-token') {
        return reject401(config)
      }
      return Promise.resolve(envelope({ ok: true }))
    }

    const results = await Promise.all([
      request({ url: '/queue', method: 'GET' }),
      request({ url: '/queue/stats', method: 'GET' }),
    ])

    expect(results).toHaveLength(2)
    expect(refreshCalls).toBe(1)
  })
})
