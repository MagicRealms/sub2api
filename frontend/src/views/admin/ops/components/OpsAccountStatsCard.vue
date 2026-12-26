<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsAccountStatsItem, type OpsAccountStatsResponse } from '@/api/admin/ops'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatDateTime } from '@/utils/format'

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
const search = ref('')
const page = ref(1)
const pageSize = 20
const expanded = ref<number | null>(null)
const columns = computed(() => [
  { key: 'request_count', label: t('admin.ops.openaiTokenStats.table.requestCount') },
  { key: 'cache_hit_rate', label: t('admin.ops.openaiTokenStats.table.cacheHitRate') },
  { key: 'avg_tokens_per_sec', label: label('tps') },
  { key: 'median_first_token_ms', label: label('median') },
  { key: 'avg_first_token_ms', label: label('mean') },
  { key: 'p95_first_token_ms', label: label('p95') },
  { key: 'requests_with_first_token', label: label('samples') }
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
const milliseconds = (value: number | null) => value == null ? '—' : count(value) + ' ms'
function metric(row: OpsAccountStatsItem, key: Metric) {
  const value = row[key]
  if (value == null) return '—'
  if (key === 'cache_hit_rate') return value.toFixed(1) + '%'
  if (key === 'avg_tokens_per_sec') return value.toFixed(2)
  return key.endsWith('_ms') ? milliseconds(value) : count(value)
}
function details(row: OpsAccountStatsItem) {
  return [
    [label('input'), count(row.total_prompt_tokens)],
    [label('cached'), count(row.total_cache_read_tokens)],
    [label('output'), count(row.total_output_tokens)],
    [label('duration'), milliseconds(row.avg_duration_ms)],
    [label('lastRequest'), row.last_request_at ? formatDateTime(row.last_request_at) : '—']
  ]
}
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
      <details class="w-full text-gray-500 dark:text-gray-400">
        <summary class="w-fit cursor-pointer">{{ label('metrics') }}</summary>
        <p class="mt-1 leading-5">{{ label('hint') }}</p>
      </details>
    </div>

    <p v-if="loading" role="status" class="py-8 text-center">{{ t('admin.ops.loadingText') }}</p>
    <p v-else-if="failed" role="alert" class="py-6 text-center text-red-500">{{ label('error') }}</p>
    <template v-else-if="result">
      <div class="flex flex-wrap items-center justify-between gap-2 text-gray-500 dark:text-gray-400">
        <span>{{ t('admin.ops.accountStats.active', { active, total: matching.length }) }} · {{ label('expand') }}</span>
        <span class="tabular-nums">{{ formatDateTime(result.start_time) }} – {{ formatDateTime(result.end_time) }}</span>
      </div>
      <p v-if="!rows.length" class="py-8 text-center">{{ label('empty') }}</p>
      <template v-else>
        <div class="flex items-center gap-2 lg:hidden">
          <label for="account-stats-sort">{{ label('sortBy') }}</label>
          <select id="account-stats-sort" v-model="order" class="input min-w-0 flex-1">
            <option v-for="col in columns" :key="col.key" :value="col.key">{{ col.label }}</option>
          </select>
          <button type="button" class="btn btn-secondary btn-sm" @click="ascending = !ascending">
            {{ ascending ? label('ascending') : label('descending') }}
            <Icon :name="ascending ? 'arrowUp' : 'arrowDown'" size="sm" />
          </button>
        </div>
        <div class="max-h-[52vh] overflow-auto rounded-xl border border-gray-200 dark:border-dark-700">
          <table class="block w-full text-left tabular-nums lg:table">
            <thead class="sticky top-0 z-10 hidden bg-gray-50 text-gray-600 lg:table-header-group dark:bg-dark-800 dark:text-gray-300">
              <tr>
                <th class="px-3 py-3">{{ label('account') }}</th>
                <th v-for="col in columns" :key="col.key" class="px-2 py-3 text-right"
                  :aria-sort="order !== col.key ? 'none' : ascending ? 'ascending' : 'descending'">
                  <button type="button" class="inline-flex items-center gap-1 whitespace-nowrap hover:text-primary-600"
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
                <tr class="grid grid-cols-2 gap-2 border-t border-gray-100 p-3 hover:bg-gray-50 lg:table-row dark:border-dark-700 dark:hover:bg-dark-700/50"
                  :data-testid="'account-stat-' + row.account_id">
                  <th scope="row" class="col-span-2 pb-1 text-left font-normal lg:max-w-[210px] lg:px-3 lg:py-2">
                    <button type="button" class="flex w-full items-center gap-1 text-left hover:text-primary-600"
                      :aria-expanded="expanded === row.account_id"
                      @click="expanded = expanded === row.account_id ? null : row.account_id">
                      <Icon :name="expanded === row.account_id ? 'chevronDown' : 'chevronRight'" size="sm" class="shrink-0" />
                      <span class="min-w-0">
                        <span class="block break-words font-semibold [overflow-wrap:anywhere]">{{ row.account_name }}</span>
                        <span class="text-gray-500 dark:text-gray-400">#{{ row.account_id }} · {{ row.platform }}
                          <span v-if="row.deleted"> · {{ label('deleted') }}</span>
                        </span>
                      </span>
                    </button>
                  </th>
                  <td v-for="col in columns" :key="col.key" class="lg:px-2 lg:py-2 lg:text-right">
                    <span class="block text-gray-500 lg:hidden dark:text-gray-400">{{ col.label }}</span>
                    <span class="whitespace-nowrap font-medium"
                      :class="{ 'text-primary-600 dark:text-primary-400': col.key === 'cache_hit_rate' && row.cache_hit_rate != null }">
                      {{ metric(row, col.key) }}
                    </span>
                  </td>
                </tr>
                <tr v-if="expanded === row.account_id" class="block bg-gray-50 lg:table-row dark:bg-dark-700/50">
                  <td :colspan="columns.length + 1" class="block p-3 lg:table-cell">
                    <dl class="grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5">
                      <div v-for="[name, value] in details(row)" :key="name">
                        <dt class="text-gray-500 dark:text-gray-400">{{ name }}</dt>
                        <dd class="mt-1 break-words font-medium">{{ value }}</dd>
                      </div>
                    </dl>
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
