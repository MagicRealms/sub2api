<template>
  <AppLayout>
    <div class="market-theme market-view">
      <section class="surface market-hero" :aria-label="t('channelMonitorV2.summaryAria')">
        <div class="heading">
          <h1>
            <span class="heading-icon"><Icon name="chartBar" size="lg" /></span
            >{{ t('channelMonitorV2.market.title') }}
          </h1>
          <div class="fresh" role="status">
            <i :class="{ stale: !snapshot || failed }" />
            <span v-if="refreshing">{{ t('channelMonitorV2.updating') }}</span>
            <span v-else-if="snapshot?.coverage.data_through">{{
              t('channelMonitorV2.updatedTo', { time: formatTime(snapshot.coverage.data_through) })
            }}</span>
            <span v-else>{{ t('channelMonitorV2.cards.noTraffic') }}</span>
          </div>
          <span
            v-if="snapshot && !snapshot.coverage.coverage_complete && !bootstrapActive"
            class="badge badge-warning"
            >{{ t('channelMonitorV2.partialCoverage') }}</span
          >
        </div>
        <div
          v-if="snapshot"
          :title="
            locale.startsWith('zh')
              ? '当前时间、平台及分组的整体数据，筛选品牌或模型仅影响下方列表'
              : 'Overview for the selected time, platforms and groups. Brand and model filter the list only.'
          "
          class="summary"
          :class="{ expanded: showThroughput }"
        >
          <section
            v-for="stat in statistics"
            :key="stat.label"
            class="kpi"
            :data-state="stat.state"
            :title="stat.title"
          >
            <span><Icon :name="stat.icon" size="sm" />{{ stat.label }}</span>
            <strong>{{ stat.value }}</strong>
            <small>{{ stat.caption }}</small>
          </section>
        </div>
        <div v-else class="summary" :class="{ expanded: showThroughput }" aria-hidden="true">
          <div v-for="n in showThroughput ? 5 : 3" :key="n" class="kpi animate-pulse" />
        </div>
      </section>
      <div v-if="bootstrapActive" role="status" class="surface flex items-center gap-3 p-3 text-xs">
        <LoadingSpinner size="sm" />{{ t('channelMonitorV2.bootstrap.title') }}
        <progress
          class="flex-1"
          :value="bootstrapPercent"
          max="100"
          :aria-label="t('channelMonitorV2.bootstrap.working')"
        />
        {{ t('channelMonitorV2.bootstrap.progress', { percent: bootstrapPercent }) }}
      </div>

      <section class="surface selector">
        <MarketPicker :key="pickerKey" v-model="filter.models" :options="modelNames">
          <template #controls>
            <div class="market-segments ranges" role="group" :aria-label="t('channelMonitorV2.timeRange')">
              <button
                v-for="option in ranges"
                :key="option.value"
                type="button"
                :class="{ 'tab-active': filter.range === option.value }"
                :aria-pressed="filter.range === option.value"
                @click="setRange(option.value)"
              >
                {{ option.label }}
              </button>
            </div>
            <div class="actions">
              <button
                type="button"
                :aria-expanded="advanced"
                class="action"
                :class="{ on: advanced || filter.platforms.length || filter.groupIds.length }"
                @click="advanced = !advanced"
              >
                <Icon name="cog" size="xs" />{{ t('channelMonitorV2.market.advanced') }}
                <span v-if="filter.platforms.length || filter.groupIds.length"
                  >({{ filter.platforms.length + filter.groupIds.length }})</span
                >
              </button>
              <button type="button" class="action" @click="clearDimensions">
                <Icon name="sync" size="xs" />{{ t('channelMonitorV2.clearFilters') }}
              </button>
              <button
                type="button"
                class="action refresh"
                :title="t('common.refresh')"
                :aria-label="t('common.refresh')"
                :disabled="refreshing"
                @click="reload()"
              >
                <Icon name="refresh" size="sm" :class="{ 'animate-spin': refreshing }" />
              </button>
            </div>
          </template>
          <template #advanced>
            <div v-if="advanced" class="advanced">
              <FilterMultiSelect
                v-model="filter.platforms"
                compact
                :label="t('channelMonitorV2.filters.platform')"
                :all-label="t('channelMonitorV2.filters.allPlatforms')"
                :options="platformOptions"
              />
              <FilterMultiSelect
                v-model="selectedGroupIds"
                compact
                :label="t('channelMonitorV2.filters.group')"
                :all-label="t('channelMonitorV2.filters.allGroups')"
                :options="groupOptions"
              />
              <FilterMultiSelect
                v-model="filter.models"
                compact
                :label="t('channelMonitorV2.filters.model')"
                :all-label="t('channelMonitorV2.filters.allModels')"
                :options="modelOptions"
              />
              <div class="market-segments" role="group" :aria-label="t('channelMonitorV2.healthMode.label')">
                <button
                  v-for="option in healthModeOptions"
                  :key="option.value"
                  type="button"
                  :aria-pressed="healthMode === option.value"
                  @click="healthMode = option.value"
                >
                  {{ option.label }}
                </button>
              </div>
            </div>
          </template>
        </MarketPicker>
      </section>
      <div v-if="failed" class="surface flex items-center gap-3 p-4 text-sm" role="alert">
        <Icon name="exclamationTriangle" size="sm" class="text-amber-500" />
        {{ t('channelMonitorV2.loadFailed') }}
        <button class="action" type="button" @click="reload()">
          {{ t('channelMonitorV2.market.retry') }}
        </button>
      </div>
      <section class="surface results" :aria-busy="refreshing">
        <div class="results-head">
          <div class="views" role="group" :aria-label="t('channelMonitorV2.tabs.aria')">
            <button
              v-for="key in views"
              :key="key"
              type="button"
              :aria-pressed="view === key"
              @click="view = key"
            >
              {{ t('channelMonitorV2.market.' + key) }}
            </button>
          </div>
          <span v-if="cards && view === 'models'" class="muted scope">{{ scopeLabel }}</span>
          <div v-if="view === 'models'" class="tools">
            <label class="field search">
              <Icon name="search" size="sm" />
              <input
                v-model="search"
                type="search"
                :aria-label="t('channelMonitorV2.market.search')"
                :placeholder="t('channelMonitorV2.market.search')"
              />
            </label>
            <label class="field sort">
              <Icon name="arrowsUpDown" size="xs" />
              <select v-model="sort" :aria-label="t('channelMonitorV2.market.sort')">
                <option v-for="key in sorts" :key="key" :value="key">
                  {{ t('channelMonitorV2.market.' + key) }}
                </option>
              </select>
              <Icon name="chevronDown" size="xs" />
            </label>
          </div>
        </div>
        <div v-if="view === 'models'" class="legend muted">
          <span v-for="state in states" :key="state"
            ><i :data-state="state" />{{ t('channelMonitorV2.cards.' + state) }}</span
          >
          <span
            ><i class="probed" data-state="healthy" />{{ t('channelMonitorV2.cards.probeFallback') }}</span
          >
          <span class="ml-auto"
            >{{ t('channelMonitorV2.healthMode.' + healthMode) }} ·
            {{ t('channelMonitorV2.cards.window', { range: rangeLabel }) }}</span
          >
        </div>
        <template v-if="cards">
          <MarketList
            v-if="view === 'models'"
            :rows="rows"
            :statuses="cards.check_statuses"
            :coverage="cards.coverage"
            :range="filter.range"
            :mode="healthMode"
            :show-throughput="showThroughput"
            :admin="isAdmin"
            :platforms="filter.platforms"
            :sort="sort"
            :search="search"
            @reset="clearDimensions"
          />
          <MonitorGroupCards
            v-else-if="displayedGroups"
            class="p-4 sm:p-5"
            :cards="groupCards"
            :coverage="displayedGroups.coverage"
            :health-mode="healthMode"
            :range-label="rangeLabel"
          />
          <div v-else class="flex justify-center items-center min-h-40 muted" role="status">
            <LoadingSpinner v-if="groupPending" size="sm" />
            <span v-else>{{ t('channelMonitorV2.loadFailed') }}</span>
          </div>
        </template>
        <div v-else-if="refreshing" class="skeleton" aria-hidden="true">
          <div v-for="i in 6" :key="i" class="animate-pulse" />
        </div>
        <p v-else class="py-12 text-center text-sm text-gray-500">{{ t('channelMonitorV2.empty.title') }}</p>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import FilterMultiSelect from '@/features/channel-monitor-v2/FilterMultiSelect.vue'
