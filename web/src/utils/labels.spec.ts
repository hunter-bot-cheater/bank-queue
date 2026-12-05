import { describe, expect, it } from 'vitest'
import {
  ticketKindLabel,
  ticketStatusLabel,
  windowStateLabel,
  windowStateTagType,
} from '@/utils/labels'

describe('labels', () => {
  it('把号票状态翻成中文', () => {
    expect(ticketStatusLabel('WAITING')).toBe('等待中')
    expect(ticketStatusLabel('CALLED')).toBe('办理中')
    expect(ticketStatusLabel('DONE')).toBe('已完成')
  })

  it('把窗口状态翻成中文并给出标签色', () => {
    expect(windowStateLabel('IDLE')).toBe('空闲')
    expect(windowStateTagType('IDLE')).toBe('success')
    expect(windowStateTagType('BUSY')).toBe('danger')
    expect(windowStateTagType('PAUSED')).toBe('warning')
  })

  it('把号票种类翻成中文', () => {
    expect(ticketKindLabel('normal')).toBe('普通号')
    expect(ticketKindLabel('vip')).toBe('VIP 号')
  })

  it('未知值原样返回，未知状态用中性色', () => {
    expect(ticketStatusLabel('EXPIRED')).toBe('EXPIRED')
    expect(windowStateLabel('LOCKED')).toBe('LOCKED')
    expect(windowStateTagType('LOCKED')).toBe('info')
  })
})
