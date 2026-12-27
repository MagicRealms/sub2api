<template>
  <BaseDialog :show="show" :title="t('admin.users.usageDetails.title')" width="wide" @close="emit('close')">
    <div class="console-usage-dialog">
      <div v-if="displayUser" class="sw-user-identity">
        <div class="sw-user-avatar">{{ (displayUser.username || displayUser.email || '?').slice(0,1).toUpperCase() }}</div>
        <div class="sw-user-identity-main"><strong :title="displayUser.email">{{ displayUser.email }}</strong><small>#{{ displayUser.id }} · {{ displayUser.username || '—' }} · {{ t(`admin.users.usageDetails.${displayUser.status === 'active' ? 'active' : 'disabled'}`) }}</small></div>
        <div v-if="details" class="sw-source-mini" data-test="usage-source-distribution">
          <span class="sw-source-mini-title">{{ t('admin.users.usageDetails.sourceDistribution') }}</span>
          <div class="sw-source-mini-bars" aria-hidden="true"><i :style="{ width: `${sourceDistribution.subscription.percent}%` }"></i><i :style="{ width: `${sourceDistribution.key.percent}%` }"></i></div>
          <div class="sw-source-mini-legend">
            <span :title="sourceTitle('subscription')"><i class="subscription"></i>{{ t('admin.users.usageDetails.subscriptionShare') }} {{ sourceDistribution.subscription.percent.toFixed(1) }}%</span>
            <span :title="sourceTitle('key')"><i class="key"></i>{{ t('admin.users.usageDetails.keyShare') }} {{ sourceDistribution.key.percent.toFixed(1) }}%</span>
          </div>
        </div>
        <div class="sw-user-balance"><span>{{ t('admin.users.usageDetails.balance') }}</span><strong>{{ money(displayUser.balance) }}</strong></div>
      </div>
      <div v-if="loading" role="status" class="flex justify-center py-12"><LoadingSpinner /></div>
      <div v-else-if="error" role="alert" class="rounded-xl bg-red-50 p-4 text-sm text-red-700 dark:bg-red-900/20 dark:text-red-300">
        <p>{{ t('admin.users.usageDetails.loadFailed') }}</p><button class="btn btn-secondary mt-3" @click="loadDetails">{{ t('admin.users.usageDetails.retry') }}</button>
      </div>
      <template v-else-if="details">
        <div class="sw-user-usage-overview">
        <section class="min-w-0">
          <div class="sw-section-head"><h3><WorkspaceIcon name="analysis" />{{ t('admin.users.usageDetails.sevenDays') }}</h3><button class="sw-section-link" @click="loadDetails">{{ t('admin.users.usageDetails.refresh') }}</button></div>
          <div class="sw-day-pager">
            <button class="sw-day-nav" type="button" :disabled="!details.has_earlier" :aria-label="t('admin.users.usageDetails.olderWeek')" @click="changeWeek(1)">‹</button>
          <div class="sw-day-strip" role="group" :aria-label="t('admin.users.usageDetails.selectDay')">
            <button v-for="day in daysNewestFirst" :key="day.date" :data-test="`usage-day-${day.date}`" :title="`${day.date} · ${number(day.requests)}`" :aria-label="day.date" :aria-pressed="selectedDate === day.date" class="sw-day" :class="{ 'is-selected': selectedDate === day.date }" @click="selectedDate = day.date; page = 1">
              <span class="sw-day-date">{{ day.date === details.end_date ? t('admin.users.usageDetails.today') : day.date.slice(5) }}</span>
              <span class="sw-day-meter" aria-hidden="true"><i :style="{ height: `${Math.max(8, day.requests / maxDayRequests * 100)}%` }"></i></span>
              <span class="sw-day-count">{{ number(day.requests) }}</span>
            </button>
          </div>
            <button class="sw-day-nav" type="button" :disabled="weekOffset === 0" :aria-label="t('admin.users.usageDetails.newerWeek')" @click="changeWeek(-1)">›</button>
          </div>
          <p class="sw-section-meta mt-2">{{ details.timezone }} · {{ selectedDate }}</p>
        </section>
        <section class="sw-user-model-consumption" data-test="usage-model-consumption" :aria-label="t('admin.dashboard.consumptionDistribution')">
          <div class="sw-section-head"><h3><WorkspaceIcon name="models" />{{ t('admin.dashboard.consumptionDistribution') }}</h3><small class="sw-section-meta">{{ t('admin.users.usageDetails.costShare') }}</small></div>
          <div v-if="modelsLoading" role="status" class="sw-model-empty">{{ t('common.loading') }}</div>
          <div v-else-if="modelsError" data-test="usage-model-error" class="sw-model-empty"><span>{{ t('admin.users.usageDetails.distributionFailed') }}</span><button class="sw-section-link" @click="loadModels(true)">{{ t('admin.users.usageDetails.retry') }}</button></div>
          <div v-else-if="modelDistribution.length" class="sw-user-model-list">
            <div v-for="(row, index) in modelDistribution" :key="row.key" data-test="usage-model-row" class="sw-user-model-row" :title="`${row.name} · ${distributionMoney(row.cost)} · ${row.percent.toFixed(1)}%`">
              <div class="sw-user-model-label"><span class="sw-user-model-name"><i :style="{ backgroundColor: workspacePalette[index % workspacePalette.length] }" />{{ row.name }}</span><span class="sw-user-model-cost">{{ distributionMoney(row.cost) }}<small>{{ row.percent.toFixed(1) }}%</small></span></div>
              <div class="sw-user-model-track" aria-hidden="true"><i :style="{ width: `${row.percent}%`, backgroundColor: workspacePalette[index % workspacePalette.length] }" /></div>
            </div>
          </div>
          <p v-else class="sw-model-empty">{{ t('common.noData') }}</p>
        </section>
        </div>
        <section class="sw-usage-summary" data-test="usage-summary" :aria-label="t('admin.users.usageDetails.todayUsage')">
          <MetricCard :label="t('admin.users.usageDetails.requests')" icon="pulse" tone="sky">
            <template #value><span data-test="day-requests">{{ number(selectedUsage.requests) }}</span></template>
            <div class="sw-total-comparison"><span>{{ t('admin.users.usageDetails.totalUsage') }}</span><b data-test="total-requests">{{ number(details.total.requests) }}</b></div>
          </MetricCard>
          <MetricCard label="Token" icon="models" tone="violet">
            <template #value><span data-test="day-tokens" :title="tokenBreakdown(selectedUsage)">{{ formatTokensM(selectedUsage.total_tokens) }}</span></template>
            <div class="sw-total-comparison" :title="tokenBreakdown(details.total)"><span>{{ t('admin.users.usageDetails.totalUsage') }}</span><b data-test="total-tokens">{{ formatTokensM(details.total.total_tokens) }}</b></div>
          </MetricCard>
          <MetricCard :label="t('admin.users.usageDetails.actualCost')" icon="wallet" tone="mint">
            <template #value><span data-test="day-cost">{{ money(selectedUsage.actual_cost) }}</span></template>
            <div class="sw-total-comparison"><span>{{ t('admin.users.usageDetails.totalUsage') }}</span><b data-test="total-cost">{{ money(details.total.actual_cost) }}</b></div>
          </MetricCard>
        </section>
        <section>
          <div class="sw-section-head"><h3><WorkspaceIcon name="key" />{{ t('admin.users.usageDetails.apiKeys') }} <small class="text-gray-400">{{ details.api_keys.length }}</small></h3><input v-model="search" type="search" class="input w-36 sm:w-48" :placeholder="t('admin.users.usageDetails.searchKeys')" :aria-label="t('admin.users.usageDetails.searchKeys')" @input="page = 1" /></div>
          <div class="sw-key-usage-list" data-test="usage-keys">
            <article v-for="key in pagedKeys" :key="key.id" :data-test="`usage-key-${key.id}`" class="sw-key-usage-item">
              <div class="sw-key-identity"><strong :title="`${key.name} · ${key.group_name || ''}`">{{ key.name || `#${key.id}` }}</strong><small class="truncate" :title="`${key.key_preview || ''} · ${key.group_name || ''}`">{{ key.key_preview || '—' }}</small><small :title="`${t('admin.users.usageDetails.lastUsed')} ${dateTime(key.last_used_at)}`">{{ t(`admin.users.usageDetails.${keyStatus(key)}`) }}<span v-if="key.group_name"> · {{ key.group_name }}</span></small></div>
              <div class="sw-key-metric" :title="tokenBreakdown(keyDay(key))"><span>{{ t('admin.users.usageDetails.dayUsage') }}</span><b>{{ money(keyDay(key).actual_cost) }}</b><em>{{ number(keyDay(key).requests) }} / {{ formatTokensM(keyDay(key).total_tokens) }}</em></div>
              <div class="sw-key-metric" :title="tokenBreakdown(key.total)"><span>{{ t('admin.users.usageDetails.totalUsage') }}</span><b>{{ money(key.total.actual_cost) }}</b><em>{{ number(key.total.requests) }} / {{ formatTokensM(key.total.total_tokens) }}</em></div>
            </article>
            <div v-if="filteredKeys.length === 0" class="py-8 text-center text-xs text-gray-400">{{ t('admin.users.usageDetails.noKeys') }}</div>
          </div>
          <div v-if="filteredKeys.length > pageSize" class="mt-3 flex items-center justify-end gap-3 text-xs"><button class="btn btn-secondary" :disabled="page === 1" :aria-label="t('admin.users.usageDetails.previous')" @click="page--">‹</button><span>{{ page }} / {{ pageCount }}</span><button class="btn btn-secondary" :disabled="page >= pageCount" :aria-label="t('admin.users.usageDetails.next')" @click="page++">›</button></div>
        </section>
        <details v-if="displayUser" class="sw-account-extra">
          <summary>{{ t('admin.users.usageDetails.limits') }} · {{ t('admin.users.usageDetails.createdAt') }} · {{ t('admin.users.usageDetails.notes') }}</summary>
          <dl>
            <div><dt>{{ t('admin.users.usageDetails.limits') }}</dt><dd>{{ t('admin.users.usageDetails.limitValues', { concurrency: displayUser.concurrency, rpm: displayUser.rpm_limit || t('admin.users.usageDetails.unlimited') }) }}</dd></div>
            <div><dt>{{ t('admin.users.usageDetails.createdAt') }}</dt><dd>{{ dateTime(displayUser.created_at) }}</dd></div>
            <div><dt>{{ t('admin.users.usageDetails.lastActive') }}</dt><dd>{{ dateTime(displayUser.last_active_at) }}</dd></div>
            <div><dt>{{ t('admin.users.usageDetails.lastUsed') }}</dt><dd>{{ dateTime(displayUser.last_used_at) }}</dd></div>
            <div v-if="displayUser.notes" class="col-span-full"><dt>{{ t('admin.users.usageDetails.notes') }}</dt><dd class="break-words">{{ displayUser.notes }}</dd></div>
          </dl>
        </details>
        <p class="sw-section-meta">{{ t('admin.users.usageDetails.totalHint') }} · {{ t('admin.users.usageDetails.updatedAt') }} {{ dateTime(details.generated_at) }}</p>
      </template>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { DASHBOARD_TIMEZONE } from '@/utils/dashboardTime'
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { UserAPIKeyUsage, UserUsageDay, UserUsageDetails, UserUsageMetrics } from '@/api/admin/users'
import type { AdminUser, ModelStat } from '@/types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import MetricCard from '@/components/workspace/MetricCard.vue'
import WorkspaceIcon from '@/components/workspace/WorkspaceIcon.vue'
import { formatTokenMillions as formatTokensM, workspacePalette } from '@/utils/workspace'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { formatDateTime } from '@/utils/format'

