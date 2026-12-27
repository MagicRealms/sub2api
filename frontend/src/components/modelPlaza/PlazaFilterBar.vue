<template>
  <div class="plaza-filter-bar">
    <div class="filter-top">
      <strong class="inline-flex items-center gap-2 text-sm">
        <Icon name="filter" size="sm" class="text-sky-500" />
        {{ t('modelPlaza.filters.quickFilters') }}
      </strong>
      <slot />
      <button data-test="plaza-reset" type="button" class="filter-reset" @click="emit('reset')">
        <Icon name="x" size="xs" />{{ t('common.reset') }}
      </button>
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
        compact
        class="plaza-filter-select plaza-group-filter"
        match-trigger-width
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
        compact
        class="plaza-filter-select"
        data-test="plaza-rate-filter"
        :model-value="rate"
        :options="rateOptions"
        :aria-label="t('modelPlaza.filters.rateLabel')"
        match-trigger-width
        @update:model-value="selectRate"
      />
      <Select
        compact
        class="plaza-filter-select"
        data-test="plaza-mode-filter"
        :model-value="mode"
        :options="modeOptions"
        :aria-label="t('modelPlaza.filters.modeLabel')"
        match-trigger-width
        @update:model-value="selectMode"
      />
    </div>
    <ModelFilterTracks
      v-if="tiles.length > 1"
      :tiles="tiles"
      :names="[...modelCounts.keys()]"
      :counts="modelCounts"
      :active-brand="platform === 'all' ? '' : platform"
      :all-selected="!model"
      :selected="model ? [model] : []"
      @brand="emit('update:platform', $event || 'all')"
      @all="emit('update:model', '')"
      @toggle="emit('update:model', model === $event ? '' : $event)"
    />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Select from '@/components/common/Select.vue'
import ModelFilterTracks, { type ModelFilterTile } from '@/components/common/ModelFilterTracks.vue'
import type { GroupPlatform } from '@/types'

type BillingFilter = 'all' | 'token' | 'image' | 'video' | 'per_request'

const props = defineProps<{
  tiles: ModelFilterTile[]
  modelCounts: Map<string, number>
  model: string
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
  reset: []
  'update:model': [value: string]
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

</script>

<style scoped>
.filter-top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 16px;
  padding: 14px var(--pad) 0;
}
.filter-reset {
  display: flex;
  align-items: center;
  gap: 5px;
  font-size: 12px;
  color: var(--muted);
  margin-left: auto;
  padding: 7px 10px;
  border-radius: 10px;
}
.filter-reset:hover { color: var(--blue); background: var(--soft); }
.plaza-filter-grid {
  display: grid;
  grid-template-columns: minmax(190px, 1fr) minmax(170px, 24%) repeat(2, minmax(122px, 14%));
  gap: 9px;
  padding: 12px var(--pad) 14px;
  border-bottom: 1px solid var(--line);
}
.plaza-filter-select { min-width: 0; }
.plaza-search .input {
  border-radius: 10px !important;
  height: 100%;
  min-height: 38px;
  font-size: 13px;
  padding-inline: 36px !important;
}
@container (max-width: 850px) {
  .filter-top strong { display: none; }
  .plaza-filter-grid { grid-template-columns: minmax(0, 1fr) repeat(2, minmax(0, .7fr)); }
  .plaza-search { grid-column: 1 / -1; }
}
@container (max-width: 630px) {
  .filter-top strong { display: flex; }
  .filter-top :slotted(.catalog-kinds) { order: 2; flex-basis: 100%; }
  .plaza-filter-grid { grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .plaza-group-filter { grid-column: 1 / -1; }
}
</style>
