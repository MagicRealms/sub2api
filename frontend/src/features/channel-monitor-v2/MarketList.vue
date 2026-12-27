<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import type { MonitorCoverage, MonitorRange } from '@/api/channelMonitorV2'
import { groupCardHistory, groupHistoryState } from './groupCardHistory'
import {
  formatMonitorMs as ms,
  formatMonitorPercent as percent,
  formatMonitorTokensPerSecond as tps,
  formatMonitorThroughput as rate,
  healthModeState,
  type HealthDisplayMode
} from './monitorFormat'
import { sortRows, type MarketRow, type MarketSort } from './market'
import MarketDetails from './MarketDetails.vue'
import MarketHistory from './MarketHistory.vue'
import type { CheckKind, CheckReport } from '@/api/modelChecks'
import { defineAsyncComponent } from 'vue'
const ModelCheckDialog = defineAsyncComponent(() => import('./ModelCheckDialog.vue'))

const props = defineProps<{
  rows: MarketRow[]
  statuses?: Record<string, string>
  coverage: MonitorCoverage
  range: MonitorRange
  mode: HealthDisplayMode
  showThroughput: boolean
  admin: boolean
  platforms: string[]
  sort: MarketSort
  search: string
}>()
defineEmits<{ reset: [] }>()
const { t } = useI18n()
const page = ref(1)
const size = 20
const selected = ref('')
const check = ref<{ row: MarketRow; kind: CheckKind }>()
const recent = ref<Record<string, string>>({})
watch(
  () => props.statuses,
  () => {
    recent.value = {}
  }
)
function noteResult(report: Pick<CheckReport, 'group_id' | 'model' | 'status'>) {
  recent.value[report.group_id + '/' + report.model] = report.status
}
function checkStatus(row: MarketRow) {
  return recent.value[key(row)] ?? props.statuses?.[key(row)] ?? 'untested'
}
function checkHint(row: MarketRow) {
  const status = checkStatus(row)
  if (status === 'corePassed') return t('channelMonitorV2.checks.coreHint')
  if (status === 'samplePassed') return t('channelMonitorV2.checks.sampleHint')
  if (status === 'consistencyPassed') return t('channelMonitorV2.checks.consistencyHint')
}
const key = (row: MarketRow) => row.group_id + '/' + row.model
const filtered = computed(() => {
  const q = props.search.trim().toLowerCase()
  return sortRows(
    q
      ? props.rows.filter((row) =>
          [row.model, row.group_name, '#' + row.group_id].some((value) => value?.toLowerCase().includes(q))
        )
      : props.rows,
    props.sort
  )
})
const pages = computed(() => Math.ceil(filtered.value.length / size))
const current = computed(() => filtered.value.find((row) => key(row) === selected.value))
const entries = computed(() =>
  filtered.value.slice((page.value - 1) * size, page.value * size).map((row) => {
    const slots = groupCardHistory(row.buckets, props.coverage, row.probe_history)
    const lastProbe = [...slots].reverse().find((slot) => slot.probe)
    const state =
      !row.has_traffic && lastProbe
        ? groupHistoryState(lastProbe, props.mode)
        : healthModeState(row.health, props.mode)
    return { row, slots, state }
  })
)
const times = computed(() => {
  const fmt = new Intl.DateTimeFormat('en-GB', {
    timeZone: 'Asia/Shanghai',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23'
  })
  const stamp = (date: string) => {
    if (!date) return ''
    const d = new Date(date)
    return props.range === '90m' || props.range === '24h'
      ? fmt.format(d)
      : new Intl.DateTimeFormat('zh-CN', {
          timeZone: 'Asia/Shanghai',
          month: '2-digit',
          day: '2-digit'
        }).format(d)
  }
  return [stamp(props.coverage.requested_start), stamp(props.coverage.requested_end || '')]
})
const root = ref<HTMLElement>()
function flip(delta: number) {
  page.value += delta
  root.value?.scrollIntoView({ block: 'start' })
}
watch([() => props.search, () => props.sort, () => props.rows.map(key).sort().join(',')], () => {
  page.value = 1
})
watch(pages, (count) => {
  page.value = Math.max(1, Math.min(page.value, count))
})
watch(current, (value) => {
  if (!value) selected.value = ''
})
</script>