const props = defineProps<{ show: boolean; user: AdminUser | null }>()
const emit = defineEmits<{ (e: 'close'): void }>()
const { t, locale } = useI18n()
const details = ref<UserUsageDetails | null>(null)
const loading = ref(false)
const error = ref(false)
const selectedDate = ref('')
const weekOffset = ref(0)
const search = ref('')
const page = ref(1)
const pageSize = 8
const modelStats = ref<ModelStat[]>([])
const modelsLoading = ref(false)
const modelsError = ref(false)
const detailsGeneration = ref(0)
const modelCache = new Map<string, ModelStat[]>()
let modelController: AbortController | null = null
let modelRequestVersion = 0
let controller: AbortController | null = null
let requestVersion = 0
const zero: UserUsageMetrics = { requests: 0, input_tokens: 0, output_tokens: 0, cache_creation_tokens: 0, cache_read_tokens: 0, total_tokens: 0, actual_cost: 0 }
const displayUser = computed(() => details.value?.user ?? props.user)
const daysNewestFirst = computed(() => [...(details.value?.daily ?? [])].reverse())
const maxDayRequests = computed(() => Math.max(1, ...(details.value?.daily ?? []).map(d => d.requests)))
const selectedDay = computed<UserUsageDay | null>(() => details.value?.daily.find(day => day.date === selectedDate.value) ?? null)
const selectedUsage = computed<UserUsageMetrics>(() => selectedDay.value ?? zero)
const formatLocale = () => locale?.value || 'en-US'
const sourceDistribution = computed(() => {
  const subscription = selectedDay.value?.subscription_usage ?? zero
  const key = selectedDay.value?.key_usage ?? zero
  const total = subscription.actual_cost + key.actual_cost
  const percent = (value: number) => total > 0 ? value / total * 100 : 0
  return {
    subscription: { ...subscription, percent: percent(subscription.actual_cost) },
    key: { ...key, percent: percent(key.actual_cost) }
  }
})
const filteredKeys = computed(() => {
  const term = search.value.trim().toLocaleLowerCase()
  return (details.value?.api_keys ?? [])
    .filter(key => !term || `${key.name} ${key.key_preview} ${key.group_name} ${key.id}`.toLocaleLowerCase().includes(term))
    .slice().sort((a, b) => keyDay(b).actual_cost - keyDay(a).actual_cost || keyDay(b).requests - keyDay(a).requests || b.total.actual_cost - a.total.actual_cost || a.id - b.id)
})
const pageCount = computed(() => Math.max(1, Math.ceil(filteredKeys.value.length / pageSize)))
const pagedKeys = computed(() => filteredKeys.value.slice((page.value - 1) * pageSize, page.value * pageSize))
const number = (value: number) => new Intl.NumberFormat(formatLocale()).format(value)
const money = (value: number) => new Intl.NumberFormat(formatLocale(), { style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: 2 }).format(value)
const distributionMoney = (value: number) => new Intl.NumberFormat(formatLocale(), { style: 'currency', currency: 'USD', minimumFractionDigits: 2, maximumFractionDigits: 6 }).format(value)
const modelDistribution = computed(() => {
  const sorted = modelStats.value
    .filter(row => Number.isFinite(row.actual_cost) && row.actual_cost > 0)
    .slice().sort((a, b) => b.actual_cost - a.actual_cost || a.model.localeCompare(b.model))
  const total = sorted.reduce((sum, row) => sum + row.actual_cost, 0)
  if (!total) return []
  const visible = sorted.length > 4 ? sorted.slice(0, 3) : sorted
  const rows = visible.map(row => ({ key: row.model, name: row.model, cost: row.actual_cost, percent: row.actual_cost / total * 100 }))
  if (sorted.length > 4) {
    const cost = sorted.slice(3).reduce((sum, row) => sum + row.actual_cost, 0)
    rows.push({ key: '\u0000other', name: t('admin.users.usageDetails.otherModels', { count: sorted.length - 3 }), cost, percent: cost / total * 100 })
  }
  return rows
})
const dateTime = (value?: string | null) => value ? formatDateTime(value) : '—'
const keyDay = (key: UserAPIKeyUsage): UserUsageMetrics => key.daily.find(day => day.date === selectedDate.value) ?? zero
const keyStatus = (key: UserAPIKeyUsage) => {
  if (key.deleted) return 'deleted'
  if (key.expires_at && Date.parse(key.expires_at) <= Date.parse(details.value?.generated_at ?? '')) return 'expired'
  if (key.status === 'quota_exhausted') return 'quotaExhausted'
  return key.status === 'active' ? 'active' : key.status === 'expired' ? 'expired' : 'disabled'
}
const tokenBreakdown = (usage: UserUsageMetrics) => t('admin.users.usageDetails.tokenBreakdown', {
  input: number(usage.input_tokens), output: number(usage.output_tokens),
  creation: number(usage.cache_creation_tokens), read: number(usage.cache_read_tokens)
})
const sourceTitle = (source: 'subscription' | 'key') => {
  const usage = sourceDistribution.value[source]
  return `${number(usage.total_tokens)} Token · ${money(usage.actual_cost)} · ${t('admin.users.usageDetails.quotaTooltip', { quota: money(displayUser.value?.balance ?? 0) })}`
}
function changeWeek(delta: number) {
  const next = weekOffset.value + delta
  if (next < 0 || (delta > 0 && details.value && !details.value.has_earlier)) return
  weekOffset.value = next
  selectedDate.value = ''
  page.value = 1
}