import MarketList from '@/features/channel-monitor-v2/MarketList.vue'
import MarketPicker from '@/features/channel-monitor-v2/MarketPicker.vue'
import {
  marketRows,
  visibleModel,
  emptyMetric,
  emptyHealth,
  type MarketSort
} from '@/features/channel-monitor-v2/market'
import '@/features/channel-monitor-v2/market.css'
import MonitorGroupCards from '@/features/channel-monitor-v2/MonitorGroupCards.vue'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'
import { isChannelMonitorThroughputHidden } from '@/utils/featureFlags'
import * as api from '@/api/channelMonitorV2'
import type {
  HealthState,
  MonitorDimensions,
  MonitorFilter,
  MonitorGroupCard,
  MonitorGroupCardsResponse,
  MonitorRange,
  MonitorSnapshot
} from '@/api/channelMonitorV2'
import {
  formatLatencyKpiSecondary,
  formatLatencyPrivacy,
  formatMonitorMs,
  formatMonitorPercent,
  formatMonitorThroughput,
  formatMonitorTokensPerSecond,
  tokensPerSecondFromTpm,
  ttftDisplayState
} from '@/features/channel-monitor-v2/monitorFormat'

type HealthMode = 'overall' | 'success' | 'ttft' | 'cache'

const route = useRoute()
const router = useRouter()
const authStore = useAuthStore()
const appStore = useAppStore()
const { t, locale } = useI18n()
const isAdmin = computed(() => authStore.isAdmin)
const views = ['models', 'groups'] as const
const view = ref<(typeof views)[number]>(route.query.view === 'groups' ? 'groups' : 'models')
const sorts: MarketSort[] = ['success', 'ttft', 'cache', 'name']
const sort = ref<MarketSort>(sorts.find((s) => s === route.query.sort) || 'success')
const search = ref('')
const advanced = ref(false)
const pickerKey = ref(0)
const failed = ref(false)
const states = ['healthy', 'warning', 'critical', 'unknown']
/** Admins always see RPM/TPM; users honor the hide-throughput system setting. */
const showThroughput = computed(() => isAdmin.value || !isChannelMonitorThroughputHidden())
const ranges = computed(() => [
  { value: '90m' as MonitorRange, label: t('channelMonitorV2.ranges.90m') },
  { value: '24h' as MonitorRange, label: t('channelMonitorV2.ranges.24h') },
  { value: '7d' as MonitorRange, label: t('channelMonitorV2.ranges.7d') },
  { value: '30d' as MonitorRange, label: t('channelMonitorV2.ranges.30d') }
])
const healthModeOptions = computed(() => [
  { value: 'overall' as HealthMode, label: t('channelMonitorV2.healthMode.overall') },
  { value: 'success' as HealthMode, label: t('channelMonitorV2.healthMode.success') },
  { value: 'ttft' as HealthMode, label: t('channelMonitorV2.healthMode.ttft') },
  { value: 'cache' as HealthMode, label: t('channelMonitorV2.healthMode.cache') }
])

