<template>
  <div class="monitor-group-cards" data-testid="monitor-group-cards">
    <div class="mb-4 flex flex-wrap items-center justify-between gap-2 text-xs text-gray-500 dark:text-gray-400">
      <p>{{ t('channelMonitorV2.cards.description') }}</p>
      <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
        <span class="inline-flex items-center gap-1.5"><i class="h-2.5 w-2.5 rounded-sm health-healthy" />{{ t('channelMonitorV2.cards.requestSource') }}</span>
        <span class="inline-flex items-center gap-1.5"><i class="history-probe h-2.5 w-2.5 rounded-sm health-healthy" />{{ t('channelMonitorV2.cards.probeFallback') }}</span>
      </div>
    </div>
    <div v-if="entries.length" class="grid gap-4 md:grid-cols-2 xl:grid-cols-3">
      <article v-for="{ card, slots, latest } in entries" :key="card.group_id" class="monitor-group-card min-w-0 rounded-3xl border border-gray-200/80 bg-white p-4 transition-shadow hover:shadow-md dark:border-dark-600/70 dark:bg-dark-800 sm:p-5" :data-group-id="card.group_id">
        <header class="flex items-start gap-3">
          <span class="group-icon flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl ring-1 ring-inset ring-black/5 dark:ring-white/10" :class="platformBadgeLightClass(card.platform)" :title="providerName(card.platform)">
            <PlatformIcon :platform="card.platform as GroupPlatform" size="lg" class="!h-6 !w-6" />
          </span>
          <div class="min-w-0 flex-1">
            <h2 class="truncate text-sm font-bold text-gray-900 dark:text-gray-100" :title="card.group_name">{{ card.group_name || `#${card.group_id}` }}</h2>
            <span class="mt-1 inline-block text-[11px] font-medium text-gray-500 dark:text-gray-400">{{ providerName(card.platform) }}</span>
          </div>
          <span class="inline-flex shrink-0 items-center gap-1.5 text-[11px] font-medium text-gray-600 dark:text-gray-300" :title="latest ? slotLabel(latest) : undefined">
            <i class="status-dot" :class="[`health-${latest ? groupHistoryState(latest, healthMode) : 'unknown'}`, { 'history-probe': latest?.probe }]" />{{ latest ? slotStatus(latest) : t('channelMonitorV2.cards.unknown') }}
          </span>
        </header>
        <div class="mt-3 flex min-w-0 items-center gap-1.5 rounded-lg bg-gray-50 px-2.5 py-1.5 dark:bg-dark-900/50" :title="t('channelMonitorV2.cards.selectionHint')">
          <Icon name="cube" size="sm" class="shrink-0 text-gray-400" />
          <span class="min-w-0 truncate font-mono text-xs text-gray-700 dark:text-gray-300" :title="modelLabel(card)">{{ modelLabel(card) }}</span>
          <span v-if="card.has_traffic && card.health.sample_limited" class="shrink-0 text-[10px] text-gray-400" :title="t('channelMonitorV2.cards.modelLimitedHint')">{{ t('channelMonitorV2.cards.limited') }}</span>
          <span v-if="card.has_cache_samples" class="ml-auto shrink-0 text-[10px] text-primary-600 dark:text-primary-300">{{ t('channelMonitorV2.cards.bestCache') }}</span>
        </div>
        <dl class="mt-4 grid grid-cols-3 gap-2">
          <div class="rounded-2xl border border-gray-100 bg-gray-50/60 px-2.5 py-3 dark:border-dark-700 dark:bg-dark-900/30" :title="t('channelMonitorV2.cards.groupSuccessHint')">
            <dt class="min-h-7 text-[10px] leading-[14px] text-gray-500 dark:text-gray-400">{{ t('channelMonitorV2.cards.groupSuccessRate') }}</dt>
            <dd class="card-metric-value mt-1.5 font-bold tabular-nums text-gray-900 dark:text-gray-100">{{ formatSuccessRate(card.group_success_rate) }}</dd>
          </div>
          <div class="rounded-2xl border border-gray-100 bg-gray-50/60 px-2.5 py-3 dark:border-dark-700 dark:bg-dark-900/30" :title="formatLatencyPrivacy(card.metrics.ttft.p50_ms, card.metrics.ttft.p90_ms, card.metrics.ttft.avg_ms, card.metrics.ttft.p95_ms)">
            <dt class="min-h-7 text-[10px] leading-[14px] text-gray-500 dark:text-gray-400">{{ t('channelMonitorV2.metrics.ttftP50') }}</dt>
            <dd class="card-metric-value mt-1.5 font-bold tabular-nums text-gray-900 dark:text-gray-100">{{ card.has_traffic ? formatMonitorMs(card.metrics.ttft.p50_ms) : '—' }}</dd>
          </div>
          <div class="rounded-2xl border border-gray-100 bg-gray-50/60 px-2.5 py-3 dark:border-dark-700 dark:bg-dark-900/30">
            <dt class="min-h-7 text-[10px] leading-[14px] text-gray-500 dark:text-gray-400">{{ t('channelMonitorV2.metrics.cacheRate') }}</dt>
            <dd class="card-metric-value mt-1.5 font-bold tabular-nums text-gray-900 dark:text-gray-100">{{ card.has_cache_samples ? formatMonitorPercent(card.metrics.cache_rate) : '—' }}</dd>
          </div>
        </dl>
        <div class="mt-4 border-t border-gray-100 pt-3 dark:border-dark-700">
          <div class="mb-2 flex items-center justify-between gap-2 text-[10px] text-gray-500 dark:text-gray-400">
            <span>{{ t('channelMonitorV2.cards.window', { range: rangeLabel }) }}</span>
            <span>{{ t('channelMonitorV2.cards.historyLabel', { interval: intervalLabel }) }}</span>
          </div>
          <div class="mb-2 flex items-center gap-3 text-[10px] text-gray-500 dark:text-gray-400" aria-hidden="true">
            <span v-for="state in ['healthy', 'warning', 'critical', 'unknown']" :key="state" class="inline-flex items-center gap-1"><i class="status-dot" :class="`health-${state}`" />{{ t(`channelMonitorV2.cards.${state}`) }}</span>
          </div>
          <div class="group-history flex h-6 items-stretch gap-0.5 sm:gap-[3px]" role="group" :aria-label="t('channelMonitorV2.cards.historyHint')">
            <button v-for="slot in slots" :key="slot.start" type="button" class="min-w-0 flex-1 rounded-sm transition-opacity hover:opacity-70 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary-500" :class="[`health-${groupHistoryState(slot, healthMode)}`, { 'history-probe': slot.probe }]" :aria-label="slotLabel(slot)" @mouseenter="showTooltip($event, slot)" @mouseleave="closeTooltip" @focus="showTooltip($event, slot)" @blur="closeTooltip" @click="showTooltip($event, slot)" />
          </div>
          <div class="mt-1.5 flex justify-between text-[10px] text-gray-400 dark:text-gray-500">
            <span>{{ slots.length ? time(slots[0]!.start) : '—' }}</span><span>{{ slots.length ? time(slots[slots.length - 1]!.end) : '—' }}</span>
          </div>
        </div>
      </article>
    </div>
    <p v-else class="py-12 text-center text-sm text-gray-500">{{ t('channelMonitorV2.empty.title') }}</p>
    <p class="mt-4 text-[11px] leading-relaxed text-gray-400 dark:text-gray-500">{{ t('channelMonitorV2.cards.historyHint') }}</p>
    <FloatingPanel :open="!!tooltipSlot" :anchor="tooltipAnchor" :min-width="220" :max-height="300" role="tooltip" class="group-history-tooltip rounded-2xl border border-gray-200 bg-white p-3 text-xs leading-relaxed text-gray-700 shadow-xl dark:border-dark-600 dark:bg-dark-800 dark:text-gray-200" @close="closeTooltip">
      <template v-if="tooltipSlot">
        <p class="font-semibold">{{ time(tooltipSlot.start) }} — {{ time(tooltipSlot.end) }}</p>
        <template v-if="tooltipSlot.probe">
          <p class="font-medium">{{ probeLabel(tooltipSlot.probe.status) }}</p>
          <p class="mt-1 text-gray-500 dark:text-gray-400">{{ t('channelMonitorV2.cards.probe', { model: tooltipSlot.probe.model }) }}</p>
          <p class="text-gray-500 dark:text-gray-400">{{ t('channelMonitorV2.cards.sampleAt', { time: time(tooltipSlot.probe.checked_at) }) }}</p>
          <p v-if="tooltipSlot.probe.latency_ms != null">{{ t('channelMonitorV2.cards.probeLatency', { value: formatMonitorMs(tooltipSlot.probe.latency_ms) }) }}</p>
          <p class="mt-1 text-gray-400">{{ t('channelMonitorV2.cards.probeSampleHint') }}</p>
        </template>
        <template v-else-if="tooltipSlot.bucket">
          <p class="font-medium">{{ t('channelMonitorV2.cards.requestSource') }} · {{ slotStatus(tooltipSlot) }}</p>
          <p v-if="tooltipSlot.bucket.health.sample_limited" class="my-1 text-gray-500 dark:text-gray-400">{{ t('channelMonitorV2.cards.limitedHint') }}</p>
          <p>{{ t('channelMonitorV2.metrics.successRateValue', { value: formatSuccessRate(tooltipSlot.bucket.metrics.success_rate) }) }}</p>
          <p>{{ t('channelMonitorV2.metrics.ttftValue', { value: formatMonitorMs(tooltipSlot.bucket.metrics.ttft.p50_ms) }) }}</p>
          <p>{{ t('channelMonitorV2.metrics.cacheRateValue', { value: tooltipSlot.bucket.health.cache === 'unknown' ? '—' : formatMonitorPercent(tooltipSlot.bucket.metrics.cache_rate) }) }}</p>
        </template>
        <p v-else>{{ t('channelMonitorV2.matrix.noTraffic') }}</p>
      </template>
    </FloatingPanel>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { MonitorCoverage, MonitorGroupCard } from '@/api/channelMonitorV2'
