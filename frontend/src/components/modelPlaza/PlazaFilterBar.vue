<template>
  <div class="plaza-filter-bar sunworld-catalog-filter space-y-3 p-3.5 sm:p-4">
    <div class="plaza-filter-heading">
      <span class="plaza-filter-heading-icon"><Icon name="filter" size="sm" /></span>
      <div>
        <strong>{{ t('modelPlaza.filters.quickFilters') }}</strong>
        <small>{{ t('modelPlaza.filters.quickFiltersHint') }}</small>
      </div>
    </div>
    <div class="plaza-filter-grid">
      <div class="plaza-search relative min-w-0">
        <Icon name="search" size="sm" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400 dark:text-dark-500" />
        <input
          :value="search"
          type="text"
          :aria-label="t('modelPlaza.filters.searchPlaceholder')"
          :placeholder="t('modelPlaza.filters.searchPlaceholder')"
          class="input w-full rounded-xl py-2 pl-9 pr-9 text-sm dark:bg-dark-900 dark:text-gray-100"
          @input="$emit('update:search', ($event.target as HTMLInputElement).value)"
        />
        <button v-if="search" type="button" :aria-label="t('modelPlaza.cards.clearSearch')" class="absolute right-2.5 top-1/2 -translate-y-1/2 rounded text-gray-400 hover:text-gray-600 dark:hover:text-gray-300" @click="$emit('update:search', '')"><Icon name="x" size="sm" /></button>
      </div>
      <Select
        class="plaza-filter-select plaza-group-filter"
        :model-value="groupId"
        :options="groupOptions"
        :aria-label="t('modelPlaza.filters.groupLabel')"
        @update:model-value="selectGroup"
      >
        <template #selected="{ option }">
          <span v-if="option" class="flex min-w-0 items-center gap-2">
            <PlatformIcon v-if="option.platform" :platform="option.platform as GroupPlatform" size="sm" aria-hidden="true" />
            <span class="truncate">{{ option.label }}</span>
          </span>
        </template>
        <template #option="{ option, selected }">
          <PlatformIcon v-if="option.platform" :platform="option.platform as GroupPlatform" size="sm" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate" :title="option.label">{{ option.label }}</span>
          <Icon v-if="selected" name="check" size="sm" class="shrink-0 text-primary-500" aria-hidden="true" />
        </template>
      </Select>
      <Select
        class="plaza-filter-select"
        data-test="plaza-rate-filter"
        :model-value="rate"
        :options="rateOptions"
        :aria-label="t('modelPlaza.filters.rateLabel')"
        match-trigger-width
        @update:model-value="selectRate"
      />
      <Select
        class="plaza-filter-select"
        data-test="plaza-mode-filter"
        :model-value="mode"
        :options="modeOptions"
        :aria-label="t('modelPlaza.filters.modeLabel')"
        match-trigger-width
        @update:model-value="selectMode"
      />
    </div>
    <div v-if="platforms.length" class="flex flex-wrap gap-2">
      <button
        v-for="p in ['all', ...platforms]"
        :key="p"
        type="button"
        class="inline-flex items-center gap-1.5 rounded-lg px-3 py-1.5 text-xs font-medium transition disabled:cursor-not-allowed disabled:opacity-40 disabled:grayscale"
        :class="p === 'all' ? chipClass(platform === 'all') : platform === p ? 'chip-tinted-active' : 'chip-tinted'"
        :style="p === 'all' ? undefined : { '--chip-accent': platformAccentColor(p) }"
        :disabled="p !== 'all' && !platformEnabled(p)"
        :aria-pressed="platform === p"
        @click="$emit('update:platform', p)"
      >
        <PlatformIcon v-if="p !== 'all'" :platform="p as GroupPlatform" size="xs" />
        {{ p === 'all' ? t('modelPlaza.filters.all') : modelPlazaPlatformLabel(p) }}
      </button>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Select from '@/components/common/Select.vue'
import { platformAccentColor } from '@/utils/platformColors'
import type { GroupPlatform } from '@/types'
import { modelPlazaPlatformLabel } from './modelCards'

type BillingFilter = 'all' | 'token' | 'image' | 'video' | 'per_request'

const props = defineProps<{
  /** 数据中出现的平台(去重排序后)。 */
  platforms: string[]
  /** 全量分组(含平台与生效倍率),三个维度的置灰联动由此推导。 */
  groups: Array<{ id: number; name: string; platform: string; platforms?: string[]; rate: number }>
  /** 全量生效倍率去重升序。 */
  rates: number[]
  platform: string
  groupId: number | 'all'
  rate: number | 'all'
  mode: BillingFilter
  /** 模型名搜索词(纯前端过滤)。 */
  search: string
}>()

const emit = defineEmits<{
  'update:platform': [value: string]
  'update:groupId': [value: number | 'all']
  'update:rate': [value: number | 'all']
  'update:mode': [value: BillingFilter]
  'update:search': [value: string]
}>()

const { t } = useI18n()
const groupOptions = computed(() => [
  { value: 'all', label: t('modelPlaza.cards.allGroups') },
  ...props.groups.map(group => ({
    value: group.id,
    label: group.name,
    platform: group.platform,
    disabled: !groupEnabled(group)
  }))
])
const rateOptions = computed(() => [
  { value: 'all', label: t('modelPlaza.cards.allRates') },
  ...props.rates.map(rate => ({ value: rate, label: `${rate}×`, disabled: !rateEnabled(rate) }))
])
const modeOptions = computed<{ value: BillingFilter; label: string }[]>(() => [
  { value: 'all', label: t('modelPlaza.filters.allTypes') },
  { value: 'token', label: t('modelPlaza.filters.token') },
  { value: 'image', label: t('modelPlaza.filters.image') },
  { value: 'video', label: t('modelPlaza.filters.video') },
  { value: 'per_request', label: t('modelPlaza.filters.perRequest') }
])

