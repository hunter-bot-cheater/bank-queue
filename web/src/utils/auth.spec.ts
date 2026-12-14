import { beforeEach, describe, expect, it } from 'vitest'
import {
  claimAccount,
  isAccountBusy,
  pickFreeAccount,
  releaseAccount,
} from '@/utils/auth'

// 占用表的键名与 utils/auth 内部保持一致，测试直接读写这份数据模拟别的标签页。
const ACTIVE_KEY = 'bank_queue_active_accounts'
const TAB_KEY = 'bank_queue_tab_id'

// otherTab 伪造一条别的标签页的占用记录。
// tab 参数用来造多个不同的标签页，ts 用来验证心跳过期。
function otherTab(tab: string, username: string, ts = Date.now()): void {
  const raw = window.localStorage.getItem(ACTIVE_KEY)
  const tabs: Record<string, { username: string; ts: number }> = raw
    ? (JSON.parse(raw) as Record<string, { username: string; ts: number }>)
    : {}
  tabs[tab] = { username, ts }
  window.localStorage.setItem(ACTIVE_KEY, JSON.stringify(tabs))
}

describe('auth 跨标签页账号占用', () => {
  beforeEach(() => {
    window.localStorage.clear()
    window.sessionStorage.clear()
  })

  it('自己占用的账号不算忙', () => {
    claimAccount('cust_01')
    expect(isAccountBusy('cust_01')).toBe(false)
    expect(isAccountBusy('cust_02')).toBe(false)
  })

  it('其它标签页占用的账号算忙', () => {
    otherTab('tab-a', 'cust_01')
    expect(isAccountBusy('cust_01')).toBe(true)
  })

  it('心跳过期的记录会被忽略', () => {
    // 超过 20 秒没刷新，认为那个标签页已经关掉，账号应当重新可用。
    otherTab('tab-a', 'cust_01', Date.now() - 60000)
    expect(isAccountBusy('cust_01')).toBe(false)
  })

  it('选号时跳过已被占用的账号', () => {
    otherTab('tab-a', 'vip_01')
    otherTab('tab-b', 'vip_02')
    expect(pickFreeAccount(['vip_01', 'vip_02', 'vip_03'])).toBe('vip_03')
  })

  it('全部被占用时返回空串', () => {
    otherTab('tab-a', 'teller_01')
    otherTab('tab-b', 'teller_02')
    expect(pickFreeAccount(['teller_01', 'teller_02'])).toBe('')
  })

  it('释放时只清自己的记录，不误删别人的', () => {
    otherTab('tab-a', 'cust_01')
    claimAccount('cust_02')
    // 传入的用户名与自己记录的不一致，应当什么都不做。
    releaseAccount('cust_01')
    const mine = window.sessionStorage.getItem(TAB_KEY)
    const raw = window.localStorage.getItem(ACTIVE_KEY)
    const tabs = raw ? (JSON.parse(raw) as Record<string, { username: string }>) : {}
    expect(mine).not.toBeNull()
    expect(tabs[mine as string].username).toBe('cust_02')
    expect(tabs['tab-a'].username).toBe('cust_01')
  })
})
