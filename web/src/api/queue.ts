import request from '@/utils/request'

// 排队相关的 HTTP 封装。
// 读接口都是公开的，游客也能调用；写接口需要登录，由 request 拦截器带 token。

// QueueView 是一条队列的对外视图，tickets 按队头到队尾排列。
export interface QueueView {
  waiting: number
  tickets: string[]
}

// WindowView 是窗口的实时状态，current_ticket 为空表示没有在办理。
export interface WindowView {
  id: number
  name: string
  state: string
  current_ticket: string
}

// StatsView 是当日累计统计，平均等待按已完成的号票计算。
export interface StatsView {
  avg_wait_seconds: number
  served: number
}

// QueueSnapshot 是公开快照，不含任何用户身份信息。
// 游客订阅到的就是这一份，本人号票要单独调 /tickets/mine。
export interface QueueSnapshot {
  queues: {
    normal: QueueView
    vip: QueueView
  }
  windows: WindowView[]
  stats: StatsView
}

// RingView 是循环队列的底层数组布局，用于界面上的数据结构演示。
// slots 里只有从 head 开始连续 size 个格子是有效数据，下标超过容量会绕回 0。
export interface RingView {
  capacity: number
  size: number
  head: number
  slots: string[]
}

export interface RingSnapshot {
  normal: RingView
  vip: RingView
}

// TicketView 是本人号票的完整视图。
// window_name 在未叫号时为空，insert_used 表示 VIP 插队机会是否已经用过。
export interface TicketView {
  ticket_no: string
  kind: string
  status: string
  seq: number
  window_name: string
  wait_seconds: number
  insert_used: boolean
  created_at: string
  called_at?: string
  completed_at?: string
}

// getQueue 拉全量快照，作为 WebSocket 不可用时的轮询兜底。
export function getQueue(): Promise<QueueSnapshot> {
  return request({ url: '/queue', method: 'GET', quiet: true })
}

// getRingState 拉两条队列的底层数组布局。
export function getRingState(): Promise<RingSnapshot> {
  return request({ url: '/queue/ring', method: 'GET', quiet: true })
}

// getMyTicket 查当前用户等待中的号票。
export function getMyTicket(): Promise<TicketView | null> {
  return request({ url: '/tickets/mine', method: 'GET', quiet: true })
}

// takeNumber 取号，request_id 由前端生成保证幂等。
export function takeNumber(requestId: string): Promise<TicketView> {
  return request({
    url: '/tickets',
    method: 'POST',
    data: { request_id: requestId },
  })
}

// insertTicket VIP 插队到队头。
export function insertTicket(ticketNo: string): Promise<TicketView> {
  return request({
    url: `/tickets/${ticketNo}/insert`,
    method: 'POST',
  })
}

export interface WindowLogView {
  ticket_no: string
  ticket_kind: string
  wait_seconds: number
  called_at: string
  completed_at?: string
}

// getWindowHistory 拉某个窗口最近的历史记录，条数由后端历史上限决定。
export function getWindowHistory(id: number): Promise<WindowLogView[]> {
  return request({ url: `/queue/windows/${id}/history`, method: 'GET', quiet: true })
}

type WindowAction = 'call' | 'complete' | 'pause' | 'resume'

// controlWindow 封装叫号台的四个动作。
export function controlWindow(id: number, action: WindowAction): Promise<TicketView | unknown> {
  return request({ url: `/teller/windows/${id}/${action}`, method: 'POST' })
}
