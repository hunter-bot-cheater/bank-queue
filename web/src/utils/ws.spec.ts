import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { connectWS, disconnectWS, isWSConnected, reconnectWS } from '@/utils/ws'

// FakeSocket 记录每次 new WebSocket 的调用，用来断言连接数量。
class FakeSocket {
  static instances: FakeSocket[] = []
  static OPEN = 1

  url: string
  readyState = 0
  onopen: (() => void) | null = null
  onmessage: ((event: MessageEvent<string>) => void) | null = null
  onclose: (() => void) | null = null
  onerror: (() => void) | null = null
  closed = false

  constructor(url: string) {
    this.url = url
    FakeSocket.instances.push(this)
  }

  close(): void {
    this.closed = true
    this.readyState = 3
  }

  // open 模拟握手完成，让 isWSConnected 能返回 true。
  open(): void {
    this.readyState = FakeSocket.OPEN
  }
}

const noopSnapshot = (): void => {}
const noopCalled = (): void => {}

describe('ws client', () => {
  beforeEach(() => {
    FakeSocket.instances = []
    vi.stubGlobal('WebSocket', FakeSocket)
    vi.useFakeTimers()
  })

  afterEach(() => {
    disconnectWS()
    vi.useRealTimers()
    vi.unstubAllGlobals()
  })

  it('重复调用 connectWS 只建立一条连接', () => {
    connectWS(noopSnapshot, noopCalled)
    connectWS(noopSnapshot, noopCalled)

    expect(FakeSocket.instances).toHaveLength(1)
  })

  it('isWSConnected 反映握手状态', () => {
    connectWS(noopSnapshot, noopCalled)
    expect(isWSConnected()).toBe(false)

    FakeSocket.instances[0].open()
    expect(isWSConnected()).toBe(true)

    disconnectWS()
    expect(isWSConnected()).toBe(false)
  })

  it('主动断开后不再排队重连', () => {
    connectWS(noopSnapshot, noopCalled)
    disconnectWS()

    expect(FakeSocket.instances[0].closed).toBe(true)
    // 被摘掉 onclose 的连接即使触发关闭回调，也不该再新建连接。
    FakeSocket.instances[0].onclose?.()
    vi.advanceTimersByTime(60_000)
    expect(FakeSocket.instances).toHaveLength(1)
  })

  it('reconnectWS 关掉旧连接再新建一条', () => {
    connectWS(noopSnapshot, noopCalled)
    FakeSocket.instances[0].open()

    reconnectWS()

    expect(FakeSocket.instances).toHaveLength(2)
    expect(FakeSocket.instances[0].closed).toBe(true)
    expect(FakeSocket.instances[1].closed).toBe(false)
  })

  it('连接意外断开后按退避重连', () => {
    connectWS(noopSnapshot, noopCalled)
    const first = FakeSocket.instances[0]
    // 模拟服务端断开：先清空 socket 引用再触发 onclose。
    first.onclose?.()

    vi.advanceTimersByTime(1000)
    expect(FakeSocket.instances).toHaveLength(2)
  })
})