import type { GroupPlatform } from '@/types'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import FloatingPanel from '@/components/common/FloatingPanel.vue'
import { platformBadgeLightClass } from '@/utils/platformColors'
import { formatLatencyPrivacy, formatMonitorMs, formatMonitorPercent, type HealthDisplayMode } from './monitorFormat'
import { groupCardHistory, groupHistoryState, type GroupHistorySlot } from './groupCardHistory'

const props = defineProps<{ cards: MonitorGroupCard[]; coverage: MonitorCoverage; healthMode: HealthDisplayMode; rangeLabel: string }>()
const { t, locale } = useI18n()
const intervalLabel = computed(() => {
  const seconds = props.coverage.bucket_seconds
  if (seconds >= 86400) return t('channelMonitorV2.cards.days', { count: seconds / 86400 })
  if (seconds >= 3600) return t('channelMonitorV2.cards.hours', { count: seconds / 3600 })
  return t('channelMonitorV2.cards.minutes', { count: seconds / 60 })
})
const entries = computed(() => props.cards.map(card => {
  const slots = groupCardHistory(card.buckets, props.coverage, card.probe_history)
  const observed = slots.filter(slot => slot.bucket || slot.probe)
  return { card, slots, latest: observed[observed.length - 1] }
}))
const tooltipSlot = ref<GroupHistorySlot | null>(null)
const tooltipAnchor = ref<HTMLElement | null>(null)
function closeTooltip() { tooltipSlot.value = null; tooltipAnchor.value = null }
function showTooltip(event: MouseEvent | FocusEvent, slot: GroupHistorySlot) {
  tooltipAnchor.value = event.currentTarget as HTMLElement
  tooltipSlot.value = slot
}
watch(() => [props.cards, props.healthMode, props.coverage], closeTooltip)
function modelLabel(card: MonitorGroupCard) {
  if (!card.has_traffic || !card.model) return t('channelMonitorV2.cards.noSamples')
  return card.model === '__other__' ? t('channelMonitorV2.otherModels') : card.model
}
function providerName(platform: string) {
  const names: Record<string,string> = { openai: 'OpenAI', anthropic: 'Anthropic', gemini: 'Gemini', grok: 'Grok', kimi: 'Kimi', deepseek: 'DeepSeek', zhipu: 'GLM', kiro: 'Kiro', antigravity: 'Antigravity' }
  return names[platform] || platform || '—'
}
function slotStatus(slot: GroupHistorySlot) {
  return t(`channelMonitorV2.cards.${groupHistoryState(slot, props.healthMode)}`)
}
function probeLabel(status: string) {
  if (status === 'operational') return t('channelMonitorV2.cards.probeOperational')
  if (status === 'degraded') return t('channelMonitorV2.cards.probeDegraded')
  return t('channelMonitorV2.cards.probeFailed')
}
function formatSuccessRate(value: number | null | undefined) {
  return value == null ? '—' : formatMonitorPercent(value)
}
function time(value: string | number) {
  const date = new Date(value)
  if (!Number.isFinite(date.getTime())) return '—'
  return new Intl.DateTimeFormat(locale.value || 'zh-CN', { timeZone: 'Asia/Shanghai', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false }).format(date)
}
function slotLabel(slot: GroupHistorySlot) {
  const interval = `${time(slot.start)} — ${time(slot.end)}`
  if (slot.bucket) return `${interval} · ${t('channelMonitorV2.cards.requestSource')} · ${slotStatus(slot)}`
  if (slot.probe) return `${interval} · ${t('channelMonitorV2.cards.probe', { model: slot.probe.model })} · ${probeLabel(slot.probe.status)}`
  return `${interval} · ${t('channelMonitorV2.cards.noTraffic')}`
}
</script>

<style scoped>
.monitor-group-card { container-type: inline-size; }
.card-metric-value { font-size: 14px; font-size: clamp(12px, 5cqi, 18px); }
.status-dot { display: inline-block; width: 6px; height: 6px; border-radius: 999px; }
.history-probe { background-image: repeating-linear-gradient(135deg, rgb(15 23 42 / 35%) 0 1px, transparent 1px 4px); }
.health-healthy { background-color: #10b981; }
.health-warning { background-color: #f59e0b; }
.health-critical { background-color: #ef4444; }
.health-unknown { background-color: #d1d5db; }
:global(.dark .monitor-group-cards .health-unknown) { background-color: #49596d; }
@media (prefers-reduced-motion: reduce) { .monitor-group-card { transition: none; } }
</style>
