import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useQueueStore } from '@/store/modules/queue'
import type { QueueSnapshot } from '@/api/queue'

const snapshot: QueueSnapshot = {
  queues: {
    normal: { waiting: 2, tickets: ['A0001', 'A0002'] },
    vip: { waiting: 1, tickets: ['V0001'] },
  },
  windows: [{ id: 1, name: '1号窗口', state: 'IDLE', current_ticket: '', avg_wait_seconds: 0 }],
  stats: { avg_wait_seconds: 30, served: 1 },
  ring: {
    normal: { capacity: 4, size: 2, head: 0, slots: ['A0001', 'A0002', '', ''] },
    vip: { capacity: 4, size: 1, head: 0, slots: ['V0001', '', '', ''] },
  },
}

describe('queue store', () => {
  beforeEach(() => {
    setActivePinia(createPinia())
  })

  it('applies a newer snapshot and ignores older ones', () => {
    const store = useQueueStore()
    store.applyQueueSnapshot(snapshot, 10)
    expect(store.snapshot.queues.normal.waiting).toBe(2)
    expect(store.version).toBe(10)
    expect(store.totalWaiting).toBe(3)

    const stale: QueueSnapshot = {
      ...snapshot,
      queues: { normal: { waiting: 9, tickets: [] }, vip: { waiting: 9, tickets: [] } },
    }
    store.applyQueueSnapshot(stale, 9)
    expect(store.snapshot.queues.normal.waiting).toBe(2)
    expect(store.version).toBe(10)
  })

  it('accepts snapshots without a version for polling', () => {
    const store = useQueueStore()
    store.applyQueueSnapshot(snapshot)
    expect(store.snapshot.queues.vip.waiting).toBe(1)
    expect(store.version).toBe(0)
  })

  it('drops directed events for guests', () => {
    const store = useQueueStore()
    store.handleCalledEvent({ ticket_no: 'A0001', window: '1号窗口' }, 0)
    expect(store.lastCalled).toBeNull()
  })

  // 快照与定向事件走两条通道，快照版本更大时不能把叫号事件过滤掉。
  it('keeps a directed event after a newer snapshot', () => {
    const store = useQueueStore()
    store.applyQueueSnapshot(snapshot, 10)
    store.handleCalledEvent({ ticket_no: 'A0002', window: '2号窗口' }, 7)
    expect(store.lastCalled?.ticket_no).toBe('A0002')
  })

  // 重连后服务端可能重放最近一条事件，重复推送不能触发第二次弹窗。
  it('ignores the same called event twice', () => {
    const store = useQueueStore()
    const event = { ticket_no: 'A0001', window: '1号窗口' }
    store.handleCalledEvent(event, 7)
    const first = store.lastCalled
    store.handleCalledEvent(event, 7)
    expect(store.lastCalled).toBe(first)
  })
})
