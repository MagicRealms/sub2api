<template>
  <div class="space-y-5">
    <div class="sunworld-catalog-hero relative overflow-hidden px-5 py-6 sm:px-7">
      <div class="relative flex flex-wrap items-center justify-between gap-6">
        <div>
          <div class="sunworld-catalog-eyebrow"><span class="sunworld-catalog-eyebrow-icon"><Icon name="grid" size="sm" /></span>MODEL CATALOG</div>
          <h1 v-if="!embedded" class="mt-3 text-2xl font-semibold tracking-tight text-white sm:text-3xl">{{ t('modelPlaza.title') }}</h1>
          <p :class="!embedded ? 'mt-2' : ''" class="max-w-2xl text-sm leading-6 text-white/70">{{ t('modelPlaza.cards.intro') }}</p>
        </div>
        <div class="flex flex-wrap items-center gap-4">
          <dl v-if="response && !loading" class="sunworld-catalog-summary" data-test="plaza-summary">
            <div><dt>{{ t('modelPlaza.cards.groups') }}</dt><dd>{{ response.groups.length }}</dd></div>
            <div><dt>{{ t('modelPlaza.cards.uniqueModels') }}</dt><dd>{{ uniqueModelCount }}</dd></div>
          </dl>
          <button type="button" class="btn btn-secondary" :disabled="refreshing || loading" :aria-label="t('modelPlaza.cards.refresh')" @click="$emit('refresh')">
            <Icon name="refresh" size="sm" :class="refreshing ? 'animate-spin' : ''" />
            <span>{{ t(refreshing ? 'modelPlaza.cards.refreshing' : 'modelPlaza.cards.refresh') }}</span>
          </button>
        </div>
      </div>
    </div>

    <!-- 全局价格说明(管理员配置,Markdown) -->
    <details
      v-if="descriptionHtml"
      class="rounded-2xl border border-gray-200/70 bg-white/60 text-sm dark:border-dark-700/70 dark:bg-dark-800/40"
    >
      <summary class="cursor-pointer px-5 py-3 text-xs font-medium text-gray-600 focus-visible:outline-primary-500 dark:text-dark-300">{{ t('modelPlaza.cards.usageNotes') }}</summary>
      <div class="plaza-description border-t border-gray-100 px-5 py-4 dark:border-dark-700/60" v-html="descriptionHtml"></div>
    </details>

    <!-- 未登录提示 -->
    <p
      v-if="!isAuthenticated"
      class="flex items-center gap-1.5 text-xs text-gray-400 dark:text-dark-500"
    >
      <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
      {{ t('modelPlaza.anonymousHint') }}
    </p>
    <div v-if="refreshError && response" class="rounded-lg border border-amber-200 bg-amber-50 px-4 py-2.5 text-xs text-amber-800 dark:border-amber-500/30 dark:bg-amber-500/10 dark:text-amber-200" role="status">
      {{ t('modelPlaza.refreshFailed') }}
    </div>

    <!-- 加载/错误/空 -->
    <div v-if="loading" class="flex min-h-[240px] items-center justify-center">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
    </div>
    <div
      v-else-if="error"
      class="rounded-2xl border border-red-200 bg-red-50 px-5 py-8 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>
    <template v-else>
      <!-- 筛选区:平台 → 分组 → 倍率 -->
      <PlazaFilterBar
        :platforms="platforms"
        :groups="groupOptions"
        :rates="rates"
        :platform="selectedPlatform"
        :group-id="selectedGroupId"
        :rate="selectedRate"
        :search="searchQuery"
        :mode="selectedMode"
        @update:platform="selectedPlatform = $event"
        @update:group-id="selectedGroupId = $event"
        @update:rate="selectedRate = $event"
        @update:search="searchQuery = $event"
        @update:mode="selectedMode = $event"
      />

      <div v-if="popularModels.length" class="plaza-model-strip" data-test="plaza-model-strip">
        <div class="plaza-model-strip-head">
          <span class="plaza-model-strip-title"><Icon name="grid" size="sm" />{{ t('modelPlaza.filters.models') }}</span>
          <span class="plaza-model-strip-hint">{{ t('modelPlaza.filters.modelsHint') }}</span>
        </div>
        <div class="plaza-model-chips">
          <button
            v-for="model in popularModels"
            :key="model"
            type="button"
            class="plaza-model-chip"
            :class="{ 'is-active': searchQuery.trim().toLowerCase() === model.toLowerCase() }"
            @click="searchQuery = searchQuery.trim().toLowerCase() === model.toLowerCase() ? '' : model"
          >
            <span>{{ model }}</span>
            <small>{{ modelCounts[model] }}</small>
          </button>
        </div>
      </div>

      <p v-if="modelEntries.length" class="text-xs text-gray-500 dark:text-dark-400" data-test="plaza-result-count">
        {{ t('modelPlaza.cards.showingModels', { count: modelEntries.length }) }}
      </p>
      <div class="sw-model-kinds" role="group" :aria-label="t('modelPlaza.filters.capability')">
        <button v-for="kind in modelKinds" :key="kind.value" type="button" :class="{ 'is-active': selectedKind === kind.value }" :aria-pressed="selectedKind === kind.value" :data-kind="kind.value" @click="selectedKind = kind.value">{{ kind.label }}<span>{{ kind.count }}</span></button>
      </div>
      <div v-if="modelEntries.length > 0" class="sunworld-model-grid grid grid-cols-1 gap-4 sm:grid-cols-2 xl:grid-cols-3 2xl:grid-cols-4">
        <PlazaModelCard v-for="entry in modelEntries" :key="entry.key" :entry="entry" @open="detail = $event" />
      </div>
      <div
        v-else
        class="rounded-2xl border border-dashed border-gray-300 px-5 py-12 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-dark-400"
      >
        {{ searchActive ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}
      </div>
    </template>
    <BaseDialog :show="detailGroup !== null" :title="detail?.model.name ?? ''" width="extra-wide" :close-on-click-outside="true" @close="detail = null">
      <PlazaGroupSection v-if="detailGroup" :group="detailGroup" />
    </BaseDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PlazaFilterBar from './PlazaFilterBar.vue'
import PlazaModelCard from './PlazaModelCard.vue'
import PlazaGroupSection from './PlazaGroupSection.vue'
import { modelKind, modelRate, type PlazaModelEntry, type PlazaModelVariant } from './modelCards'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  refreshing?: boolean
  refreshError?: boolean
  /** 后台内嵌形态(AppLayout 内):隐藏页头。 */
  embedded?: boolean
}>()
defineEmits<{ refresh: [] }>()

