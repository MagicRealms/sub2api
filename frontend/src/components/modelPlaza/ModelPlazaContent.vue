<template>
  <div class="market-theme catalog">
    <section class="catalog-surface">
      <header class="catalog-header">
        <div class="catalog-title">
          <span class="title-icon"><Icon name="grid" size="md" /></span>
          <component :is="embedded ? 'h2' : 'h1'">{{ t('modelPlaza.title') }}</component>
        </div>
        <MemberEntry v-if="isAuthenticated && !embedded" variant="catalog" />
        <dl v-if="response && !loading" class="catalog-totals" data-test="plaza-summary">
          <div><dt>{{ t('modelPlaza.cards.groups') }}</dt><dd>{{ response.groups.length }}</dd></div>
          <div><dt>{{ t('modelPlaza.cards.uniqueModels') }}</dt><dd>{{ uniqueModelCount }}</dd></div>
        </dl>
        <button v-if="descriptionHtml" type="button" class="catalog-control" :aria-expanded="notesOpen" @click="notesOpen = !notesOpen">
          <Icon name="infoCircle" size="sm" />
          {{ t('modelPlaza.cards.usageNotes') }}
          <Icon :name="notesOpen ? 'chevronUp' : 'chevronDown'" size="xs" />
        </button>
        <button type="button" class="catalog-control refresh" :disabled="refreshing || loading"
          :aria-label="t('modelPlaza.cards.refresh')" :title="t(refreshing ? 'modelPlaza.cards.refreshing' : 'modelPlaza.cards.refresh')" @click="$emit('refresh')">
          <Icon name="refresh" size="sm" :class="{ 'animate-spin': refreshing }" />
        </button>
      </header>
      <div v-if="descriptionHtml" v-show="notesOpen" class="plaza-description" v-html="descriptionHtml"></div>
      <PlazaFilterBar
        v-if="!loading && !error && response"
        v-model:platform="selectedPlatform"
        v-model:group-id="selectedGroupId"
        v-model:rate="selectedRate"
        v-model:mode="selectedMode"
        v-model:search="searchQuery"
        v-model:model="pickedModel"
        :tiles="tiles"
        :model-counts="modelCounts"
        :groups="groupOptions"
        :rates="rates"
        @reset="resetFilters"
      >
        <div class="catalog-kinds" role="group" :aria-label="t('modelPlaza.filters.capability')">
          <button v-for="kind in modelKinds" :key="kind.value" type="button" :aria-pressed="selectedKind === kind.value"
            :data-kind="kind.value" :aria-label="kind.label" @click="selectedKind = kind.value">
            <span class="kind-label">{{ kind.label }}</span>
            <span class="kind-short">{{ t('channelMonitorV2.market.' + kind.value) }}</span>
            <span class="kind-count">{{ kind.count }}</span>
          </button>
        </div>
      </PlazaFilterBar>
    </section>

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
      <div class="catalog-results" aria-live="polite">
        <strong data-test="plaza-result-count">{{ t('modelPlaza.cards.showingModels', { count: modelEntries.length }) }}</strong>
        <button v-if="pickedModel" type="button" class="picked-name" @click="pickedModel = ''">
          {{ pickedModel }} <Icon name="x" size="xs" />
        </button>
      </div>
      <div v-if="modelEntries.length > 0" class="catalog-grid">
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
import { hasMemberRate, modelKind, modelPlazaPlatformLabel, modelRate, type PlazaModelEntry, type PlazaModelVariant } from './modelCards'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'
import MemberEntry from '@/features/membership/MemberEntry.vue'
import { useAuthStore } from '@/stores/auth'

