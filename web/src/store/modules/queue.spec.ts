import { beforeEach, describe, expect, it } from 'vitest'
import { createPinia, setActivePinia } from 'pinia'
import { useQueueStore } from '@/store/modules/queue'
import type { QueueSnapshot } from '@/api/queue'

const snapshot: QueueSnapshot = {
  queues: {
    normal: { waiting: 2, tickets: ['A0001', 'A0002'] },
    vip: { waiting: 1, tickets: ['V0001'] },
  },
  windows: [{ id: 1, name: '1号窗口', state: 'IDLE', current_ticket: '' }],
  stats: { avg_wait_seconds: 30, served: 1 },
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

  it('drops directed events for guests and old versions', () => {
    const store = useQueueStore()
    const event = { ticket_no: 'A0001', window: '1号窗口' }

    store.handleCalledEvent(event, 0, 5)
    expect(store.lastCalled).toBeNull()

    store.handleCalledEvent(event, 7, 5)
    expect(store.lastCalled).toEqual(event)

    store.handleCalledEvent({ ticket_no: 'A0002', window: '2号窗口' }, 7, 4)
    expect(store.lastCalled?.ticket_no).toBe('A0001')
  })
})
