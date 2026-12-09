import type { HealthState, MonitorCoverage, MonitorMatrixBucket, MonitorProbeObservation } from '@/api/channelMonitorV2'
import { healthModeState, type HealthDisplayMode } from './monitorFormat'

export interface GroupHistorySlot {
  start: number
  end: number
  bucket?: MonitorMatrixBucket
  probe?: MonitorProbeObservation
}

const probeStates: ReadonlyMap<string, HealthState> = new Map([
  ['operational', 'healthy'],
  ['degraded', 'warning'],
  ['failed', 'critical'],
  ['error', 'critical'],
])

export function groupHistoryState(slot: GroupHistorySlot, mode: HealthDisplayMode): HealthState {
  if (slot.bucket) return healthModeState(slot.bucket.health, mode)
  if (!slot.probe || mode === 'ttft' || mode === 'cache') return 'unknown'
  return probeStates.get(slot.probe.status) ?? 'unknown'
}

export function groupCardHistory(
  buckets: MonitorMatrixBucket[], coverage: MonitorCoverage, probes: MonitorProbeObservation[] = [],
): GroupHistorySlot[] {
  const start = Date.parse(coverage.requested_start)
  const end = Date.parse(coverage.requested_end ?? '')
  const step = coverage.bucket_seconds * 1000
  const count = (end - start) / step
  if (step <= 0 || !Number.isInteger(count) || count < 1 || count > 30) return []

  const slots: GroupHistorySlot[] = Array.from({ length: count }, (_, index) => ({
    start: start + index * step,
    end: start + (index + 1) * step,
  }))
  const indexAt = (timestamp: number) => (timestamp - start) / step
  for (const bucket of buckets) {
    const index = indexAt(Date.parse(bucket.bucket_start))
    const slot = slots[index]
    if (slot) slot.bucket = bucket
  }
  for (const probe of probes) {
    if (!probeStates.has(probe.status)) continue
    const checkedAt = Date.parse(probe.checked_at)
    const slot = slots[Math.floor(indexAt(checkedAt))]
    if (!slot || slot.bucket) continue
    if (!slot.probe || checkedAt >= Date.parse(slot.probe.checked_at)) slot.probe = probe
  }
  return slots
}
