import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  login as loginApi,
  logout as logoutApi,
  register as registerApi,
  getMe,
  type AuthResponse,
  type UserProfile,
} from '@/api/user'
import { getToken, getRefreshToken, setToken, setRefreshToken, clearTokens } from '@/utils/auth'
import { connectWS, disconnectWS, reconnectWS } from '@/utils/ws'
import { useQueueStore } from '@/store/modules/queue'

type Credentials = {
  username: string
  password: string
}

// 登录态与当前用户资料。
// 角色只做菜单展示，真正的权限判定在后端。
export const useUserStore = defineStore('user', () => {
  const token = ref(getToken())
  const profile = ref<UserProfile | null>(null)

  const username = computed(() => (profile.value ? profile.value.username : ''))
  const role = computed(() => (profile.value ? profile.value.role : ''))
  const isAdmin = computed(() => role.value === 'admin')
  const isTeller = computed(() => role.value === 'teller' || isAdmin.value)
  const isCustomer = computed(() => role.value === 'normal' || role.value === 'vip')

  // applyLogin 保存双 token 与用户资料，并以登录身份重建 WebSocket 连接。
  // 必须用 reconnectWS：游客连接可能已经建立，connectWS 会因已有连接直接返回，
  // 结果就是登录后仍然收不到本人的定向叫号事件。
  function applyLogin(resp: AuthResponse): void {
    token.value = resp.access_token
    setToken(resp.access_token)
    setRefreshToken(resp.refresh_token)
    profile.value = resp.user
    const queue = useQueueStore()
    // 先装回调再重连，保证新连接一建立就能正确分发。
    bindQueueHandlers(queue)
    reconnectWS()
  }

  // bindQueueHandlers 把队列 store 接到 WS 回调上。
  // 登录后 profile 已就绪，定向事件才能按用户 id 比对。
  function bindQueueHandlers(queue: ReturnType<typeof useQueueStore>): void {
    connectWS(
      (snapshot, version) => queue.applyQueueSnapshot(snapshot, version),
      (data, eventVersion) => queue.handleCalledEvent(data, profile.value?.id ?? 0, eventVersion),
    )
  }

  // fetchMe 在刷新页面后补齐用户资料。
  async function fetchMe(): Promise<UserProfile | null> {
    if (!token.value) {
      return null
    }
    try {
      const data = await getMe()
      profile.value = data
      return data
    } catch {
      return null
    }
  }

  async function login(data: Credentials): Promise<AuthResponse> {
    const resp = await loginApi(data)
    applyLogin(resp)
    return resp
  }

  async function register(data: Credentials): Promise<AuthResponse> {
    const resp = await registerApi(data)
    applyLogin(resp)
    return resp
  }

  // logout 撤销整条刷新链，然后清理本地状态并断开 WS。
  async function logout(): Promise<void> {
    // 用 getRefreshToken 读票，避免 localStorage 键名改了两处不同步。
    const refresh = getRefreshToken()
    if (refresh) {
      try {
        await logoutApi(refresh)
      } catch {
        // 网络失败也要清本地状态，否则用户卡在无法退出的界面。
      }
    }
    resetToken()
  }

  // resetToken 只清内存与本地票据，不发请求。
  // 请求拦截器在刷新失败时调用它，避免循环依赖。
  function resetToken(): void {
    token.value = ''
    profile.value = null
    clearTokens()
    disconnectWS()
  }

  // reconnect 在 token 刷新后重连，让服务端按新身份注册定向事件。
  function reconnect(): void {
    reconnectWS()
  }

  return {
    token,
    profile,
    username,
    role,
    isAdmin,
    isTeller,
    isCustomer,
    login,
    register,
    logout,
    fetchMe,
    resetToken,
    reconnect,
  }
})