async function loadDetails() {
  controller?.abort()
  modelCache.clear()
  modelController?.abort()
  ++modelRequestVersion
  const version = ++requestVersion
  if (!props.show || !props.user) {
    details.value = null
    loading.value = false
    return
  }
  const userID = props.user.id
  controller = new AbortController()
  loading.value = true
  error.value = false
  try {
    const result = await adminAPI.users.getUserUsageDetails(userID, {
      timezone: DASHBOARD_TIMEZONE,
      offsetDays: weekOffset.value * 7,
      signal: controller.signal
    })
    if (version !== requestVersion) return
    details.value = result
    if (!result.daily.some(day => day.date === selectedDate.value)) selectedDate.value = result.end_date
    ++detailsGeneration.value
    page.value = Math.min(page.value, pageCount.value)
  } catch {
    if (version !== requestVersion) return
    details.value = null
    error.value = true
  } finally {
    if (version === requestVersion) loading.value = false
  }
}

async function loadModels(force = false) {
  modelController?.abort()
  const version = ++modelRequestVersion
  modelStats.value = []
  modelsError.value = false
  modelsLoading.value = false
  const usage = details.value
  const userID = props.user?.id
  if (!props.show || !usage || usage.user.id !== userID || !selectedDate.value) return
  const cacheKey = `${userID}:${usage.timezone}:${selectedDate.value}`
  const cached = modelCache.get(cacheKey)
  if (!force && cached) { modelStats.value = cached; return }
  modelController = new AbortController()
  const signal = modelController.signal
  modelsLoading.value = true
  try {
    const result = await adminAPI.dashboard.getModelStats({
      user_id: userID, start_date: selectedDate.value, end_date: selectedDate.value,
      timezone: usage.timezone, model_source: 'requested'
    }, { signal })
    if (signal.aborted || version !== modelRequestVersion) return
    modelCache.set(cacheKey, result.models)
    modelStats.value = result.models
  } catch {
    if (!signal.aborted && version === modelRequestVersion) modelsError.value = true
  } finally {
    if (version === modelRequestVersion) modelsLoading.value = false
  }
}

