<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsAccountStatsResponse, type OpsGroupStatsResponse, type OpsGroupStatsItem, type OpsUsageMetrics as Measurements } from '@/api/admin/ops'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatDateTime } from '@/utils/format'
import OpsUsageMetrics from './OpsUsageMetrics.vue'
import OpsAccountRequests from './OpsAccountRequests.vue'
import OpsAccountBrandIcon from './OpsAccountBrandIcon.vue'

const props = defineProps<{
  byGroup?: boolean
  platform: string
  groupId: number | null
  timeRange: string
  customStartTime?: string | null
  customEndTime?: string | null
}>()
const { t } = useI18n()
const label = (key: string) => t('admin.ops.accountStats.' + key)
const scopeLabels = computed(() => props.byGroup ? 'admin.ops.groupStats.' : 'admin.ops.accountStats.')
const scopeLabel = (key: string) => t(scopeLabels.value + key)
const ranges = computed(() => {
  const values = ['5m', '30m', '1h', '6h', '24h', '7d', '30d']
  if (props.customStartTime && props.customEndTime) values.unshift('custom')
  return values.map(value => ({ value, label: t('admin.ops.timeRange.' + value) }))
})
const range = ref('1h')
watch(() => [props.timeRange, props.customStartTime, props.customEndTime], () => {
  range.value = ranges.value.some(option => option.value === props.timeRange) ? props.timeRange : '1h'
}, { immediate: true })

const result = ref<OpsAccountStatsResponse | OpsGroupStatsResponse>()
const loading = ref(false)
const failed = ref(false)
const reload = ref(0)
const showHint = ref(false)
const search = ref('')
const page = ref(1)
const pageSize = 20
const expanded = ref<number | null>(null)
const viewport = ref<HTMLElement>()
async function toggleRow(id: number, event: MouseEvent) {
  expanded.value = expanded.value === id ? null : id
  const container = viewport.value
  const row = (event.currentTarget as HTMLElement).closest('tr')
  if (!container || !row || expanded.value == null) return
  await nextTick()
  // Keep the selected row and the first detail visible at the bottom of a page.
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
    const load = props.byGroup ? opsAPI.getGroupStats : opsAPI.getAccountStats
    const data = await load(filters, { signal: controller.signal })
    if (controller.signal.aborted) return
    result.value = data
    page.value = Math.min(page.value, pageCount.value)
  } catch {
    if (!controller.signal.aborted) failed.value = true
  } finally {
    if (!controller.signal.aborted) loading.value = false
  }
}, { immediate: true })

