<script setup lang="ts">
import { computed, onBeforeUnmount, shallowRef, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import { getGroupCards, type MonitorCoverage, type MonitorRange } from '@/api/channelMonitorV2'
import { groupCardHistory, type GroupHistorySlot } from './groupCardHistory'
import { marketRows, type MarketRow } from './market'
import { formatMonitorMs as ms, formatMonitorPercent as percent, type HealthDisplayMode } from './monitorFormat'
import MarketHistory from './MarketHistory.vue'

const props = defineProps<{
  row: MarketRow
  coverage: MonitorCoverage
  range: MonitorRange
  mode: HealthDisplayMode
  admin: boolean
  platforms: string[]
}>()
const emit = defineEmits<{ close: [] }>()
const { t, locale } = useI18n()
const ranges: MonitorRange[] = ['90m', '24h', '7d', '30d']
interface Series {
  row?: MarketRow
  slots: GroupHistorySlot[]
}
function series(coverage: MonitorCoverage, row?: MarketRow): Series {
  return { row, slots: groupCardHistory(row?.buckets || [], coverage, row?.probe_history) }
}
const other = shallowRef<Partial<Record<MonitorRange, Series | 'error'>>>({})
const windows = computed(() =>
  ranges.map((range) => {
    const info = range === props.range ? series(props.coverage, props.row) : other.value[range]
    return { range, series: info === 'error' ? null : info, error: info === 'error' }
  })
)
const focus = ref({ range: props.range, start: 0 })
const current = computed(() => windows.value.find((item) => item.range === focus.value.range)?.series)
const sample = computed(() => current.value?.slots.find((slot) => slot.start === focus.value.start))
const timing = computed(() => {
  if (!sample.value) return ''
  const fmt = new Intl.DateTimeFormat(locale.value, {
    timeZone: 'Asia/Shanghai',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    hourCycle: 'h23'
  })
  return fmt.format(sample.value.start) + ' – ' + fmt.format(sample.value.end)
})
function select(range: MonitorRange, slot: GroupHistorySlot) {
  focus.value = { range, start: slot.start }
}
function latest(range: MonitorRange, data: Series) {
  const slots = data.slots
  const end = [...slots].reverse().find((slot) => slot.bucket || slot.probe) || slots.at(-1)
  if (end) select(range, end)
}
let controller: AbortController
async function load(range: MonitorRange) {
  const { signal } = controller
  other.value = { ...other.value, [range]: undefined }
  const { model, group_id } = props.row
  try {
    const data = await getGroupCards(
      { range, models: [model], groupIds: [group_id], platforms: props.platforms },
      props.admin,
      signal
    )
    if (signal.aborted) return
    const row = marketRows(data).find((item) => item.group_id === group_id && item.model === model)
    other.value = { ...other.value, [range]: series(data.coverage, row) }
  } catch {
    if (!signal.aborted) other.value = { ...other.value, [range]: 'error' }
  }
}
watch(
  () => props.row,
  () => {
    controller?.abort()
    controller = new AbortController()
    other.value = {}
    latest(props.range, series(props.coverage, props.row))
    for (const range of ranges) if (range !== props.range) void load(range)
  },
  { immediate: true }
)
onBeforeUnmount(() => controller?.abort())
const metrics = computed(() => current.value?.row?.metrics)
</script>

<template>
  <BaseDialog show width="wide" :title="t('channelMonitorV2.market.detail')" @close="emit('close')">
    <section class="market-theme details" data-testid="market-details">
      <div class="flex items-center gap-3">
        <span class="model-logo"><ModelIcon :model="row.model" size="27px" /></span>
        <div class="min-w-0 flex-1">
          <h3 class="break-all text-lg font-bold">
            {{ row.model === '__other__' ? t('channelMonitorV2.otherModels') : row.model }}
          </h3>
          <span class="muted">{{ row.group_name }} · #{{ row.group_id }}</span>
        </div>
        <span v-if="row.health.sample_limited" class="muted" :title="t('channelMonitorV2.cards.limitedHint')">{{
          t('channelMonitorV2.cards.limited')
        }}</span>
      </div>
      <div class="readings">
        <div>
          <small>{{ focus.range }} · {{ t('channelMonitorV2.metrics.successRate') }}</small
          ><b>{{
            metrics?.success_rate != null && current?.row?.has_traffic ? percent(metrics.success_rate) : '—'
          }}</b>
        </div>
        <div>
          <small>{{ t('channelMonitorV2.market.speed') }} P50</small><b>{{ ms(metrics?.ttft.p50_ms) }}</b>
        </div>
        <div>
          <small>{{ t('channelMonitorV2.metrics.cacheRate') }}</small
          ><b>{{ current?.row?.has_cache_samples && metrics ? percent(metrics.cache_rate) : '—' }}</b>
        </div>
        <div>
          <small>{{ t('channelMonitorV2.market.duration') }} P50</small><b>{{ ms(metrics?.duration.p50_ms) }}</b>
        </div>
      </div>
      <div class="muted flex flex-wrap gap-x-4 gap-y-1">
        <span>{{ t('channelMonitorV2.market.speed') }}</span>
        <span>AVG {{ ms(metrics?.ttft.avg_ms) }}</span
        ><span>P90 {{ ms(metrics?.ttft.p90_ms) }}</span
        ><span>P95 {{ ms(metrics?.ttft.p95_ms) }}</span>
      </div>
      <div class="mb-3 mt-6 flex flex-wrap items-center justify-between gap-2">
        <h4 class="text-sm font-semibold">{{ t('channelMonitorV2.market.compare') }}</h4>
        <span class="muted"
          >{{ t('channelMonitorV2.healthMode.label') }} · {{ t('channelMonitorV2.healthMode.' + mode) }}</span
        >
      </div>
      <div
        v-for="item in windows"
        :key="item.range"
        class="window"
        :data-window="item.range"
        :class="{ chosen: focus.range === item.range }"
      >
        <button type="button" :disabled="!item.series" @click="item.series && latest(item.range, item.series)">
          {{ item.range }}
        </button>
        <template v-if="item.series">
          <MarketHistory
            :slots="item.series.slots"
            :mode="mode"
            interactive
            :active="focus.range === item.range ? focus.start : undefined"
            @select="select(item.range, $event)"
          />
          <strong>{{
            item.series.row?.has_traffic && item.series.row.metrics.success_rate != null
              ? percent(item.series.row.metrics.success_rate)
              : '—'
          }}</strong>
        </template>
        <button v-else-if="item.error" type="button" class="col-span-2 text-right" @click="load(item.range)">
          {{ t('channelMonitorV2.market.historyMissing') }} · {{ t('channelMonitorV2.market.retry') }}
        </button>
        <span v-else class="col-span-2 h-5 animate-pulse rounded-md bg-gray-100 dark:bg-dark-700" />
      </div>
      <p class="muted mt-2">{{ t('channelMonitorV2.market.pick') }}</p>
      <section class="sample" v-if="sample">
        <div class="flex flex-wrap justify-between gap-1">
          <b>{{ focus.range }} · {{ timing }}</b>
          <span>{{
            sample.bucket
              ? t('channelMonitorV2.cards.requestSource')
              : sample.probe
                ? t('channelMonitorV2.cards.probeFallback')
                : t('channelMonitorV2.cards.noTraffic')
          }}</span>
        </div>
        <div v-if="sample.bucket" class="mt-2 flex flex-wrap gap-x-4 gap-y-1">
          <span
            >{{ t('channelMonitorV2.metrics.successRate') }}
            {{
              sample.bucket.metrics.success_rate != null ? percent(sample.bucket.metrics.success_rate) : '—'
            }}</span
          >
          <span>{{ t('channelMonitorV2.metrics.ttftP50') }} {{ ms(sample.bucket.metrics.ttft.p50_ms) }}</span>
          <span>{{ t('channelMonitorV2.market.duration') }} {{ ms(sample.bucket.metrics.duration.avg_ms) }}</span>
          <span v-if="sample.bucket.health.sample_limited">{{ t('channelMonitorV2.cards.limited') }}</span>
        </div>
        <div v-else-if="sample.probe" class="mt-2">
          {{ t('channelMonitorV2.cards.probeLatency', { value: ms(sample.probe.latency_ms) }) }} ·
          {{ t('channelMonitorV2.cards.probeSampleHint') }}
        </div>
        <p v-else class="mt-2">{{ t('channelMonitorV2.market.noData') }}</p>
      </section>
      <p class="muted mt-3">{{ t('channelMonitorV2.market.observed') }}</p>
    </section>
  </BaseDialog>
</template>

<style scoped>
.details {
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}
.readings {
  display: grid;
  grid-template-columns: repeat(4, minmax(0, 1fr));
  gap: 8px;
  margin: 20px 0 10px;
}
.readings div {
  background: var(--wash);
  border: 1px solid var(--line);
  padding: 12px;
  border-radius: 12px;
}
.readings small {
  color: var(--muted);
  font-size: 12px;
}
.readings b {
  display: block;
  margin-top: 4px;
  font-size: 19px;
}
.readings div:first-child b {
  color: var(--blue);
}
.window {
  display: grid;
  grid-template-columns: 42px 1fr 68px;
  align-items: center;
  gap: 12px;
  min-height: 46px;
  padding: 0 12px;
  border-radius: 10px;
}
.window > button {
  font-weight: 600;
  color: var(--blue);
}
.window strong {
  text-align: right;
}
.chosen {
  background: var(--soft);
}
.sample {
  background: var(--wash);
  border: 1px solid var(--line);
  padding: 14px;
  border-radius: 12px;
  margin-top: 16px;
  min-height: 80px;
}
@media (max-width: 640px) {
  .readings {
    grid-template-columns: 1fr 1fr;
  }
  .window {
    grid-template-columns: 28px 1fr 49px;
    gap: 6px;
    padding: 0 5px;
    font-size: 11px;
  }
  .details {
    font-size: 12px;
  }
}
</style>