const filter = ref<MonitorFilter>({
  range: parseRange(route.query.range),
  platforms: csv(route.query.platform),
  groupIds: csv(route.query.group).map(Number).filter(Boolean),
  models: csv(route.query.model).filter(visibleModel)
})
const healthMode = ref<HealthMode>(parseHealthMode(route.query.health_mode))
// Overview and model rows share a base scope. Brand/model clicks only project
// this scoped dataset. Do not drop the mounted table or restart its poll timer.
const baseFilter = computed<MonitorFilter>(() => ({
  range: filter.value.range,
  platforms: [...filter.value.platforms],
  groupIds: [...filter.value.groupIds],
  models: []
}))
const requestKey = computed(() => JSON.stringify([baseFilter.value, isAdmin.value, authStore.user?.id]))
const catalogKey = computed(() => JSON.stringify([filter.value.range, isAdmin.value, authStore.user?.id]))
const catalog = shallowRef<{ key: string; data: MonitorDimensions } | null>(null)
const result = shallowRef<{
  key: string
  snapshot: MonitorSnapshot
  cards: MonitorGroupCardsResponse
} | null>(null)
const activeResult = computed(() => (result.value?.key === requestKey.value ? result.value : null))
const snapshot = computed(() => activeResult.value?.snapshot ?? null)
const cards = computed(() => activeResult.value?.cards ?? null)
const dimensions = computed<MonitorDimensions>(() =>
  catalog.value?.key === catalogKey.value ? catalog.value.data : { platforms: [], groups: [], models: [] }
)
const refreshing = ref(false)
let controller: AbortController | null = null
let sequence = 0
let autoRefreshTimer: number | null = null