<template>
  <div ref="root" class="market-list" :class="{ extended: showThroughput }" data-testid="market-list">
    <div class="line column-head">
      <span>{{ t('channelMonitorV2.market.identity') }}</span>
      <span>{{ t('channelMonitorV2.market.group') }}</span>
      <span>{{ t('channelMonitorV2.market.state') }}</span>
      <span>{{ t('channelMonitorV2.market.history') }} · {{ range }}</span>
      <span>{{ t('channelMonitorV2.metrics.successRate') }}</span>
      <span>{{ t('channelMonitorV2.market.speed') }}</span>
      <span>{{ t('channelMonitorV2.metrics.cacheRate') }}</span>
      <span v-if="showThroughput">{{ t('channelMonitorV2.market.throughput') }}</span>
      <span class="text-center">{{ t('channelMonitorV2.checks.title') }}</span>
    </div>
    <div
      v-for="{ row, slots, state } in entries"
      :key="key(row)"
      class="line channel"
      :data-group-id="row.group_id"
      :data-model="row.model"
      @click="selected = key(row)"
    >
      <button type="button" class="identity text-left" aria-haspopup="dialog">
        <span class="model-logo"><ModelIcon :model="row.model" size="24px" /></span>
        <span class="min-w-0">
          <b class="block truncate" :title="row.model">{{ row.model }}</b>
        </span>
      </button>
      <span class="group-cell">
        <span class="group-pill" :title="row.group_name">{{ row.group_name }}</span>
      </span>
      <span class="status">
        <span class="status-tag" :data-state="state">
          <i />{{
            state === 'unknown' ? t('channelMonitorV2.market.unrated') : t('channelMonitorV2.cards.' + state)
          }}
        </span>
        <small v-if="!row.has_traffic">{{ t('channelMonitorV2.market.probeOnly') }}</small>
        <small v-else-if="row.health.sample_limited" :title="t('channelMonitorV2.cards.limitedHint')">{{
          t('channelMonitorV2.cards.limited')
        }}</small>
      </span>
      <span class="timeline">
        <MarketHistory :slots="slots" :mode="mode" />
        <small class="flex justify-between"
          ><span>{{ times[0] }}</span
          ><span>{{ times[1] }}</span></small
        >
      </span>
      <span class="success measure">
        <small class="mobile">{{ t('channelMonitorV2.metrics.successRate') }}</small>
        <b>{{
          row.has_traffic && row.metrics.success_rate != null ? percent(row.metrics.success_rate) : '—'
        }}</b>
      </span>
      <span class="delay measure" :class="{ 'image-delay': row.kind === 'image' }">
        <small class="mobile">{{ t('channelMonitorV2.market.speed') }}</small>
        <b class="inline-flex items-center gap-1" :title="row.kind === 'image' ? t('channelMonitorV2.market.imageLatencyHint') : undefined"
          ><Icon name="clock" size="xs" />{{ ms(row.kind === 'image' ? row.metrics.duration.p50_ms : row.metrics.ttft.p50_ms) }}</b
        >
        <small v-if="(row.kind === 'image' ? row.metrics.duration.avg_ms : row.metrics.ttft.avg_ms) != null" class="desktop"
          >{{ row.kind === 'image' ? t('channelMonitorV2.market.imageLatency') : 'AVG' }} {{ ms(row.kind === 'image' ? row.metrics.duration.avg_ms : row.metrics.ttft.avg_ms) }}</small
        >
      </span>
      <span class="cache measure">
        <small class="mobile">{{ t('channelMonitorV2.metrics.cacheRate') }}</small>
        <b>{{ row.has_cache_samples ? percent(row.metrics.cache_rate) : '—' }}</b>
        <span v-if="row.has_cache_samples" class="meter"
          ><i :style="{ width: Math.max(0, Math.min(100, row.metrics.cache_rate * 100)) + '%' }"
        /></span>
      </span>
      <span v-if="showThroughput" class="capacity measure">
        <small class="mobile">TPS</small>
        <b>{{ row.has_traffic ? tps(row.metrics.tpm) : '—' }}<em class="desktop"> tok/s</em></b>
        <small v-if="row.has_traffic" class="desktop">{{ rate(row.metrics.rpm) }} RPM</small>
      </span>
      <div class="tests" @click.stop>
        <button
          type="button"
          class="finger"
          :data-status="checkStatus(row)"
          :title="checkHint(row)"
          aria-haspopup="dialog"
          @click="check = { row, kind: 'fingerprint' }"
        >
          <Icon name="shield" size="xs" />{{ t('channelMonitorV2.checks.fingerprint') }}
          <span>{{ t('channelMonitorV2.checks.' + checkStatus(row)) }}</span>
        </button>
        <button type="button" class="svg-link" aria-haspopup="dialog" @click="check = { row, kind: 'svg' }">
          <Icon name="eye" size="xs" />{{ t('channelMonitorV2.checks.svg') }}
        </button>
      </div>
      <Icon name="chevronRight" size="sm" class="more-arrow" />
    </div>
    <ModelCheckDialog
      v-if="check"
      :row="check.row"
      :initial="check.kind"
      @close="check = undefined"
      @completed="noteResult"
    />
    <div v-if="!entries.length" class="flex flex-col items-center gap-3 py-12 text-sm">
      <Icon name="search" size="lg" class="muted" />
      {{ t('channelMonitorV2.market.noResults') }}
      <button class="text-sky-600" type="button" @click="$emit('reset')">
        {{ t('channelMonitorV2.market.clear') }}
      </button>
    </div>
    <div v-else class="foot muted flex flex-wrap items-center gap-3">
      <span>{{ t('channelMonitorV2.market.total', { count: filtered.length }) }}</span>
      <span class="mr-auto">{{ t('channelMonitorV2.market.observed') }}</span>
      <div v-if="pages > 1" class="inline-flex items-center gap-3">
        <button
          type="button"
          :disabled="page === 1"
          :aria-label="t('channelMonitorV2.market.previous')"
          @click="flip(-1)"
        >
          <Icon name="chevronLeft" size="xs" />
        </button>
        {{ page }} / {{ pages }}
        <button
          type="button"
          :disabled="page === pages"
          :aria-label="t('channelMonitorV2.market.next')"
          @click="flip(1)"
        >
          <Icon name="chevronRight" size="xs" />
        </button>
      </div>
    </div>
    <MarketDetails
      v-if="current"
      :row="current"
      :range="range"
      :mode="mode"
      :coverage="coverage"
      :platforms="platforms"
      :admin="admin"
      @close="selected = ''"
    />
  </div>