type StatRow = Measurements & {
  id: number
  name: string
  platform: string
  deleted: boolean
  models?: OpsGroupStatsItem['models']
  fallback_account_count?: number
}
const matching = computed(() => {
  const q = search.value.toLowerCase().trim()
  return (result.value?.items ?? []).map<StatRow>(row =>
    'group_id' in row
      ? { ...row, id: row.group_id, name: row.group_name || t('admin.ops.groupStats.ungrouped') }
      : { ...row, id: row.account_id, name: row.account_name }
  ).filter(row => !q || row.name.toLowerCase().includes(q) || ('#' + row.id).includes(q)
    || row.models?.some(item => item.model.toLowerCase().includes(q)))
})
const active = computed(() => matching.value.filter(row => row.request_count > 0).length)
const pageCount = computed(() => Math.max(1, Math.ceil(matching.value.length / pageSize)))
function compareMetric(a: Measurements, b: Measurements) {
  const left = a[order.value]
  const right = b[order.value]
  if (left == null || right == null) return Number(left == null) - Number(right == null)
  return ascending.value ? left - right : right - left
}
function sortedModels(models: OpsGroupStatsItem['models']) {
  return [...models].sort(compareMetric)
}
const rows = computed(() => {
  const offset = (page.value - 1) * pageSize
  return [...matching.value].sort((a, b) => compareMetric(a, b) || a.id - b.id).slice(offset, offset + pageSize)
})
watch([search, order, ascending], () => { page.value = 1 })
watch([search, order, ascending, page], () => { expanded.value = null })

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
        :placeholder="scopeLabel('search')" :aria-label="scopeLabel('search')" />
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
    <p v-else-if="failed" role="alert" class="py-6 text-center text-red-500">{{ scopeLabel('error') }}</p>
    <template v-else-if="result">
      <div class="flex flex-wrap items-center justify-between gap-2 text-gray-500 dark:text-gray-400">
        <div class="flex flex-wrap items-center gap-x-2 gap-y-1">
          <span class="inline-flex items-center gap-1.5 font-medium text-gray-700 dark:text-gray-200">
            <span class="h-1.5 w-1.5 rounded-full bg-emerald-500" aria-hidden="true" />
            {{ t(scopeLabels + 'active', { active, total: matching.length }) }}
          </span>
          <span>· {{ scopeLabel('expand') }}</span>
        </div>
        <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
          <span class="tabular-nums">{{ formatDateTime(result.start_time) }} – {{ formatDateTime(result.end_time) }}</span>
          <button type="button" class="text-primary-700 dark:text-primary-300" :aria-expanded="showHint" @click="showHint = !showHint">
            {{ label('metrics') }}
            <Icon :name="showHint ? 'chevronUp' : 'chevronDown'" size="xs" class="inline" />
          </button>
        </div>
      </div>
      <p v-if="showHint" class="rounded-lg bg-gray-50 px-3 py-2 leading-5 dark:bg-dark-700">{{ scopeLabel('hint') }} {{ label('calculations') }}</p>
      <p v-if="!rows.length" class="py-8 text-center">{{ scopeLabel('empty') }}</p>
      <template v-else>
        <div ref="viewport" class="max-h-[54vh] overflow-auto rounded-xl border border-gray-200 dark:border-dark-700">
          <table class="block w-full text-left tabular-nums lg:[display:table] lg:table-fixed lg:text-[13px]">
            <thead class="sticky top-0 z-10 hidden bg-gray-50 text-gray-600 lg:table-header-group [&_th]:font-medium dark:bg-dark-800 dark:text-gray-300">
              <tr>
                <th class="w-[21%] px-3 py-3">{{ byGroup ? scopeLabel('group') : label('account') }}</th>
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
              <template v-for="row in rows" :key="row.id">
                <tr class="grid grid-cols-2 gap-3 border-t border-gray-100 p-3 transition-colors sm:grid-cols-3 lg:table-row dark:border-dark-700"
                  :class="expanded === row.id ? 'bg-primary-50/60 dark:bg-primary-900/20' : 'bg-white hover:bg-gray-50 dark:bg-dark-800 dark:hover:bg-dark-700/50'"
                  :data-testid="(byGroup ? 'group-stat-' : 'account-stat-') + row.id">
                  <th scope="row" class="col-span-full text-left font-normal lg:px-3 lg:py-4">
                    <button type="button" class="flex w-full items-center gap-2 text-left hover:text-primary-600"
                      :aria-expanded="expanded === row.id"
                      @click="toggleRow(row.id, $event)">
                      <Icon :name="expanded === row.id ? 'chevronDown' : 'chevronRight'" size="sm" class="shrink-0" />
                      <OpsAccountBrandIcon :platform="row.platform" />
                      <span class="min-w-0">
                        <span class="block break-words text-sm font-semibold text-gray-950 dark:text-white [overflow-wrap:anywhere]">{{ row.name }}</span>
                        <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400"><span v-if="row.id">#{{ row.id }} · {{ row.platform }}</span>
                          <span v-if="row.fallback_account_count" class="ml-1 text-amber-700 dark:text-amber-400">{{ t('admin.ops.groupStats.fallback', { count: row.fallback_account_count }) }}</span>
                          <span v-if="row.deleted"> · {{ label('deleted') }}</span>
                        </span>
                      </span>
                    </button>
                  </th>
                  <OpsUsageMetrics :row="row" />
                </tr>
                <template v-if="expanded === row.id && row.models?.length">
                  <tr v-for="item in sortedModels(row.models)" :key="item.model"
                    class="grid grid-cols-2 gap-3 border-t border-primary-100 bg-primary-50/30 p-3 sm:grid-cols-3 lg:table-row dark:border-dark-700 dark:bg-dark-900"
                    data-testid="group-model-stat">
                    <th scope="row" class="col-span-full text-left font-medium lg:py-3 lg:pl-7 lg:pr-2">
                      <span class="flex items-center gap-2 text-primary-700 dark:text-primary-300">
                        <Icon name="cube" size="sm" class="shrink-0" />
                        <span class="[overflow-wrap:anywhere]">{{ item.model || t('admin.ops.groupStats.unknownModel') }}</span>
                      </span>
                    </th>
                    <OpsUsageMetrics :row="item" />
                  </tr>
                </template>
                <tr v-else-if="expanded === row.id" class="block bg-gray-50 lg:table-row dark:bg-dark-900">
                  <td :colspan="headers.length + 1" class="block p-0 lg:table-cell">
                    <OpsAccountRequests v-if="!byGroup && row.request_count" :account-id="row.id" :scope="detailScope" />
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
