import { describe, expect, it } from 'vitest'
import type { HealthState, MonitorCoverage, MonitorMatrixBucket, MonitorProbeObservation } from '@/api/channelMonitorV2'
import { groupCardHistory, groupHistoryState } from '../groupCardHistory'

const start = Date.parse('2026-11-08T00:00:00Z')
const hours = 60 * 60 * 1000
const iso = (hour: number) => new Date(start + hour * hours).toISOString()
const coverage = { requested_start: iso(0), requested_end: iso(168), bucket_seconds: 43200 } as MonitorCoverage
const bucket = (hour: number, state: HealthState = 'healthy') => ({
  bucket_start: iso(hour),
  health: { overall: state, ttft: 'unknown' },
}) as MonitorMatrixBucket
const probe = (hour: number, status = 'operational'): MonitorProbeObservation => ({ checked_at: iso(hour), status, model: 'probe-model' })

describe('V2 group card time buckets', () => {
  it('keeps the whole seven-day range and only fills intervals with observations', () => {
    const samples = [bucket(0), bucket(36, 'critical'), bucket(156)]
    const slots = groupCardHistory(samples, coverage, Array.from({ length: 12 }, (_, index) => probe(156 + index)))
    expect(slots).toHaveLength(14)
    expect(slots[0]!.start).toBe(start)
    expect(slots[13]!.end).toBe(start + 168 * hours)
    expect(slots.flatMap(slot => slot.bucket ?? [])).toEqual(samples)
    expect(slots.some(slot => slot.probe)).toBe(false)
    expect(slots.map(slot => groupHistoryState(slot, 'overall')).filter(state => state === 'unknown')).toHaveLength(11)
  })

  it('uses the latest probe only without traffic, ignores stale and pending checks, and keeps missing metrics neutral', () => {
    const slots = groupCardHistory([bucket(24, 'critical')], coverage, [
      probe(12, 'degraded'), probe(-1), probe(167, 'failed'), probe(13, 'paused_traffic'),
      probe(12.5, 'error'), probe(12.25), probe(25), probe(168),
    ])
    expect(slots[0]!.probe).toBeUndefined()
    expect(slots[1]!.probe?.checked_at).toBe(iso(12.5))
    expect(groupHistoryState(slots[1]!, 'overall')).toBe('critical')
    expect(groupHistoryState(slots[1]!, 'ttft')).toBe('unknown')
    expect(groupHistoryState(slots[1]!, 'cache')).toBe('unknown')
    expect(groupHistoryState(slots[2]!, 'overall')).toBe('critical')
    expect(slots[2]!.probe).toBeUndefined()
    expect(slots[13]!.probe?.checked_at).toBe(iso(167))
  })

  it('ignores buckets with the wrong alignment or outside the half-open range', () => {
    const slots = groupCardHistory([bucket(-12), bucket(1), bucket(168)], coverage)
    expect(slots.every(slot => groupHistoryState(slot, 'overall') === 'unknown')).toBe(true)
    const lastDay = { ...coverage, requested_start: iso(144), bucket_seconds: 3600 }
    expect(groupCardHistory([bucket(0), bucket(156)], lastDay)).toHaveLength(24)
  })
})