const allRows = computed(() =>
  cards.value ? marketRows(cards.value).filter((row) => visibleModel(row.model)) : []
)
const selectedModels = computed(() => new Set(filter.value.models))
const rows = computed(() =>
  selectedModels.value.size
    ? allRows.value.filter((row) => selectedModels.value.has(row.model))
    : allRows.value
)

// Group rates need backend counts (intentionally unavailable to members).
// Fetch only that panel, and never mix groups from different scopes.
const groupKey = computed(() =>
  view.value === 'groups' && filter.value.models.length
    ? JSON.stringify([requestKey.value, filter.value.models])
    : ''
)
const filteredGroups = shallowRef<{ key: string; data: MonitorGroupCardsResponse } | null>(null)
const displayedGroups = computed(() =>
  !groupKey.value
    ? cards.value
    : filteredGroups.value?.key === groupKey.value
      ? filteredGroups.value.data
      : null
)
const groupPending = ref(false)
let groupRequest: AbortController | undefined
async function updateGroups() {
  groupRequest?.abort()
  const key = groupKey.value
  groupPending.value = !!key
  if (!key) return
  const request = new AbortController()
  groupRequest = request
  try {
    const data = await api.getGroupCards(
      { ...baseFilter.value, models: [...filter.value.models] },
      isAdmin.value,
      request.signal
    )
    if (!request.signal.aborted && key === groupKey.value) filteredGroups.value = { key, data }
  } catch {
    if (!request.signal.aborted && key === groupKey.value)
      appStore.showError(t('channelMonitorV2.loadFailed'))
  } finally {
    if (request === groupRequest) groupPending.value = false
  }
}
watch(groupKey, () => void updateGroups(), { immediate: true })
const scopeLabel = computed(() =>
  t('channelMonitorV2.market.scope', {
    models: new Set(rows.value.map((r) => r.model)).size,
    groups: new Set(rows.value.map((r) => r.group_id)).size
  })
)
const statistics = computed(() => {
  const current = snapshot.value
  if (!current) return []
  const { metrics, health, has_traffic: traffic } = current
  const measured = (value: string) => (traffic ? value : '—')
  return [
    {
      icon: 'checkCircle',
      label: t('channelMonitorV2.metrics.successRate'),
      value: measured(formatPercent(metrics.success_rate ?? 0)),
      state: health.error_rate,
      title: t('channelMonitorV2.market.observed'),
      caption: traffic
        ? t('channelMonitorV2.metrics.errorRateValue', {
            value: formatPercent(1 - (metrics.success_rate ?? 0))
          })
        : t('channelMonitorV2.cards.noTraffic')
    },
    {
      icon: 'clock',
      label: t('channelMonitorV2.metrics.ttftP50'),
      value: formatMs(metrics.ttft.p50_ms),
      state: ttftCellState(health.ttft, metrics.ttft),
      title: latencyDetail(metrics.ttft),
      caption: latencyKpiSecondary(metrics.ttft)
    },
    {
      icon: 'database',
      label: t('channelMonitorV2.metrics.cacheRate'),
      value: current.has_cache_samples ? formatPercent(metrics.cache_rate) : '—',
      state: health.cache,
      caption: t('channelMonitorV2.metrics.cacheDetail'),
      title: ''
    },
    ...(showThroughput.value
      ? ([
          {
            icon: 'bolt',
            label: t('channelMonitorV2.market.perSecond'),
            value: measured(formatTps(metrics.tpm)),
            state: 'unknown',
            caption: t('channelMonitorV2.metrics.tpsDetail'),
            title: exactTps(metrics.tpm)
          },
          {
            icon: 'trendingUp',
            label: 'RPM',
            value: measured(formatRate(metrics.rpm)),
            state: 'unknown',
            caption: t('channelMonitorV2.metrics.rpmDetail'),
            title: exactRate(metrics.rpm)
          }
        ] as const)
      : [])
  ] as const
})

