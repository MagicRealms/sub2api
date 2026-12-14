import { describe, expect, it } from 'vitest'
import { useUsageRange, usageMinuteBounds } from '../useUsageRange'

describe('usage record range', () => {
  it('keeps the entire last minute and restricts trend details to the selected interval', () => {
    const range = useUsageRange()
    range.setRange({ startDate: '2026-12-14', endDate: '2026-12-14', startClock: '00:02', endClock: '00:02' })
    expect(range.rangeParams.value).toEqual({
      start_time: '2026-12-13T16:02:00.000Z', end_time: '2026-12-13T16:03:00.000Z',
    })
    expect(range.exportRange.value).toBe('202612140002_to_202612140002')
    const start = new Date('2026-12-13T16:00:00Z')
    expect(range.clipTrendPoint({ start, end: new Date('2026-12-13T17:00:00Z') })).toEqual(range.bounds.value)
    expect(range.clipTrendPoint({ start, end: new Date('2026-12-13T16:02:00Z') })).toBeNull()
    range.resetRange()
    expect(range.rangeParams.value).toEqual({ start_date: range.startDate.value, end_date: range.endDate.value })
    expect(range.startClock.value).toBe('00:00')
    expect(range.endClock.value).toBe('23:59')
  })

  it('rejects invalid dates and reversed ranges', () => {
    expect(usageMinuteBounds({ startDate: '2026-02-29', endDate: '2026-03-01' })).toBeNull()
    expect(usageMinuteBounds({ startDate: '2026-05-01', endDate: '2026-04-30' })).toBeNull()
  })
})