const props = defineProps<{
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  refreshing?: boolean
  refreshError?: boolean
  /** 后台内嵌时页面已有一级标题。 */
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
const pickedModel = ref('')
const notesOpen = ref(false)

function resetFilters() {
  selectedKind.value = 'all'
  selectedPlatform.value = 'all'
  selectedGroupId.value = 'all'
  selectedRate.value = 'all'
  selectedMode.value = 'all'
  searchQuery.value = ''
  pickedModel.value = ''
}

watch([selectedKind, selectedPlatform, selectedGroupId, selectedRate, selectedMode, searchQuery], () => {
  pickedModel.value = ''
})
const detail = ref<PlazaModelVariant | null>(null)
const detailGroup = computed(() => {
  if (!detail.value) return null
  const group = props.response?.groups.find(g => g.id === detail.value?.group.id)
  const model = group?.models.find(m => m.name === detail.value?.model.name && m.platform === detail.value?.model.platform)
  if (!group || !model) return null
  const userRate = hasMemberRate({ group, model }) ? group.membership_rate : group.user_rate_multiplier
  return { ...group, user_rate_multiplier: userRate, models: [model] }
})
const uniqueModelCount = computed(() => new Set((props.response?.groups ?? []).flatMap(g => g.models.map(m => `${m.platform}:${m.name}`))).size)
const searchActive = computed(() => selectedKind.value !== 'all' || selectedPlatform.value !== 'all' ||
  selectedGroupId.value !== 'all' || selectedRate.value !== 'all' || selectedMode.value !== 'all' ||
  searchQuery.value.trim() !== '')

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

/** 专属倍率优先。混合分组的非文本模型仍按原价筛选。 */
function effectiveRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? (g.membership_rate != null && g.models.some(model => hasMemberRate({ group: g, model })) ? g.membership_rate : g.rate_multiplier)
}

const platformSamples = computed(() => {
  const samples = new Map<string, string>()
  for (const group of props.response?.groups ?? []) {
    for (const model of group.models) {
      if (model.platform && !samples.has(model.platform)) samples.set(model.platform, model.name)
    }
  }
  return samples
})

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
  [...new Set((props.response?.groups ?? []).flatMap(g => g.membership_rate == null ? [effectiveRate(g)] : g.models.map(model => modelRate({ group: g, model }))))].sort((a, b) => a - b)
)

/** 数据刷新后选中的倍率可能不复存在,重置为全部。 */
watch(rates, (list) => {
  if (selectedRate.value !== 'all' && !list.includes(selectedRate.value)) {
    selectedRate.value = 'all'
  }
})
watch(() => props.response, () => {
  if (selectedGroupId.value !== 'all' && !props.response?.groups.some(g => g.id === selectedGroupId.value)) selectedGroupId.value = 'all'
  if (selectedPlatform.value !== 'all' && !platformSamples.value.has(selectedPlatform.value)) selectedPlatform.value = 'all'
})