// Full platform catalog (never pruned). Groups/models cascade by selected platforms
// so choosing a platform narrows the other pickers without collapsing platforms.
const platformOptions = computed(() =>
  (dimensions.value.platforms || []).map((item) => ({
    value: item.value,
    label: item.label
  }))
)
const selectedPlatforms = computed(() => new Set(filter.value.platforms))
const groupOptions = computed(() =>
  (dimensions.value.groups || [])
    .filter(
      (item) =>
        selectedPlatforms.value.size === 0 || !item.platform || selectedPlatforms.value.has(item.platform)
    )
    .map((item) => ({
      value: String(item.id),
      label: item.platform ? `${item.platform} / ${item.name || `#${item.id}`}` : item.name || `#${item.id}`
    }))
)
const modelNames = computed(() => [
  ...new Set(
    dimensions.value.models
      .filter((item) => visibleModel(item.value))
      .filter(
        (item) =>
          !selectedPlatforms.value.size || !item.platform || selectedPlatforms.value.has(item.platform)
      )
      .map((item) => item.value)
  )
])
const modelOptions = computed(() => modelNames.value.map((value) => ({ value, label: value })))
const selectedGroupIds = computed({
  get: () => filter.value.groupIds.map(String),
  set: (value: string[]) => {
    filter.value.groupIds = value.map(Number).filter((id) => Number.isInteger(id) && id > 0)
  }
})
// Soft-prune group/model selections that fall outside the platform cascade.
// Do NOT wipe when options are temporarily empty (loading); only drop invalid ids.
watch(
  [groupOptions, modelOptions],
  () => {
    if (groupOptions.value.length > 0) {
      const allowed = new Set(groupOptions.value.map((item) => item.value))
      const next = filter.value.groupIds.filter((id) => allowed.has(String(id)))
      if (next.length !== filter.value.groupIds.length) {
        filter.value.groupIds = next
      }
    }
    if (modelOptions.value.length > 0) {
      const allowed = new Set(modelOptions.value.map((item) => item.value))
      const next = filter.value.models.filter((model) => allowed.has(model))
      if (next.length !== filter.value.models.length) {
        filter.value.models = next
      }
    }
  },
  { flush: 'post' }
)
/** First-upgrade backfill toward 90m/24h/7d/30d; banner hides when backend omits bootstrap. */
const bootstrapActive = computed(() => Boolean(snapshot.value?.coverage?.bootstrap?.active))
const bootstrapPercent = computed(() => {
  const raw = snapshot.value?.coverage?.bootstrap?.progress_percent
  if (typeof raw !== 'number' || Number.isNaN(raw)) return 0
  return Math.min(100, Math.max(0, Math.round(raw)))
})
const rangeLabel = computed(() => t(`channelMonitorV2.ranges.${filter.value.range}`))
const groupCards = computed<MonitorGroupCard[]>(() => {
  const history = displayedGroups.value?.probe_history_by_group || {}
  const rows = (displayedGroups.value?.items || []).map((row) => ({
    ...row,
    probe_history:
      row.group_id != null ? history[String(row.group_id)] || row.probe_history : row.probe_history
  }))
  const present = new Set(rows.map((row) => row.group_id))
  // The scoped catalog also includes configured groups with no sampled platform.
  // Show them explicitly as empty instead of silently omitting the group.
  for (const group of dimensions.value.groups) {
    if (
      present.has(group.id) ||
      (filter.value.groupIds.length && !filter.value.groupIds.includes(group.id)) ||
      (filter.value.platforms.length && !filter.value.platforms.includes(group.platform || ''))
    )
      continue
    rows.push({
      platform: group.platform || '',
      group_id: group.id,
      group_name: group.name,
      group_success_rate: null,
      has_traffic: false,
      has_cache_samples: false,
      buckets: [],
      probe_history: history[String(group.id)],
      metrics: emptyMetric(),
      health: emptyHealth()
    })
  }
  return rows.sort(
    (a, b) => Number(b.has_traffic) - Number(a.has_traffic) || (a.group_id || 0) - (b.group_id || 0)
  )
})

