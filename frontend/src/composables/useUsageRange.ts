import { computed, ref } from 'vue'
import { dashboardDate, parseReportingDateTimeInput } from '@/utils/dashboardTime'
import type { TrendPointRange } from '@/utils/trendPointRange'

export interface UsageRange {
  startDate: string
  endDate: string
  startClock?: string
  endClock?: string
}

export function formatUsageRange(range: UsageRange) {
  const start = range.startDate.replace(/-/g, ':') + ':' + (range.startClock ?? '00:00')
  const end = range.endDate.replace(/-/g, ':') + ':' + (range.endClock ?? '23:59')
  return start + '-' + end
}

// The UI includes both selected minutes. API ranges use an exclusive upper bound.
export function usageMinuteBounds(range: UsageRange): TrendPointRange | null {
  const start = parseReportingDateTimeInput(range.startDate + 'T' + (range.startClock ?? '00:00'))
  const last = parseReportingDateTimeInput(range.endDate + 'T' + (range.endClock ?? '23:59'))
  if (!start || !last || start > last) return null
  return { start, end: new Date(last.getTime() + 60_000) }
}

export function useUsageRange() {
  const initial = new Date()
  const startDate = ref(dashboardDate(initial, -1))
  const endDate = ref(dashboardDate(initial))
  const startClock = ref('00:00')
  const endClock = ref('23:59')
  const selection = computed(() => ({
    startDate: startDate.value, endDate: endDate.value,
    startClock: startClock.value, endClock: endClock.value,
  }))
  const rangeLabel = computed(() => formatUsageRange(selection.value))
  const minuteRange = computed(() => startClock.value !== '00:00' || endClock.value !== '23:59')
  const bounds = computed(() => usageMinuteBounds(selection.value))
  const rangeParams = computed(() => {
    if (minuteRange.value && bounds.value) {
      return { start_time: bounds.value.start.toISOString(), end_time: bounds.value.end.toISOString() }
    }
    return { start_date: startDate.value, end_date: endDate.value }
  })
  const exportRange = computed(() => minuteRange.value
    ? rangeLabel.value.replace(/:/g, '').replace('-', '_to_')
    : startDate.value + '_to_' + endDate.value)

  function setRange(range: UsageRange) {
    startDate.value = range.startDate
    endDate.value = range.endDate
    startClock.value = range.startClock ?? '00:00'
    endClock.value = range.endClock ?? '23:59'
  }

  function resetRange() {
    const now = new Date()
    setRange({ startDate: dashboardDate(now, -1), endDate: dashboardDate(now) })
  }

  function clipTrendPoint(point: TrendPointRange | null) {
    const interval = bounds.value
    if (!point || !minuteRange.value || !interval) return point
    const start = point.start < interval.start ? interval.start : point.start
    const end = point.end > interval.end ? interval.end : point.end
    return start < end ? { start, end } : null
  }

  return {
    startDate, endDate, startClock, endClock, rangeLabel, rangeParams, minuteRange, bounds,
    exportRange, setRange, resetRange, clipTrendPoint,
  }
}