const matchingGroups = computed(() => {
  let groups = props.response?.groups ?? []
  if (selectedGroupId.value !== 'all') {
    groups = groups.filter((g) => g.id === selectedGroupId.value)
  }
  if (selectedRate.value !== 'all') {
    groups = groups.flatMap(g => {
      if (g.membership_rate == null) return effectiveRate(g) === selectedRate.value ? [g] : []
      const models = g.models.filter(model => modelRate({ group: g, model }) === selectedRate.value)
      return models.length ? [{ ...g, models }] : []
    })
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

// Brand counts exclude the brand itself so users can compare the other choices.
const tiles = computed(() => {
  const names = new Map<string, Set<string>>()
  for (const group of matchingGroups.value) {
    for (const model of group.models) {
      if (selectedKind.value !== 'all' && modelKind(model) !== selectedKind.value) continue
      const set = names.get(model.platform) ?? new Set<string>()
      set.add(model.name)
      names.set(model.platform, set)
    }
  }
  const brands = Array.from(platformSamples.value, ([key, sample]) => {
    const count = names.get(key)?.size ?? 0
    return { key, label: modelPlazaPlatformLabel(key), count, sample, disabled: count === 0 && key !== selectedPlatform.value }
  }).sort((a, b) => b.count - a.count || a.label.localeCompare(b.label))
  return [{ key: '', count: brands.reduce((sum, brand) => sum + brand.count, 0), sample: '', label: '' }, ...brands]
})

const filteredGroups = computed(() => {
  let groups = matchingGroups.value
  if (selectedPlatform.value !== 'all') {
    groups = groups.map(g => ({ ...g, models: g.models.filter(m => m.platform === selectedPlatform.value) })).filter(g => g.models.length > 0)
  }
  return groups
})

/** Each model appears once; only groups returned by the server become selectable. */
const availableEntries = computed(() => {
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
const modelCounts = computed(() => {
  const counts = new Map<string, number>()
  for (const entry of availableEntries.value) {
    counts.set(entry.name, (counts.get(entry.name) ?? 0) + entry.variants.length)
  }
  return new Map([...counts].sort(([a, x], [b, y]) => y - x || a.localeCompare(b, undefined, { numeric: true })))
})
watch(modelCounts, counts => {
  if (!counts.has(pickedModel.value)) pickedModel.value = ''
})
const modelEntries = computed(() => pickedModel.value
  ? availableEntries.value.filter(entry => entry.name === pickedModel.value)
  : availableEntries.value)
</script>

<style scoped>

.catalog {
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  --pad: clamp(12px, 2vw, 22px);
}
.catalog-surface {
  border: 1px solid var(--line);
  background: var(--surface);
  border-radius: 18px;
  box-shadow: 0 4px 18px #24476a06;
}
.catalog-header, .catalog-title, .catalog-control, .catalog-totals, .catalog-totals div, .catalog-kinds, .catalog-kinds button, .catalog-results, .picked-name {
  display: flex;
  align-items: center;
  gap: 8px;
}
.catalog-header {
  padding: 16px var(--pad);
  flex-wrap: wrap;
  border-bottom: 1px solid var(--line);
}
.catalog-title { margin-right: auto; gap: 11px; font-size: 19px; font-weight: 700; letter-spacing: -.025em; }
.title-icon { display: grid; place-items: center; background: var(--soft); color: var(--blue); width: 38px; height: 38px; border-radius: 12px; }
.catalog-totals { margin-inline: 8px 14px; gap: 20px; font-size: 12px; color: var(--muted); }
.catalog-totals dd { font-size: 18px; font-weight: 650; color: var(--ink); font-variant-numeric: tabular-nums; }
.catalog-control, .picked-name {
  border: 1px solid var(--line);
  padding: 0 11px;
  height: 34px;
  color: var(--muted);
  border-radius: 10px;
  font-size: 12px;
}
.catalog-control.refresh { padding-inline: 8px; }
.catalog-control:hover, .catalog-control[aria-expanded='true'], .picked-name { background: var(--soft); color: var(--blue); border-color: var(--brand-line); }
.catalog-kinds {
  flex-wrap: wrap;
  gap: 3px;
  border: 1px solid var(--line);
  border-radius: 22px;
  padding: 3px;
}
.catalog-kinds button {
  color: var(--muted);
  padding: 6px 11px;
  border-radius: 18px;
  font-size: 12px;
  font-weight: 550;
  transition: color .16s, background .16s;
}
.catalog-kinds button:hover { background: var(--soft); color: var(--blue); }
.catalog-kinds button[aria-pressed='true'] { color: white; background: #047abc; }
.kind-short { display: none; }
.kind-count { font-size: 11px; font-variant-numeric: tabular-nums; opacity: .9; }
.catalog-results { padding: 1px 4px; font-size: 13px; color: var(--muted); }
.catalog-results strong { font-weight: 550; }
.picked-name { height: 26px; overflow-wrap: anywhere; }
.catalog-grid {
  display: grid;
  grid-template-columns: repeat(auto-fill, minmax(min(326px, 100%), 1fr));
  gap: 14px;
}
.plaza-description {
  background: var(--wash);
  border-bottom: 1px solid var(--line);
  padding: 14px var(--pad);
  line-height: 1.7;
  font-size: 13px;
  overflow-wrap: anywhere;
}
@container (max-width: 850px) {
  .catalog-kinds { padding: 0; border: none; gap: 5px; }
  .catalog-kinds button { padding: 6px 9px; background: var(--wash); gap: 5px; }
}
@container (max-width: 630px) {
  .catalog-header { padding-block: 12px; }
  .catalog-title { font-size: 16px; gap: 6px; }
  .title-icon { height: 28px; width: 28px; }
  .catalog-totals { order: 2; flex-basis: 100%; margin: 0; }
  .catalog-totals dd { font-size: 14px; }
  .catalog-control { gap: 4px; padding-inline: 7px; }
  .catalog-kinds { gap: 4px; }
  .catalog-kinds button { flex: auto; justify-content: center; padding-inline: 6px; }
  .kind-label { display: none; }
  .kind-short { display: inline; }
}
@container (max-width: 365px) {
  .kind-count { display: none; }
}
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
