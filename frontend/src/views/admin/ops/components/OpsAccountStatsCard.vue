<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsAccountStatsResponse } from '@/api/admin/ops'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatDateTime } from '@/utils/format'
import { formatOpsLatency } from '../utils/opsFormatters'
import OpsAccountRequests from './OpsAccountRequests.vue'
import OpsAccountBrandIcon from './OpsAccountBrandIcon.vue'

const props = defineProps<{
  platform: string
  groupId: number | null
  timeRange: string
  customStartTime?: string | null
  customEndTime?: string | null
}>()
const { t, locale } = useI18n()
const label = (key: string) => t('admin.ops.accountStats.' + key)
const ranges = computed(() => {
  const values = ['5m', '30m', '1h', '6h', '24h', '7d', '30d']
  if (props.customStartTime && props.customEndTime) values.unshift('custom')
  return values.map(value => ({ value, label: t('admin.ops.timeRange.' + value) }))
})
const range = ref('1h')
watch(() => [props.timeRange, props.customStartTime, props.customEndTime], () => {
  range.value = ranges.value.some(option => option.value === props.timeRange) ? props.timeRange : '1h'
}, { immediate: true })

const result = ref<OpsAccountStatsResponse>()
const loading = ref(false)
const failed = ref(false)
const reload = ref(0)
const showHint = ref(false)
const search = ref('')
const page = ref(1)
const pageSize = 20
const expanded = ref<number | null>(null)
const viewport = ref<HTMLElement>()
async function toggleAccount(id: number, event: MouseEvent) {
  expanded.value = expanded.value === id ? null : id
  const container = viewport.value
  const row = (event.currentTarget as HTMLElement).closest('tr')
  if (!container || !row || expanded.value == null) return
  await nextTick()
  // Keep the selected account and the first detail visible at the bottom of a page.
  const bounds = container.getBoundingClientRect()
  const rect = row.getBoundingClientRect()
  const header = container.querySelector('thead')?.offsetHeight ?? 0
  if (rect.bottom + 130 > bounds.bottom || rect.top < bounds.top + header) {
    container.scrollTop += rect.top - bounds.top - header
  }
}
const headers = computed(() => [
  { key: 'request_count', label: t('admin.ops.openaiTokenStats.table.requestCount') },
  { key: 'total_prompt_tokens', label: label('tokens') },
  { key: 'cache_hit_rate', label: t('admin.ops.openaiTokenStats.table.cacheHitRate') },
  { key: 'avg_tokens_per_sec', label: label('tps') },
  { key: 'median_first_token_ms', label: label('median') },
  { key: 'avg_first_token_ms', label: label('mean') }
] as const)
const columns = computed(() => [
  ...headers.value,
  { key: 'total_output_tokens', label: label('output') },
  { key: 'total_cache_read_tokens', label: label('cached') },
  { key: 'p95_first_token_ms', label: label('p95') },
  { key: 'requests_with_first_token', label: label('samples') },
  { key: 'avg_duration_ms', label: label('duration') }
] as const)
type Metric = typeof columns.value[number]['key']
const order = ref<Metric>('request_count')
const ascending = ref(false)
function sortBy(key: Metric) {
  ascending.value = key === order.value && !ascending.value
  order.value = key
}

const params = computed(() => ({
  platform: props.platform || undefined,
  group_id: props.groupId ?? undefined,
  ...(range.value === 'custom' && props.customStartTime && props.customEndTime
    ? { start_time: props.customStartTime, end_time: props.customEndTime }
    : { time_range: range.value })
}))

// Search, sorting and pagination reuse the same snapshot. Closing the dialog
// or changing its scope cancels the query and invalidates any late response.
watch([params, reload], async ([filters], previous, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  if (filters !== previous?.[0]) {
    page.value = 1
    expanded.value = null
  }
  loading.value = true
  failed.value = false
  try {
    const data = await opsAPI.getAccountStats(filters, { signal: controller.signal })
    if (controller.signal.aborted) return
    result.value = data
    page.value = Math.min(page.value, pageCount.value)
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}, { immediate: true })

const matching = computed(() => {
  const q = search.value.toLowerCase().trim()
  return (result.value?.items ?? []).filter(row => !q ||
    row.account_name.toLowerCase().includes(q) || ('#' + row.account_id).includes(q))
})
const active = computed(() => matching.value.filter(row => row.request_count > 0).length)
const pageCount = computed(() => Math.max(1, Math.ceil(matching.value.length / pageSize)))
const rows = computed(() => {
  const key = order.value
  const offset = (page.value - 1) * pageSize
  return [...matching.value].sort((a, b) => {
    const left = a[key]
    const right = b[key]
    // Keep unmeasured accounts at the end even for lowest-first comparisons.
    if (left == null || right == null) return Number(left == null) - Number(right == null) || a.account_id - b.account_id
    return (ascending.value ? left - right : right - left) || a.account_id - b.account_id
  }).slice(offset, offset + pageSize)
})
watch([search, order, ascending], () => { page.value = 1 })
watch([search, order, ascending, page], () => { expanded.value = null })

const number = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 1 }))
const count = (value: number) => number.value.format(value)
// Keep drill-down anchored to the same absolute window as the aggregate.
const detailScope = computed(() => ({
  group_id: params.value.group_id,
  platform: params.value.platform,
  start_time: result.value?.start_time,
  end_time: result.value?.end_time
}))
</script>