watch(() => [props.show, props.user?.id, selectedDate.value, detailsGeneration.value] as const, () => { void loadModels() })

watch(() => props.user?.id, () => {
  weekOffset.value = 0
})

watch(() => [props.show, props.user?.id, weekOffset.value] as const, () => {
  details.value = null
  selectedDate.value = ''
  search.value = ''
  page.value = 1
  void loadDetails()
}, { immediate: true })
onBeforeUnmount(() => { ++requestVersion; controller?.abort(); ++modelRequestVersion; modelController?.abort() })
</script>

<style scoped>
.sw-user-usage-overview { display: grid; grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr); gap: 20px; }
.sw-source-mini { min-width: 170px; max-width: 300px; align-self: center; }
.sw-source-mini-title { display: block; margin-bottom: 6px; color: var(--sw-muted); font-size: 10px; }
.sw-source-mini-bars { display: flex; height: 7px; overflow: hidden; border-radius: 99px; background: var(--sw-line); }
.sw-source-mini-bars i { display: block; min-width: 0; }
.sw-source-mini-bars i:first-child { background: #8b5cf6; }
.sw-source-mini-bars i:last-child { background: #0ea5a5; }
.sw-source-mini-legend { display: flex; flex-wrap: wrap; gap: 5px 10px; margin-top: 5px; color: var(--sw-muted); font-size: 9px; }
.sw-source-mini-legend span { cursor: help; }
.sw-source-mini-legend i { display: inline-block; height: 5px; width: 5px; margin-right: 4px; border-radius: 50%; background: #0ea5a5; }
.sw-source-mini-legend i.subscription { background: #8b5cf6; }
.sw-day-pager { display: flex; align-items: center; gap: 6px; }
.sw-day-pager .sw-day-strip { flex: 1; min-width: 0; }
.sw-day-nav { display: inline-flex; height: 28px; width: 24px; align-items: center; justify-content: center; border: 1px solid var(--sw-line); border-radius: 8px; color: var(--sw-muted); font-size: 20px; }
.sw-day-nav:hover:not(:disabled) { color: var(--sw-blue); border-color: var(--sw-blue); background: var(--sw-soft); }
.sw-day-nav:disabled { opacity: .35; cursor: not-allowed; }
.sw-user-model-consumption { min-width: 0; border-left: 1px solid var(--sw-line); padding-left: 20px; }
.sw-user-model-consumption .sw-section-head { gap: 8px; margin-bottom: 12px; }
.sw-user-model-consumption .sw-section-head h3 { font-size: 12px; }
.sw-user-model-consumption .sw-section-meta { margin: 0; white-space: nowrap; font-size: 9px; }
.sw-user-model-list { display: flex; flex-direction: column; gap: 7px; }
.sw-user-model-label { display: flex; align-items: center; gap: 8px; font-size: 10px; line-height: 15px; }
.sw-user-model-name { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.sw-user-model-name i { display: inline-block; width: 6px; height: 6px; margin-right: 6px; border-radius: 50%; }
.sw-user-model-cost { flex-shrink: 0; font-variant-numeric: tabular-nums; }
.sw-user-model-cost small { display: inline-block; min-width: 38px; margin-left: 7px; text-align: right; font-size: 9px; color: var(--sw-muted); }
.sw-user-model-track { height: 3px; margin-top: 3px; overflow: hidden; border-radius: 3px; background: var(--sw-line); }
.sw-user-model-track i { display: block; height: 100%; border-radius: inherit; }
.sw-model-empty { display: flex; align-items: center; justify-content: space-between; gap: 8px; min-height: 90px; font-size: 11px; color: var(--sw-muted); }
@media (max-width: 639px) {
  .sw-user-usage-overview { grid-template-columns: minmax(0, 1fr); gap: 12px; }
  .sw-user-model-consumption { border-left: 0; border-top: 1px solid var(--sw-line); padding: 12px 0 0; }
  .sw-user-model-list { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: 14px; }
  .sw-user-model-label { flex-wrap: wrap; gap: 0; }
  .sw-user-model-name { flex-basis: 100%; }
  .sw-user-model-cost { font-size: 9px; }
  .sw-model-empty { min-height: 24px; }
  .sw-source-mini { display: none; }
}
</style>
