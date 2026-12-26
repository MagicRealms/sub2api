import { expect, it } from 'vitest'
import type { MonitorCoverage } from '@/api/channelMonitorV2'
import { emptyHealth, emptyMetric, marketRows, modelInfo, sortRows, type MarketRow } from '../market'

function row(model: string, success: number, ttft: number | null, cache: number): MarketRow {
  return {
    model,
    group_id: 5,
    group_name: 'G',
    platform: 'openai',
    health: emptyHealth(),
    has_traffic: true,
    has_cache_samples: cache >= 0,
    group_success_rate: 0.87,
    buckets: [],
    metrics: {
      ...emptyMetric(),
      success_rate: success,
      cache_rate: Math.max(cache, 0),
      ttft: { ...emptyMetric().ttft, p50_ms: ttft }
    }
  }
}
it('uses model identity, not the protocol, to classify image models and brands', () => {
  expect(modelInfo('nano-banana-3')).toMatchObject({ brand: 'gemini', kind: 'image' })
  expect(modelInfo('gpt-image-2')).toMatchObject({ brand: 'openai', kind: 'image' })
  expect(modelInfo('claude-opus-5')).toMatchObject({ brand: 'claude', kind: 'chat' })
})
it('sorts actual rates and preserves complete failures, zero cache and unknowns', () => {
  const a = row('a', 0.89, 1000, -1)
  const b = row('b', 0, null, 0)
  const c = row('c', 0.72, 410, 0.4)
  const data = [b, c, a]
  expect(sortRows(data, 'success')).toEqual([a, c, b])
  expect(sortRows(data, 'ttft')).toEqual([c, a, b])
  expect(sortRows(data, 'cache')).toEqual([c, b, a])
  expect(data).toEqual([b, c, a])
})
it('never borrows a group representative’s latency or a different model’s probe', () => {
  const a = row('a', 0.85, 2500, 0.7)
  const b = row('b', 1, 500, 0.1)
  const probe = { model: 'c', checked_at: '2026-12-25T00:00:00Z', status: 'operational' }
  const rows = marketRows({
    coverage: {} as MonitorCoverage,
    items: [a],
    model_items: [a, b],
    probe_history_by_group: { 5: [probe, { ...probe, model: 'b' }], 8: [probe] }
  })
  expect(rows).toHaveLength(3)
  expect(rows[0]?.probe_history).toBeUndefined()
  expect(rows[1]?.probe_history?.[0]?.model).toBe('b')
  expect(rows[2]).toMatchObject({
    model: 'c',
    has_traffic: false,
    has_cache_samples: false,
    metrics: { ttft: { p50_ms: null } }
  })
  expect(b.probe_history).toBeUndefined()
})
