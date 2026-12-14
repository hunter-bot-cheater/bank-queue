import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  login as loginApi,
  logout as logoutApi,
  register as registerApi,
  getMe,
  type AuthResponse,
  type RegisterPayload,
  type UserProfile,
} from '@/api/user'
import {
  getToken,
  getRefreshToken,
  setToken,
  setRefreshToken,
  clearTokens,
  claimAccount,
  releaseAccount,
} from '@/utils/auth'
import { connectWS, disconnectWS, reconnectWS } from '@/utils/ws'
import { useQueueStore } from '@/store/modules/queue'

type Credentials = {
  username: string
  password: string
}

// 登录态与当前用户资料。
// 角色只做菜单展示，真正的权限判定在后端。
export const useUserStore = defineStore('user', () => {
  // token 从 sessionStorage 恢复，profile 需要请求 /users/me 才有。
  // 用 sessionStorage 是为了让同一浏览器的不同标签页各自持有一个账号。
  // 刷新页面后的短暂空窗里，页面不能按角色做硬跳转，只能等 fetchMe 回来。
  const token = ref(getToken())
  const profile = ref<UserProfile | null>(null)

  const username = computed(() => (profile.value ? profile.value.username : ''))
  const role = computed(() => (profile.value ? profile.value.role : ''))
  const isAdmin = computed(() => role.value === 'admin')
  const isTeller = computed(() => role.value === 'teller' || isAdmin.value)
  const isCustomer = computed(() => role.value === 'normal' || role.value === 'vip')

  // applyLogin 保存双 token 与用户资料，并以登录身份重建 WebSocket 连接。
  // 注册与登录共用这一段，保证两条入口的后续行为完全一致。
  // 必须用 reconnectWS：游客连接可能已经建立，connectWS 会因已有连接直接返回，
  // 结果就是登录后仍然收不到本人的定向叫号事件。
  function applyLogin(resp: AuthResponse): void {
    token.value = resp.access_token
    setToken(resp.access_token)
    setRefreshToken(resp.refresh_token)
    profile.value = resp.user
    // 把账号记到跨标签页的占用表里，登录页才能把下一个标签页分配到别的账号。
    claimAccount(resp.user.username)
    const queue = useQueueStore()
    // 先装回调再重连，保证新连接一建立就能正确分发。
    bindQueueHandlers(queue)
    reconnectWS()
  }

  // bindQueueHandlers 把队列 store 接到 WS 回调上。
  // 快照走版本比较，定向叫号事件按号码去重，两者互不影响。
  // 登录后 profile 已就绪，定向事件才能按用户 id 比对。
  function bindQueueHandlers(queue: ReturnType<typeof useQueueStore>): void {
    connectWS(
      (snapshot, version) => queue.applyQueueSnapshot(snapshot, version),
      (data) => queue.handleCalledEvent(data, profile.value?.id ?? 0),
    )
  }

  // fetchMe 在刷新页面后补齐用户资料。
  // 失败时返回 null 但不抛错，守卫与页面仍可继续渲染，只是菜单少了角色入口。
  async function fetchMe(): Promise<UserProfile | null> {
    if (!token.value) {
      return null
    }
    try {
      const data = await getMe()
      profile.value = data
      // 刷新页面后重新认领账号，占用表里这条记录可能已经过期被清掉了。
      claimAccount(data.username)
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

  async function register(data: RegisterPayload): Promise<AuthResponse> {
    const resp = await registerApi(data)
    applyLogin(resp)
    return resp
  }

  // logout 撤销整条刷新链，然后清理本地状态并断开 WS。
  async function logout(): Promise<void> {
    // 用 getRefreshToken 读票，避免存储键名改了两处不同步。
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
  // 供拦截器在刷新失败时调用，避免请求层反向依赖 store 的异步方法。
  // 请求拦截器在刷新失败时调用它，避免循环依赖。
  function resetToken(): void {
    // 先按用户名释放占用，再清资料，否则释放时拿不到是谁。
    releaseAccount(profile.value ? profile.value.username : '')
    token.value = ''
    profile.value = null
    clearTokens()
    disconnectWS()
  }

  // reconnect 在 token 刷新后重连。
  // 服务端只在握手时读 token，换了新票不重连会一直按旧身份推送。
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
