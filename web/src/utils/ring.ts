import type { RingView } from '@/api/queue'

// RingCell 描述底层数组里的一个格子。
export interface RingCell {
  index: number
  value: string
  occupied: boolean
  isHead: boolean
}

// buildRingCells 把循环队列布局摊平成按真实下标排列的格子。
// 有效区间从 head 开始连续 size 个，越过容量末尾就绕回 0，
// 所以下标 i 相对 head 的偏移要加上容量再取模。
export function buildRingCells(ring: RingView): RingCell[] {
  const result: RingCell[] = []
  for (let index = 0; index < ring.capacity; index++) {
    let offset = index - ring.head
    if (offset < 0) {
      offset += ring.capacity
    }
    result.push({
      index,
      value: ring.slots[index] || '',
      occupied: offset < ring.size,
      isHead: ring.size > 0 && index === ring.head,
    })
  }
  return result
}

// ringTail 返回下一个入队位置，空队列时没有意义，返回 -1。
export function ringTail(ring: RingView): number {
  if (ring.size === 0 || ring.capacity === 0) {
    return -1
  }
  return (ring.head + ring.size) % ring.capacity
}
