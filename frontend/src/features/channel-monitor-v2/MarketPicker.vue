<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ModelFilterTracks from '@/components/common/ModelFilterTracks.vue'
import Icon from '@/components/icons/Icon.vue'
import { brands, modelInfo, visibleModel } from './market'

const { t } = useI18n()
const props = defineProps<{ options: string[] }>()
const selected = defineModel<string[]>({ required: true })
const activeBrand = ref('')
const kind = ref('all')
const all = computed(() => props.options.filter(visibleModel).map(modelInfo))
const types = computed(() =>
  ['all', 'chat', 'image', 'video', 'audio'].filter(
    (type) => type === 'all' || all.value.some((option) => option.kind === type)
  )
)
const byType = computed(() => all.value.filter((item) => kind.value === 'all' || item.kind === kind.value))
const tiles = computed(() => {
  const map = new Map<string, { key: string; count: number; sample: string; label: string }>()
  for (const item of byType.value) {
    const entry = map.get(item.brand)
    if (entry) entry.count++
    else map.set(item.brand, { key: item.brand, label: brands[item.brand] || item.brand, count: 1, sample: item.name })
  }
  return [{ key: '', label: '', count: byType.value.length, sample: '' }, ...map.values()]
})
const names = computed(() =>
  byType.value
    .filter((item) => !activeBrand.value || item.brand === activeBrand.value)
    .map((item) => item.name)
)
const allSelected = computed(
  () =>
    !selected.value.length ||
    ((!!activeBrand.value || kind.value !== 'all') &&
      selected.value.length === names.value.length &&
      names.value.every((name) => selected.value.includes(name)))
)

function selectBrand(key: string) {
  activeBrand.value = key
  selectAll()
}
function selectKind(value: string) {
  kind.value = value
  selectBrand('')
}
function selectAll() {
  selected.value = activeBrand.value || kind.value !== 'all' ? [...names.value] : []
}
function toggle(name: string) {
  if (!allSelected.value && selected.value.length === 1 && selected.value[0] === name) selectAll()
  else selected.value = [name]
}
watch([selected, all], () => {
  if (!all.value.length) return
  if (!selected.value.length || !selected.value.every((name) => names.value.includes(name))) {
    kind.value = 'all'
    activeBrand.value = ''
  }
})
</script>

<template>
  <section class="market-picker" :aria-label="t('channelMonitorV2.market.filter')">
    <div class="filters-top">
      <strong class="inline-flex items-center gap-2 text-sm">
        <Icon name="filter" size="sm" class="text-sky-500" />{{ t('channelMonitorV2.market.filter') }}
      </strong>
      <div class="market-segments">
        <button
          v-for="item in types"
          :key="item"
          type="button"
          :aria-pressed="kind === item"
          @click="selectKind(item)"
        >
          <Icon v-if="item === 'all'" name="grid" size="xs" />
          <Icon v-else-if="item === 'chat'" name="chat" size="xs" />
          <svg
            v-else-if="item === 'image'"
            width="14"
            height="14"
            viewBox="0 0 20 20"
            fill="none"
            stroke="currentColor"
            stroke-width="1.6"
            aria-hidden="true"
          >
            <rect x="2" y="3" width="16" height="14" rx="2" />
            <circle cx="7" cy="8" r="1.4" />
            <path d="M3 15l4-4 3 3 4-5 4 5" />
          </svg>
          {{ t('channelMonitorV2.market.' + item) }}
        </button>
      </div>
      <slot name="controls" />
    </div>
    <slot name="advanced" />
    <ModelFilterTracks
      :tiles="tiles"
      :names="names"
      :active-brand="activeBrand"
      :all-selected="allSelected"
      :selected="selected"
      @brand="selectBrand"
      @toggle="toggle"
      @all="selectAll"
    />
  </section>
</template>

<style scoped>
.filters-top {
  padding: 14px var(--pad);
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 15px;
  border-bottom: 1px solid var(--line);
}
@container (max-width:650px) {
  .filters-top {
    gap: 10px 6px;
  }
  .filters-top strong {
    display: none;
  }
}
</style>
