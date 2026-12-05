import { defineStore } from 'pinia'
import { computed, ref } from 'vue'
import {
  getQueue,
  getMyTicket,
  type QueueSnapshot,
  type TicketView,
} from '@/api/queue'
import type { CalledEventData } from '@/utils/ws'

// 初始快照，WebSocket 首包到达前页面用它渲染空态。
const emptySnapshot: QueueSnapshot = {
  queues: {
    normal: { waiting: 0, tickets: [] },
    vip: { waiting: 0, tickets: [] },
  },
  windows: [],
  stats: { avg_wait_seconds: 0, served: 0 },
}

// 队列运行态。version 只增不减，旧包直接丢弃。
export const useQueueStore = defineStore('queue', () => {
  const snapshot = ref<QueueSnapshot>(emptySnapshot)
  const version = ref(0)
  const myTicket = ref<TicketView | null>(null)
  const lastCalled = ref<CalledEventData | null>(null)

  const totalWaiting = computed(
    () => snapshot.value.queues.normal.waiting + snapshot.value.queues.vip.waiting,
  )

  // applyQueueSnapshot 按 version 决定是否替换快照。
  // 同一版本的重复推送直接忽略，避免定时器每 5 秒引起一次无意义重绘。
  function applyQueueSnapshot(data: QueueSnapshot, incomingVersion = 0): void {
    if (incomingVersion > 0 && incomingVersion <= version.value) {
      return
    }
    if (incomingVersion > 0) {
      version.value = incomingVersion
    }
    snapshot.value = data
  }

  // handleCalledEvent 记住最近一次叫号，页面据此弹通知。
  function handleCalledEvent(data: CalledEventData, userID: number, incomingVersion = 0): void {
    // userID 仅用于将来按用户过滤，后端已经做了定向推送。
    if (userID === 0) {
      return
    }
    if (incomingVersion > 0 && incomingVersion <= version.value) {
      return
    }
    if (incomingVersion > 0) {
      version.value = incomingVersion
    }
    lastCalled.value = data
  }

  // refresh 是 WebSocket 不可用时的轮询兜底。
  async function refresh(): Promise<void> {
    try {
      const data = await getQueue()
      snapshot.value = data
    } catch {
      // 轮询失败保留上一份快照，页面不会闪成空白。
    }
  }

  // setMyTicket 直接写入取号接口返回的号票，省掉一次额外请求。
  // 之后仍会调用 refreshMyTicket 与后端对齐，这里只负责让按钮立刻响应。
  function setMyTicket(ticket: TicketView | null): void {
    myTicket.value = ticket
  }

  // refreshMyTicket 拉取当前用户的号票。
  async function refreshMyTicket(): Promise<void> {
    try {
      myTicket.value = await getMyTicket()
    } catch {
      myTicket.value = null
    }
  }

  return {
    snapshot,
    version,
    myTicket,
    lastCalled,
    totalWaiting,
    applyQueueSnapshot,
    handleCalledEvent,
    refresh,
    refreshMyTicket,
    setMyTicket,
  }
})