const { t } = useI18n()
const authStore = useAuthStore()
const isAuthenticated = computed(() => authStore.isAuthenticated)

const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const selectedRate = ref<number | 'all'>('all')
const selectedMode = ref<'all' | 'token' | 'image' | 'video' | 'per_request'>('all')
const selectedKind = ref<'all' | 'chat' | 'image' | 'audio' | 'video'>('all')
const modelKinds = computed(() => (['all', 'chat', 'image', 'audio', 'video'] as const).map(value => ({
  value, label: t(`modelPlaza.kinds.${value}`),
  count: new Set(filteredGroups.value.flatMap(g => g.models.filter(m => value === 'all' || modelKind(m) === value).map(m => `${m.platform}:${m.name}`))).size,
})))
const searchQuery = ref('')
const detail = ref<PlazaModelVariant | null>(null)
const detailGroup = computed(() => {
  if (!detail.value) return null
  const group = props.response?.groups.find(g => g.id === detail.value?.group.id)
  const model = group?.models.find(m => m.name === detail.value?.model.name && m.platform === detail.value?.model.platform)
  return group && model ? { ...group, models: [model] } : null
})
const uniqueModelCount = computed(() => new Set((props.response?.groups ?? []).flatMap(g => g.models.map(m => `${m.platform}:${m.name}`))).size)
const modelCounts = computed<Record<string, number>>(() => {
  const counts: Record<string, number> = {}
  for (const group of props.response?.groups ?? []) {
    for (const model of group.models) counts[model.name] = (counts[model.name] || 0) + 1
  }
  return counts
})
const popularModels = computed(() => Object.keys(modelCounts.value).sort((a, b) => modelCounts.value[b] - modelCounts.value[a] || a.localeCompare(b, undefined, { numeric: true })).slice(0, 10))

const searchActive = computed(() => searchQuery.value.trim() !== '')

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

/** 生效倍率 = 用户专属倍率 ?? 分组默认倍率。 */
function effectiveRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? g.rate_multiplier
}

const platforms = computed(() =>
  [...new Set((props.response?.groups ?? []).flatMap(g => g.models.map(m => m.platform)).filter(Boolean))].sort()
)

const groupOptions = computed(() =>
  (props.response?.groups ?? []).map((g) => ({
    id: g.id,
    name: g.name,
    platform: g.platform,
    platforms: [...new Set(g.models.map(m => m.platform))],
    rate: effectiveRate(g)
  }))
)

/** 全量生效倍率;当前组合下不可用的项由 FilterBar 置灰而非隐藏。 */
const rates = computed(() =>
  [...new Set((props.response?.groups ?? []).map(effectiveRate))].sort((a, b) => a - b)
)

/** 数据刷新后选中的倍率可能不复存在,重置为全部。 */
watch(rates, (list) => {
  if (selectedRate.value !== 'all' && !list.includes(selectedRate.value)) {
    selectedRate.value = 'all'
  }
})
watch(() => props.response, () => {
  if (selectedGroupId.value !== 'all' && !props.response?.groups.some(g => g.id === selectedGroupId.value)) selectedGroupId.value = 'all'
  if (selectedPlatform.value !== 'all' && !platforms.value.includes(selectedPlatform.value)) selectedPlatform.value = 'all'
})

