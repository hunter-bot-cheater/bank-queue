import type { QueueSnapshot } from '@/api/queue'
import { getToken } from '@/utils/auth'

// 后端事件类型与 internal/queue/events.go 保持一致。
const TYPE_SNAPSHOT = 'queue.snapshot'
const TYPE_CALLED = 'ticket.called'

export interface QueueEvent {
  type: string
  version: number
  data: QueueSnapshot | CalledEventData
}

export interface CalledEventData {
  ticket_no: string
  window: string
}

type SnapshotHandler = (snapshot: QueueSnapshot, version: number) => void
type CalledHandler = (data: CalledEventData, version: number) => void

// 模块级单例。整个应用只允许一条连接，登录与登出通过 reconnectWS 换身份，
// 不能直接再调 connectWS，否则会同时存在两条连接各推一份快照。
let socket: WebSocket | null = null
let snapshotHandler: SnapshotHandler | null = null
let calledHandler: CalledHandler | null = null
let reconnectTimer = 0
let retries = 0
let stopped = false

// 退避上限 30 秒，前几次按 1、2、4、8 秒增长。
// 后端每 5 秒推一次快照，重连期间页面会退化成轮询，不会长时间没有数据。
function backoff(): number {
  const values = [1000, 2000, 4000, 8000, 30000]
  if (retries >= values.length) {
    return values[values.length - 1]
  }
  return values[retries]
}

// connectWS 建立公开订阅。
// 回调重新赋值而不是累加，多次调用只会保留最后一次注册的处理函数。
// token 走查询参数，浏览器 WebSocket 不能设置 Authorization 头。
// token 缺失或无效时后端降级为游客，这里照常连接。
export function connectWS(snapshot: SnapshotHandler, called: CalledHandler): void {
  snapshotHandler = snapshot
  calledHandler = called
  stopped = false
  open()
}

// open 创建一条连接并挂上四个回调。
// 已有连接时直接返回，避免重复调用 connectWS 后出现两条连接各推一份快照。
function open(): void {
  // 已有连接时直接返回，避免重复调用后出现两条连接各推一份快照。
  if (stopped || socket) {
    return
  }
  const protocol = window.location.protocol === 'https:' ? 'wss:' : 'ws:'
  const host = window.location.host
  const token = getToken()
  const query = token ? `?token=${encodeURIComponent(token)}` : ''
  socket = new WebSocket(`${protocol}//${host}/api/ws/queue${query}`)

  socket.onopen = () => {
    retries = 0
  }

  socket.onmessage = (event: MessageEvent<string>) => {
    let payload: QueueEvent
    try {
      payload = JSON.parse(event.data) as QueueEvent
    } catch {
      return
    }
    // 连接建立时后端立刻推一份全量快照，之后每 5 秒补一次。
    if (payload.type === TYPE_SNAPSHOT && snapshotHandler) {
      snapshotHandler(payload.data as QueueSnapshot, payload.version)
      return
    }
    // 定向事件按号码判断是不是自己的票，判断逻辑交给调用方。
    if (payload.type === TYPE_CALLED && calledHandler) {
      calledHandler(payload.data as CalledEventData, payload.version)
    }
  }

  socket.onclose = () => {
    socket = null
    // 主动断开时 stopped 为 true，不再排队重连。
    if (stopped) {
      return
    }
    const delay = backoff()
    retries++
    reconnectTimer = window.setTimeout(open, delay)
  }

  socket.onerror = () => {
    // 浏览器随后一定会触发 onclose，重连逻辑集中在那里处理。
  }
}

// reconnect 用于登录与登出后切换定向事件资格。
export function reconnectWS(): void {
  disconnectWS()
  stopped = false
  open()
}

// closeSocket 先摘掉回调再关闭。
// 直接 close 会让 onclose 在当前帧之后触发，此时 stopped 已经被改回 false，
// 结果就是主动重连反而多开一条连接。
function closeSocket(): void {
  if (!socket) {
    return
  }
  socket.onopen = null
  socket.onmessage = null
  socket.onclose = null
  socket.onerror = null
  socket.close()
  socket = null
}

// disconnectWS 主动关闭连接并清掉待重连的定时器。
export function disconnectWS(): void {
  stopped = true
  if (reconnectTimer) {
    window.clearTimeout(reconnectTimer)
    reconnectTimer = 0
  }
  closeSocket()
}

// isWSConnected 供轮询兜底判断是否需要发请求。
export function isWSConnected(): boolean {
  return socket !== null && socket.readyState === WebSocket.OPEN
}