function csv(value: unknown) {
  return typeof value === 'string' ? value.split(',').filter(Boolean) : []
}
function parseRange(value: unknown): MonitorRange {
  return ['90m', '24h', '7d', '30d'].includes(String(value)) ? (value as MonitorRange) : '7d'
}
function parseHealthMode(value: unknown): HealthMode {
  const allowed: HealthMode[] = ['overall', 'success', 'ttft', 'cache']
  return allowed.includes(value as HealthMode) ? (value as HealthMode) : 'overall'
}
function syncQuery() {
  void router.replace({
    query: {
      range: filter.value.range,
      platform: filter.value.platforms.join(',') || undefined,
      group: filter.value.groupIds.join(',') || undefined,
      model: filter.value.models.join(',') || undefined,
      health_mode: healthMode.value,
      view: view.value === 'groups' ? view.value : undefined,
      sort: sort.value === 'success' ? undefined : sort.value
    }
  })
}
async function reload(refreshCatalog = true) {
  controller?.abort()
  const request = new AbortController()
  controller = request
  const id = ++sequence
  const key = requestKey.value
  const dimensionsKey = catalogKey.value
  const selected = baseFilter.value
  if (refreshCatalog && groupKey.value && !groupPending.value) void updateGroups()
  const admin = isAdmin.value
  const isCurrent = () => id === sequence && key === requestKey.value && !request.signal.aborted
  failed.value = false
  refreshing.value = true
  try {
    const rangeOnly = { range: selected.range, platforms: [], groupIds: [], models: [] }
    const [nextSnapshot, nextCards, nextCatalog] = await Promise.all([
      api.getSnapshot(selected, admin, request.signal),
      api.getGroupCards(selected, admin, request.signal),
      refreshCatalog || catalog.value?.key !== dimensionsKey
        ? api.getDimensions(rangeOnly, admin, request.signal)
        : null
    ])
    if (!isCurrent()) return
    if (nextCatalog) catalog.value = { key: dimensionsKey, data: nextCatalog }
    result.value = { key, snapshot: nextSnapshot, cards: nextCards }
  } catch (error) {
    if (isCurrent() && (error as { name?: string }).name !== 'CanceledError') {
      failed.value = true
      appStore.showError(extractApiErrorMessage(error, t('channelMonitorV2.loadFailed')))
    }
  } finally {
    if (isCurrent()) {
      refreshing.value = false
      scheduleAutoRefresh()
    }
  }
}
function setRange(value: MonitorRange) {
  filter.value.range = value
}
function clearDimensions() {
  search.value = ''
  pickerKey.value++
  sort.value = 'success'
  healthMode.value = 'overall'
  filter.value = {
    ...filter.value,
    platforms: [],
    groupIds: [],
    models: []
  }
}
function scheduleAutoRefresh() {
  if (autoRefreshTimer) {
    window.clearInterval(autoRefreshTimer)
    autoRefreshTimer = null
  }
  // Poll faster while first-upgrade bootstrap is filling 90m→30d so the progress bar moves.
  const seconds = bootstrapActive.value ? 10 : snapshot.value?.config?.refresh_interval_seconds || 300
  autoRefreshTimer = window.setInterval(
    () => {
      if (!refreshing.value) {
        void reload()
      }
    },
    Math.max(bootstrapActive.value ? 10 : 60, seconds) * 1000
  )
}
function formatRate(value: number) {
  return formatMonitorThroughput(value)
}
function exactRate(value: number) {
  return Intl.NumberFormat(locale.value || undefined, { maximumFractionDigits: 2 }).format(value || 0)
}
function formatTps(tpm: number | null | undefined) {
  return formatMonitorTokensPerSecond(tpm)
}
function exactTps(tpm: number | null | undefined) {
  return Intl.NumberFormat(locale.value || undefined, { maximumFractionDigits: 3 }).format(
    tokensPerSecondFromTpm(tpm)
  )
}
function formatPercent(value: number) {
  return formatMonitorPercent(value)
}
function formatMs(value: number | null) {
  return value != null ? formatMonitorMs(value) : '—'
}
function ttftCellState(
  state: HealthState | undefined,
  metric: { p50_ms: number | null; sample_count?: number }
) {
  return ttftDisplayState(state, metric)
}
function latencyDetail(metric: {
  p50_ms: number | null
  p90_ms?: number | null
  p95_ms: number | null
  avg_ms?: number | null
}) {
  return formatLatencyPrivacy(metric.p50_ms, metric.p90_ms, metric.avg_ms, metric.p95_ms)
}
/** KPI secondary: AVG · P90 under the P50 primary value. */
function latencyKpiSecondary(metric: {
  p90_ms?: number | null
  p95_ms: number | null
  avg_ms?: number | null
}) {
  return formatLatencyKpiSecondary(metric.avg_ms, metric.p90_ms, metric.p95_ms)
}
function formatTime(value: string) {
  return new Intl.DateTimeFormat(locale.value || undefined, {
    timeZone: 'Asia/Shanghai',
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  }).format(new Date(value))
}
watch(requestKey, () => {
  syncQuery()
  void reload(false)
})
watch([healthMode, view, sort, () => filter.value.models], syncQuery)
onMounted(() => void reload())
onBeforeUnmount(() => {
  controller?.abort()
  groupRequest?.abort()
  if (autoRefreshTimer) window.clearInterval(autoRefreshTimer)
})
</script>
