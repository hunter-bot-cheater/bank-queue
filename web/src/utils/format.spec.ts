import { describe, expect, it } from 'vitest'
import { formatTime } from '@/utils/format'

describe('formatTime', () => {
  it('formats an ISO timestamp as month-day hour:minute', () => {
    // 用本地时区构造，避免测试机时区不同导致期望值偏移
    const iso = new Date(2026, 11, 6, 9, 5, 3).toISOString()
    expect(formatTime(iso)).toBe('12-06 09:05')
  })

  it('returns a dash for empty input', () => {
    expect(formatTime('')).toBe('—')
    expect(formatTime(undefined)).toBe('—')
  })

  it('keeps unparsable values untouched', () => {
    expect(formatTime('not-a-time')).toBe('not-a-time')
  })
})