function selectGroup(value: unknown) {
  if (value === 'all' || typeof value === 'number') emit('update:groupId', value)
}

function selectRate(value: unknown) {
  if (value === 'all' || typeof value === 'number') emit('update:rate', value)
}

function selectMode(value: unknown) {
  const option = modeOptions.value.find(option => option.value === value)
  if (option) emit('update:mode', option.value)
}

/**
 * 三个维度互为约束(faceted):某选项可点 ⟺ 在「其他两维」当前选择下仍有分组命中。
 * 「全部」永远可点,作为解除本维约束的出口;可点项组合恒有结果,无需选择修正。
 */
function platformEnabled(p: string): boolean {
  return props.groups.some(
    (g) =>
      (g.platforms ?? [g.platform]).includes(p) &&
      (props.groupId === 'all' || g.id === props.groupId) &&
      (props.rate === 'all' || g.rate === props.rate)
  )
}

function groupEnabled(g: { platform: string; platforms?: string[]; rate: number }): boolean {
  return (
    (props.platform === 'all' || (g.platforms ?? [g.platform]).includes(props.platform)) &&
    (props.rate === 'all' || g.rate === props.rate)
  )
}

function rateEnabled(r: number): boolean {
  return props.groups.some(
    (g) =>
      g.rate === r &&
      (props.platform === 'all' || (g.platforms ?? [g.platform]).includes(props.platform)) &&
      (props.groupId === 'all' || g.id === props.groupId)
  )
}

function chipClass(active: boolean): string {
  return active
    ? 'bg-gradient-to-r from-primary-500 to-primary-600 text-white shadow-sm shadow-primary-500/30'
    : 'bg-white text-gray-600 ring-1 ring-inset ring-gray-200 enabled:hover:bg-gray-50 enabled:hover:text-gray-900 enabled:hover:ring-gray-300 dark:bg-dark-800/60 dark:text-dark-300 dark:ring-dark-700 dark:enabled:hover:bg-dark-800 dark:enabled:hover:text-white'
}
</script>

<style scoped>
.plaza-filter-bar {
  container-type: inline-size;
}

.plaza-filter-heading {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--sw-ink, #16243b);
}
.plaza-filter-heading-icon {
  display: inline-flex;
  height: 30px;
  width: 30px;
  align-items: center;
  justify-content: center;
  border-radius: 9px;
  color: #087fca;
  background: #e8f6ff;
}
.plaza-filter-heading strong,
.plaza-filter-heading small {
  display: block;
}
.plaza-filter-heading strong {
  font-size: 13px;
}
.plaza-filter-heading small {
  margin-top: 2px;
  color: #8190a6;
  font-size: 11px;
}

.plaza-filter-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 0.75rem;
}

.plaza-search,
.plaza-group-filter {
  grid-column: 1 / -1;
}

.plaza-filter-select :deep(.select-trigger) {
  @apply px-3 py-2 dark:bg-dark-900;
}

@container (min-width: 32rem) {
  .plaza-filter-grid {
    grid-template-columns: minmax(0, 1fr) 10rem 9rem;
  }

  .plaza-group-filter {
    grid-column: auto;
  }
}

@container (min-width: 44rem) {
  .plaza-filter-grid {
    grid-template-columns: minmax(0, 1fr) 13rem 10rem 9rem;
  }

  .plaza-search {
    grid-column: auto;
  }
}

/* 平台/分组 chip 的配色统一从 --chip-accent(平台主色)派生,新增平台无需扩展样式。
   激活态与非激活态在模板上互斥挂载,避免选择器优先级互相覆盖。 */
.chip-tinted {
  color: var(--chip-accent);
  color: color-mix(in srgb, var(--chip-accent) 78%, black);
  background-color: color-mix(in srgb, var(--chip-accent) 9%, transparent);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--chip-accent) 25%, transparent);
}

.chip-tinted:not(:disabled):hover {
  background-color: color-mix(in srgb, var(--chip-accent) 16%, transparent);
}

.dark .chip-tinted {
  color: color-mix(in srgb, var(--chip-accent) 72%, white);
  background-color: color-mix(in srgb, var(--chip-accent) 12%, transparent);
  box-shadow: inset 0 0 0 1px color-mix(in srgb, var(--chip-accent) 30%, transparent);
}

.dark .chip-tinted:not(:disabled):hover {
  background-color: color-mix(in srgb, var(--chip-accent) 18%, transparent);
}

.chip-tinted-active {
  color: #fff;
  background-color: var(--chip-accent);
  background-color: color-mix(in srgb, var(--chip-accent) 85%, black);
  box-shadow: 0 1px 2px 0 color-mix(in srgb, var(--chip-accent) 35%, transparent);
}

.chip-tinted-active:not(:disabled):hover {
  background-color: color-mix(in srgb, var(--chip-accent) 75%, black);
}

.dark .chip-tinted-active {
  background-color: color-mix(in srgb, var(--chip-accent) 80%, transparent);
}

.dark .chip-tinted-active:not(:disabled):hover {
  background-color: var(--chip-accent);
}
</style>