<template>
  <section class="space-y-3 text-xs text-gray-700 dark:text-gray-200">
    <div class="flex flex-wrap items-center gap-2">
      <Select v-model="range" class="w-36" data-testid="account-stats-range" :options="ranges" />
      <input v-model="search" type="search" class="input order-last w-full sm:order-none sm:w-56"
        :placeholder="label('search')" :aria-label="label('search')" />
      <button type="button" class="btn btn-secondary btn-sm" :disabled="loading" @click="reload++">
        <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        {{ t('common.refresh') }}
      </button>
      <div class="ml-auto flex items-center gap-2 max-sm:w-full">
        <label for="account-stats-sort" class="shrink-0 text-gray-500 dark:text-gray-400">{{ label('sortBy') }}</label>
        <select id="account-stats-sort" v-model="order" class="input min-w-0 flex-1 sm:w-40 sm:flex-none">
          <option v-for="col in columns" :key="col.key" :value="col.key">
            {{ col.key === 'total_prompt_tokens' ? label('input') : col.label }}
          </option>
        </select>
        <button type="button" class="btn btn-secondary btn-sm shrink-0" @click="ascending = !ascending">
          {{ ascending ? label('ascending') : label('descending') }}
          <Icon :name="ascending ? 'arrowUp' : 'arrowDown'" size="sm" />
        </button>
      </div>
    </div>

    <p v-if="loading" role="status" class="py-8 text-center">{{ t('admin.ops.loadingText') }}</p>
    <p v-else-if="failed" role="alert" class="py-6 text-center text-red-500">{{ label('error') }}</p>
    <template v-else-if="result">
      <div class="flex flex-wrap items-center justify-between gap-2 text-gray-500 dark:text-gray-400">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span class="inline-flex items-center gap-1.5 font-medium text-gray-700 dark:text-gray-200">
            <span class="h-1.5 w-1.5 rounded-full bg-emerald-500" aria-hidden="true" />
            {{ t('admin.ops.accountStats.active', { active, total: matching.length }) }}
          </span>
          <span>· {{ label('expand') }}</span>
        </div>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span class="tabular-nums">{{ formatDateTime(result.start_time) }} – {{ formatDateTime(result.end_time) }}</span>
          <button type="button" class="text-primary-700 dark:text-primary-300" :aria-expanded="showHint" @click="showHint = !showHint">
            {{ label('metrics') }}
            <Icon :name="showHint ? 'chevronUp' : 'chevronDown'" size="xs" class="inline" />
          </button>
        </div>
      </div>
      <p v-if="showHint" class="rounded-lg bg-gray-50 px-3 py-2 leading-5 dark:bg-dark-700">{{ label('hint') }}</p>
      <p v-if="!rows.length" class="py-8 text-center">{{ label('empty') }}</p>
      <template v-else>
        <div ref="viewport" class="max-h-[54vh] overflow-auto rounded-xl border border-gray-200 dark:border-dark-700">
          <table class="block w-full text-left tabular-nums lg:[display:table] lg:table-fixed lg:text-[13px]">
            <thead class="sticky top-0 z-10 hidden bg-gray-50 text-gray-600 lg:table-header-group [&_th]:font-medium dark:bg-dark-800 dark:text-gray-300">
              <tr>
                <th class="w-[21%] px-3 py-3">{{ label('account') }}</th>
                <th v-for="col in headers" :key="col.key" class="px-2 py-3 text-left"
                  :class="{ 'w-[21%]': col.key === 'total_prompt_tokens', 'w-[15%]': col.key === 'avg_first_token_ms', 'w-[8%]': col.key === 'avg_tokens_per_sec', 'w-[11%]': col.key === 'request_count' }"
                  :aria-sort="order !== col.key ? 'none' : ascending ? 'ascending' : 'descending'">
                  <button type="button" class="inline-flex items-center gap-1 text-left hover:text-primary-600"
                    :class="{ 'text-primary-600 dark:text-primary-400': order === col.key }"
                    @click="sortBy(col.key)">
                    {{ col.label }}
                    <Icon v-if="order === col.key" :name="ascending ? 'arrowUp' : 'arrowDown'" size="sm" />
                  </button>
                </th>
              </tr>
            </thead>
            <tbody class="block lg:table-row-group">
              <template v-for="row in rows" :key="row.account_id">
                <tr class="grid grid-cols-2 gap-3 border-t border-gray-100 p-3 transition-colors sm:grid-cols-3 lg:table-row dark:border-dark-700"
                  :class="expanded === row.account_id ? 'bg-primary-50/60 dark:bg-primary-900/20' : 'bg-white hover:bg-gray-50 dark:bg-dark-800 dark:hover:bg-dark-700/50'"
                  :data-testid="'account-stat-' + row.account_id">
                  <th scope="row" class="col-span-full text-left font-normal lg:px-3 lg:py-4">
                    <button type="button" class="flex w-full items-center gap-2 text-left hover:text-primary-600"
                      :aria-expanded="expanded === row.account_id"
                      @click="toggleAccount(row.account_id, $event)">
                      <Icon :name="expanded === row.account_id ? 'chevronDown' : 'chevronRight'" size="sm" class="shrink-0" />
                      <OpsAccountBrandIcon :platform="row.platform" />
                      <span class="min-w-0">
                        <span class="block break-words text-sm font-semibold text-gray-950 dark:text-white [overflow-wrap:anywhere]">{{ row.account_name }}</span>
                        <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">#{{ row.account_id }} · {{ row.platform }}
                          <span v-if="row.deleted"> · {{ label('deleted') }}</span>
                        </span>
                      </span>
                    </button>
                  </th>
                  <td class="metric">
                    <span class="caption">{{ t('admin.ops.openaiTokenStats.table.requestCount') }}</span>
                    <strong>{{ count(row.request_count) }}</strong>
                    <span class="secondary">{{ label('samples') }} {{ count(row.requests_with_first_token) }}</span>
                  </td>
                  <td class="metric">
                    <span class="caption">{{ label('tokens') }}</span>
                    <strong>{{ count(row.total_prompt_tokens) }} / {{ count(row.total_output_tokens) }}</strong>
                    <span class="secondary">{{ label('read') }} {{ count(row.total_cache_read_tokens) }}</span>
                  </td>
                  <td class="metric">
                    <span class="caption">{{ t('admin.ops.openaiTokenStats.table.cacheHitRate') }}</span>
                    <template v-if="row.cache_hit_rate != null">
                      <strong class="!text-emerald-700 dark:!text-emerald-400">{{ row.cache_hit_rate.toFixed(1) }}%</strong>
                      <div class="mt-2 h-1 w-20 max-w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-600" aria-hidden="true">
                        <div class="h-full rounded-full bg-emerald-500" :style="{ width: row.cache_hit_rate + '%' }" />
                      </div>
                    </template>
                    <span v-else>—</span>
                  </td>
                  <td class="metric">
                    <span class="caption">{{ label('tps') }}</span>
                    <strong>{{ row.avg_tokens_per_sec?.toFixed(2) ?? '—' }}</strong>
                  </td>
                  <td class="metric">
                    <span class="caption">{{ label('median') }}</span>
                    <strong>{{ formatOpsLatency(row.median_first_token_ms) }}</strong>
                    <span class="secondary">P95 {{ formatOpsLatency(row.p95_first_token_ms) }}</span>
                  </td>
                  <td class="metric">
                    <span class="caption">{{ label('mean') }}</span>
                    <div class="border-l-[3px] border-emerald-500 pl-2 font-mono text-[13px] font-semibold text-emerald-700 dark:text-emerald-400">
                      {{ formatOpsLatency(row.avg_first_token_ms) }}
                    </div>
                    <div class="mt-1 border-l-[3px] border-emerald-500 pl-2 text-xs">
                      {{ label('duration') }} {{ formatOpsLatency(row.avg_duration_ms) }}
                    </div>
                  </td>
                </tr>
                <tr v-if="expanded === row.account_id" class="block bg-gray-50 lg:table-row dark:bg-dark-900">
                  <td :colspan="headers.length + 1" class="block p-0 lg:table-cell">
                    <OpsAccountRequests v-if="row.request_count" :account-id="row.account_id" :scope="detailScope" />
                    <p v-else class="p-4 text-center text-gray-500 dark:text-gray-400">{{ label('noRequests') }}</p>
                  </td>
                </tr>
              </template>
            </tbody>
          </table>
        </div>
        <div v-if="pageCount > 1" class="flex flex-wrap items-center justify-end gap-2">
          <button type="button" class="btn btn-secondary btn-sm" :disabled="page === 1" @click="page--">
            {{ t('admin.ops.openaiTokenStats.prevPage') }}
          </button>
          <span>{{ t('admin.ops.openaiTokenStats.pageInfo', { page, total: pageCount }) }}</span>
          <button type="button" class="btn btn-secondary btn-sm" :disabled="page === pageCount" @click="page++">
            {{ t('admin.ops.openaiTokenStats.nextPage') }}
          </button>
        </div>
      </template>
    </template>
  </section>
</template>

<style scoped>
.metric {
  @apply min-w-0 [overflow-wrap:anywhere] lg:px-2 lg:py-3;
}

.metric strong {
  @apply block font-mono text-[13px] font-semibold text-gray-950 dark:text-gray-100;
}

.caption {
  @apply mb-1 block text-gray-500 lg:hidden dark:text-gray-400;
}

.secondary {
  @apply mt-1 block text-xs text-gray-500 dark:text-gray-400;
}
</style>
