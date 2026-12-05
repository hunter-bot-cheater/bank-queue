import { describe, expect, it } from 'vitest'
import { buildRingCells, ringTail } from '@/utils/ring'
import type { RingView } from '@/api/queue'

// ring 造一个容量 3 的布局，slots 按底层数组顺序给。
function ring(head: number, size: number, slots: string[]): RingView {
  return { capacity: slots.length, size, head, slots }
}

describe('ring helpers', () => {
  it('head 为 0 时前 size 个格子是有效数据', () => {
    const cells = buildRingCells(ring(0, 2, ['A0001', 'A0002', '']))

    expect(cells.map((cell) => cell.occupied)).toEqual([true, true, false])
    expect(cells[0].isHead).toBe(true)
    expect(cells[1].isHead).toBe(false)
  })

  it('下标绕回时有效区间从 head 跨过数组末尾', () => {
    const cells = buildRingCells(ring(2, 2, ['A0003', '', 'A0002']))

    // head=2：下标 2 与绕回后的下标 0 是有效数据，下标 1 是空的。
    expect(cells[2].occupied).toBe(true)
    expect(cells[0].occupied).toBe(true)
    expect(cells[1].occupied).toBe(false)
    expect(cells[2].isHead).toBe(true)
  })

  it('空队列没有队头也没有队尾', () => {
    const cells = buildRingCells(ring(1, 0, ['', '', '']))

    expect(cells.every((cell) => !cell.occupied)).toBe(true)
    expect(cells.some((cell) => cell.isHead)).toBe(false)
    expect(ringTail(ring(1, 0, ['', '', '']))).toBe(-1)
  })

  it('队尾位置按取模绕回', () => {
    expect(ringTail(ring(2, 1, ['', '', '']))).toBe(0)
    expect(ringTail(ring(0, 2, ['', '', '']))).toBe(2)
    expect(ringTail(ring(1, 3, ['', '', '']))).toBe(1)
  })
})
