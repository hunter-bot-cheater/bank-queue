// 两个 token 分开存，拦截器读 access 时不用解析 JSON。
// 键名带项目前缀，避免同域下其它应用互相覆盖。
const TOKEN_KEY = 'bank_queue_token'
const REFRESH_KEY = 'bank_queue_refresh_token'

// 票据放 sessionStorage 而不是 localStorage。
// localStorage 按来源共享，同一浏览器的两个标签页只能登录同一个账号，
// 想在多个标签页里分别扮演客户、柜员与管理员就无法实现。
// sessionStorage 按标签页隔离，每个标签页各登一个账号，刷新页面仍保留登录态。
function store(): Storage {
  return window.sessionStorage
}

// getToken 读 access token，未登录返回空串。
export function getToken(): string {
  return store().getItem(TOKEN_KEY) || ''
}

// setToken 写 access token。
export function setToken(token: string): void {
  store().setItem(TOKEN_KEY, token)
}

// getRefreshToken 读 refresh token，刷新接口用它换新的票据。
export function getRefreshToken(): string {
  return store().getItem(REFRESH_KEY) || ''
}

// setRefreshToken 写刷新后的新票。
// 漏存会让下一次刷新拿旧票，服务端按重放撤销整条链。
export function setRefreshToken(token: string): void {
  store().setItem(REFRESH_KEY, token)
}

// clearTokens 清空两个票据。登出与刷新失败都走这里。
export function clearTokens(): void {
  store().removeItem(TOKEN_KEY)
  store().removeItem(REFRESH_KEY)
}

// 跨标签页的账号占用表。
// sessionStorage 只在本标签页可见，想知道别的标签页登了谁，只能把占用写进
// localStorage（同源共享），再靠心跳时间判断那个标签页是不是还开着。
const ACTIVE_KEY = 'bank_queue_active_accounts'
const TAB_KEY = 'bank_queue_tab_id'
const ACTIVE_TTL_MS = 20000

// TabEntry 是一个标签页的占用记录，ts 由心跳刷新。
type TabEntry = {
  username: string
  ts: number
}

// tabID 给本标签页生成固定标识，刷新页面后仍然沿用同一个。
// 用它区分「自己」与「别的标签页」，否则本页也会把自己的账号当成被占用。
function tabID(): string {
  const existing = window.sessionStorage.getItem(TAB_KEY)
  if (existing) {
    return existing
  }
  const bytes = new Uint8Array(8)
  crypto.getRandomValues(bytes)
  let id = ''
  for (let i = 0; i < bytes.length; i++) {
    id += bytes[i].toString(16).padStart(2, '0')
  }
  window.sessionStorage.setItem(TAB_KEY, id)
  return id
}

// readTabs 读取占用表，顺手清掉心跳超时的记录。
// 标签页被直接关掉时不会通知别人，只能等心跳过期后再释放账号。
function readTabs(): Record<string, TabEntry> {
  const raw = window.localStorage.getItem(ACTIVE_KEY)
  if (!raw) {
    return {}
  }
  let parsed: Record<string, TabEntry>
  try {
    parsed = JSON.parse(raw) as Record<string, TabEntry>
  } catch {
    return {}
  }
  const now = Date.now()
  const mine = tabID()
  const alive: Record<string, TabEntry> = {}
  for (const key of Object.keys(parsed)) {
    const entry = parsed[key]
    if (!entry || typeof entry.ts !== 'number') {
      continue
    }
    if (key !== mine && now - entry.ts > ACTIVE_TTL_MS) {
      continue
    }
    alive[key] = entry
  }
  return alive
}

// writeTabs 写回占用表。localStorage 不可用时静默失败，只影响自动分配。
function writeTabs(tabs: Record<string, TabEntry>): void {
  try {
    window.localStorage.setItem(ACTIVE_KEY, JSON.stringify(tabs))
  } catch {
    // 隐私模式下写不进去，自动分配退化成总选第一个账号。
  }
}

// claimAccount 把某个账号记在本标签页名下。
// 登录成功与刷新页面恢复身份时都会调用，保证占用表与实际登录态一致。
export function claimAccount(username: string): void {
  if (username === '') {
    return
  }
  const tabs = readTabs()
  tabs[tabID()] = { username, ts: Date.now() }
  writeTabs(tabs)
}

// releaseAccount 释放本标签页的占用。
// 传入用户名时只在占用表里正是这个账号时才删，避免刚换号又被旧回调清掉。
export function releaseAccount(username = ''): void {
  const tabs = readTabs()
  const mine = tabID()
  const entry = tabs[mine]
  if (!entry) {
    return
  }
  if (username !== '' && entry.username !== username) {
    return
  }
  delete tabs[mine]
  writeTabs(tabs)
}

// touchAccount 刷新本标签页的心跳。
// 由 App.vue 的 5 秒定时器调用，超过 20 秒没刷新就认为这个标签页已经关了。
export function touchAccount(): void {
  const tabs = readTabs()
  const mine = tabID()
  const entry = tabs[mine]
  if (!entry) {
    return
  }
  entry.ts = Date.now()
  tabs[mine] = entry
  writeTabs(tabs)
}

// pickFreeAccount 从一组同角色账号里挑第一个没被别的标签页占用的。
// 全部被占用时返回空串，调用方退回手动输入。
export function pickFreeAccount(accounts: string[]): string {
  for (const name of accounts) {
    if (!isAccountBusy(name)) {
      return name
    }
  }
  return ''
}

// isAccountBusy 判断某个账号是否正被别的标签页使用。
// 自己这个标签页的占用不算，否则从本页再点一次会把自己也算成占用。
export function isAccountBusy(username: string): boolean {
  const tabs = readTabs()
  const mine = tabID()
  for (const key of Object.keys(tabs)) {
    if (key === mine) {
      continue
    }
    if (tabs[key].username === username) {
      return true
    }
  }
  return false
}