const filteredGroups = computed(() => {
  let groups = props.response?.groups ?? []
  if (selectedPlatform.value !== 'all') {
    groups = groups.map(g => ({ ...g, models: g.models.filter(m => m.platform === selectedPlatform.value) })).filter(g => g.models.length > 0)
  }
  if (selectedGroupId.value !== 'all') {
    groups = groups.filter((g) => g.id === selectedGroupId.value)
  }
  if (selectedRate.value !== 'all') {
    groups = groups.filter((g) => effectiveRate(g) === selectedRate.value)
  }
  if (selectedMode.value !== 'all') {
    groups = groups
      .map((g) => ({
        ...g,
        models: g.models.filter((m) => (m.pricing?.billing_mode || 'token') === selectedMode.value),
      }))
      .filter((g) => g.models.length > 0)
  }
  // 模型名搜索:分组内只留命中的模型,整组无命中则隐藏该分组。
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    groups = groups
      .map((g) => ({
        ...g,
        models: g.models.filter((m) =>
          m.name.toLowerCase().includes(q) ||
          m.platform.toLowerCase().includes(q) ||
          g.name.toLowerCase().includes(q)
        ),
      }))
      .filter((g) => g.models.length > 0)
  }
  // 专属倍率会改变生效值,不能只依赖后端按默认倍率的排序。
  return [...groups].sort(
    (a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name)
  )
})

/** Each model appears once; only groups returned by the server become selectable. */
const modelEntries = computed(() => {
  const entries = new Map<string, PlazaModelEntry>()
  for (const group of filteredGroups.value) {
    for (const model of group.models) {
      if (selectedKind.value !== 'all' && modelKind(model) !== selectedKind.value) continue
      const key = `${model.platform}:${model.name}`
      let entry = entries.get(key)
      if (!entry) {
        entry = { key, name: model.name, platform: model.platform, variants: [] }
        entries.set(key, entry)
      }
      if (!entry.variants.some(v => v.group.id === group.id)) entry.variants.push({ group, model })
    }
  }
  for (const entry of entries.values()) {
    entry.variants.sort((a, b) => modelRate(a) - modelRate(b) || a.group.name.localeCompare(b.group.name))
  }
  const isImage = (entry: PlazaModelEntry) => entry.variants[0]?.model.pricing?.billing_mode === 'image' || /image|dall-e/i.test(entry.name)
  return [...entries.values()].sort((a, b) => a.platform.localeCompare(b.platform) || Number(isImage(a)) - Number(isImage(b)) || b.name.localeCompare(a.name, undefined, { numeric: true }))
})
</script>

<style scoped>
.plaza-description {
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.plaza-model-strip {
  border: 1px solid rgba(148, 163, 184, 0.22);
  border-radius: 18px;
  padding: 14px 16px;
  background: color-mix(in srgb, var(--sw-solid, #fff) 88%, #eef7ff);
}
.plaza-model-strip-head {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 8px 12px;
  margin-bottom: 10px;
}
.plaza-model-strip-title {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  color: var(--sw-ink, #16243b);
  font-size: 13px;
  font-weight: 700;
}
.plaza-model-strip-title svg { color: #0b91d2; }
.plaza-model-strip-hint { color: #8190a6; font-size: 11px; }
.plaza-model-chips { display: flex; flex-wrap: wrap; gap: 8px; }
.plaza-model-chip {
  display: inline-flex;
  align-items: center;
  gap: 7px;
  max-width: 220px;
  border: 1px solid rgba(148, 163, 184, 0.28);
  border-radius: 999px;
  padding: 7px 10px;
  color: #34445e;
  background: #fff;
  font-size: 12px;
  font-weight: 600;
  transition: border-color .16s, background-color .16s, transform .16s;
}
.plaza-model-chip:hover { border-color: #1597d2; background: #f0faff; transform: translateY(-1px); }
.plaza-model-chip.is-active { border-color: #1597d2; color: #0676ad; background: #e8f7ff; }
.plaza-model-chip span { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.plaza-model-chip small { color: #8190a6; font-size: 10px; font-variant-numeric: tabular-nums; }
.dark .plaza-model-strip { background: rgba(15, 23, 42, .52); border-color: rgba(71, 85, 105, .5); }
.dark .plaza-model-chip { color: #d6e1ef; background: rgba(15, 23, 42, .55); border-color: rgba(71, 85, 105, .65); }

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-2 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5 text-gray-700 dark:text-dark-200;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800;
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-4 border-gray-300 pl-3 text-gray-600 dark:border-dark-600 dark:text-dark-300;
}
</style>