</template>

<style scoped>
.market-list {
  scroll-margin-top: 95px;
  --cols: minmax(156px, 1.32fr) minmax(108px, 0.85fr) minmax(73px, 0.54fr) minmax(116px, 1.25fr) minmax(66px, 0.58fr)
    minmax(78px, 0.67fr) minmax(58px, 0.55fr);
  --checks: minmax(139px, 1fr);
}
.line {
  display: grid;
  grid-template-columns: var(--cols) var(--checks) 16px;
  align-items: center;
  padding: 0 var(--pad);
  gap: 12px;
  width: 100%;
  text-align: left;
  border-top: 1px solid var(--line);
  font-variant-numeric: tabular-nums;
}
.extended .line {
  grid-template-columns: var(--cols) minmax(76px, 0.62fr) var(--checks) 16px;
}
.column-head {
  min-height: 40px;
  background: var(--wash);
  color: var(--muted);
  font-size: 12px;
  font-weight: 600;
}
.channel {
  cursor: pointer;
  min-height: 86px;
  font-size: 14px;
  transition: background-color 0.16s;
}
.channel:hover,
.channel:focus-visible {
  background: var(--soft);
  outline-offset: -2px;
}
.identity {
  display: flex;
  align-items: center;
  gap: 12px;
  min-width: 0;
}
.identity b {
  font-size: 14px;
  letter-spacing: -0.2px;
}
.group-cell {
  min-width: 0;
}
.group-pill {
  display: inline-flex;
  max-width: 100%;
  align-items: center;
  border: 1px solid color-mix(in srgb, var(--blue) 20%, var(--line));
  border-radius: 999px;
  padding: 5px 9px;
  color: var(--ink);
  background: color-mix(in srgb, var(--blue) 6%, transparent);
  font-size: 11px;
  font-weight: 600;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.image-delay {
  color: #6d4bd8;
}
.image-delay b,
.image-delay small {
  color: #6d4bd8;
}
.image-delay svg {
  color: #8b5cf6;
}
.line small {
  display: block;
  font-weight: 400;
  color: var(--muted);
  font-size: 11.5px;
  margin-top: 4px;
}
.status-tag {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 600;
  border-radius: 7px;
  background: color-mix(in srgb, var(--color) 11%, transparent);
  color: var(--accent);
  padding: 4px 9px;
}
.status-tag i {
  background: var(--color);
  height: 6px;
  width: 6px;
  border-radius: 50%;
}
.status small {
  padding-left: 5px;
  font-size: 10.5px;
}
.timeline {
  padding-right: 10%;
  min-width: 0;
}
.timeline small {
  display: flex;
  font-size: 10px;
}
.measure b {
  font-weight: 650;
  white-space: nowrap;
}
.success b {
  font-size: 16px;
}
.capacity em {
  font-style: normal;
  font-size: 10px;
  color: var(--muted);
}
.meter {
  margin-top: 7px;
  display: block;
  max-width: 74px;
  height: 4px;
  background: var(--line);
  border-radius: 6px;
  overflow: hidden;
}
.meter i {
  display: block;
  height: 100%;
  background: #32a5ee;
  border-radius: 6px;
}
.more-arrow {
  color: var(--muted);
  transition: transform 0.16s;
}
.channel:hover .more-arrow {
  color: var(--blue);
  transform: translateX(3px);
}
.line .mobile {
  display: none;
}
.foot {
  padding: 15px var(--pad);
  border-top: 1px solid var(--line);
}
.foot button {
  border: 1px solid var(--line);
  padding: 6px;
  border-radius: 8px;
}
.foot button:disabled {
  opacity: 0.45;
}
.tests {
  display: grid;
  justify-items: center;
  gap: 3px;
  cursor: default;
}
.tests button {
  display: inline-flex;
  align-items: center;
  gap: 5px;
  white-space: nowrap;
  font-size: 12px;
  font-weight: 600;
  color: var(--blue);
  padding: 4px 6px;
  border-radius: 8px;
  transition: background-color 0.16s;
}
.tests button:hover {
  background: var(--glow);
}
.tests .finger {
  color: var(--ink);
}
.tests .finger span {
  font-size: 11px;
  line-height: 1.55;
  font-weight: 500;
  border: 1px solid var(--line);
  padding: 1px 6px;
  border-radius: 10px;
  color: var(--muted);
  background: var(--wash);
}
.tests .finger:is([data-status='matched'], [data-status='consistencyPassed'], [data-status='samplePassed']) span {
  background: #dcfce7;
  border-color: #86efac;
  color: #15803d;
  font-weight: 600;
}
.dark .tests .finger:is([data-status='matched'], [data-status='consistencyPassed'], [data-status='samplePassed']) span {
  color: #86efac;
  border-color: #22c55e66;
  background: #16a34a30;
}
.tests .finger[data-status='corePassed'] span {
  color: var(--blue);
  border-color: #2c90ff47;
  background: #2c90ff14;
}
.tests .finger:is([data-status='limited'], [data-status='different']) span {
  background: #ef991613;
  border-color: #ef991647;
  color: #ca761d;
}
@container (max-width:980px) {
  .tests {
    grid-column: span 12;
    display: flex;
    align-items: center;
    justify-content: space-between;
    border-top: 1px dashed var(--line);
    padding-top: 7px;
  }
  .tests button {
    min-height: 32px;
  }
  .column-head,
  .line .desktop,
  .meter {
    display: none;
  }
  .line.channel,
  .extended .line.channel {
    grid-template-columns: repeat(12, minmax(0, 1fr));
    gap: 12px 6px;
    padding: 16px var(--pad);
    position: relative;
  }
  .identity {
    grid-column: span 9;
    gap: 8px;
  }
  .group-cell {
    grid-column: span 12;
    margin-top: -4px;
  }
  .status {
    grid-column: span 3;
    text-align: right;
    padding-right: 20px;
  }
  .status-tag {
    font-size: 11px;
    padding: 3px 6px;
    gap: 4px;
  }
  .timeline {
    grid-column: span 12;
    padding-right: 0;
  }
  .timeline small {
    margin-top: 2px;
  }
  .measure {
    grid-column: span 4;
  }
  .extended .measure {
    grid-column: span 3;
  }
  .line .mobile {
    display: block;
    font-size: 11px;
    line-height: 17px;
    margin: 0 0 2px;
  }
  .measure b {
    font-size: 14px;
  }
  .more-arrow {
    position: absolute;
    right: var(--pad);
    top: 28px;
  }
}
@container (min-width:630px) and (max-width:980px) {
  .identity {
    grid-column: span 5;
  }
  .timeline {
    grid-row: 1;
    grid-column: 6/11;
  }
  .status {
    grid-column: 11/13;
  }
  .measure {
    display: flex;
    gap: 10px;
    align-items: baseline;
  }
}
</style>
