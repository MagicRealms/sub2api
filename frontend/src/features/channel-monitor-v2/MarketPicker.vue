<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ModelIcon from '@/components/common/ModelIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { brands, modelInfo } from './market'

const { t } = useI18n()
const props = defineProps<{ options: string[] }>()
const selected = defineModel<string[]>({ required: true })
const activeBrand = ref('')
const kind = ref('all')
const showBrands = ref(false)
const showModels = ref(false)
const brandTrack = ref<HTMLElement>()
const chipTrack = ref<HTMLElement>()
const brandLimit = ref(Infinity)
const chipLimit = ref(Infinity)
const all = computed(() => props.options.map(modelInfo))
const types = computed(() =>
  ['all', 'chat', 'image', 'video', 'audio'].filter(
    (type) => type === 'all' || all.value.some((option) => option.kind === type)
  )
)
const byType = computed(() => all.value.filter((item) => kind.value === 'all' || item.kind === kind.value))
const tiles = computed(() => {
  const map = new Map<string, { key: string; count: number; sample: string }>()
  for (const item of byType.value) {
    const entry = map.get(item.brand)
    if (entry) entry.count++
    else map.set(item.brand, { key: item.brand, count: 1, sample: item.name })
  }
  return [{ key: '', count: byType.value.length, sample: '' }, ...map.values()]
})
const names = computed(() =>
  byType.value.filter((item) => !activeBrand.value || item.brand === activeBrand.value).map((item) => item.name)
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
  if (chipTrack.value) chipTrack.value.scrollLeft = 0
  showModels.value = false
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
// Let the browser lay out localized labels, then expose only complete rows.
// Hidden controls are inert so keyboard focus never enters a clipped track.
function firstLine(track?: HTMLElement) {
  if (!track?.firstElementChild) return Infinity
  const top = (track.firstElementChild as HTMLElement).offsetTop
  const next = Array.from(track.children).findIndex((el) => (el as HTMLElement).offsetTop > top)
  return next === -1 ? Infinity : next
}
function measure() {
  if (!showBrands.value) brandLimit.value = firstLine(brandTrack.value)
  if (!showModels.value) chipLimit.value = firstLine(chipTrack.value)
}
let observer: ResizeObserver | undefined
watch([tiles, names, showBrands, showModels], measure, { flush: 'post' })
onMounted(() => {
  if (typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(measure)
  if (brandTrack.value) observer.observe(brandTrack.value)
  if (chipTrack.value) observer.observe(chipTrack.value)
})
onBeforeUnmount(() => observer?.disconnect())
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
    <div class="tracks">
      <div class="track-container">
        <div ref="brandTrack" class="track brand-track" :class="{ expanded: showBrands }">
          <button
            v-for="(tile, index) in tiles"
            :inert="!showBrands && index >= brandLimit"
            :key="tile.key"
            type="button"
            class="tile"
            :data-brand="tile.key"
            :aria-pressed="tile.key === activeBrand"
            @click="selectBrand(tile.key)"
          >
            <ModelIcon v-if="tile.key" :model="tile.sample" size="25px" />
            <span v-else class="brand-grid"><Icon name="grid" size="md" /></span>
            <span>
              <b>{{
                tile.key
                  ? brands[tile.key] || (tile.key === 'other' ? t('channelMonitorV2.market.other') : tile.key)
                  : t('channelMonitorV2.market.allBrands')
              }}</b>
              <small>{{ t('channelMonitorV2.market.count', { count: tile.count }) }}</small>
            </span>
          </button>
        </div>
        <button
          v-if="brandLimit < tiles.length || showBrands"
          class="more"
          type="button"
          :aria-expanded="showBrands"
          @click="showBrands = !showBrands"
        >
          {{ t(showBrands ? 'channelMonitorV2.market.fold' : 'channelMonitorV2.market.moreBrands') }}
          <Icon :name="showBrands ? 'chevronUp' : 'chevronDown'" size="xs" />
        </button>
      </div>
      <div class="track-container">
        <div ref="chipTrack" class="track model-track" :class="{ expanded: showModels }">
          <button class="chip" type="button" :aria-pressed="allSelected" @click="selectAll()">
            {{ t('channelMonitorV2.market.all') }}
          </button>
          <button
            v-for="(name, index) in names"
            :inert="!showModels && index + 1 >= chipLimit"
            :key="name"
            class="chip"
            type="button"
            :title="name"
            :aria-pressed="!allSelected && selected.includes(name)"
            @click="toggle(name)"
          >
            {{ name === '__other__' || name === 'unknown' ? t('channelMonitorV2.market.unknown') : name }}
          </button>
        </div>
        <button
          v-if="chipLimit <= names.length || showModels"
          class="more"
          type="button"
          :aria-expanded="showModels"
          @click="showModels = !showModels"
        >
          {{ t(showModels ? 'channelMonitorV2.market.fold' : 'channelMonitorV2.market.moreModels') }}
          <Icon :name="showModels ? 'chevronUp' : 'chevronDown'" size="xs" />
        </button>
      </div>
    </div>
  </section>
</template>

<style scoped>
.filters-top,
.tracks {
  padding: 14px var(--pad);
}
.filters-top {
  display: flex;
  flex-wrap: wrap;
  align-items: center;
  gap: 10px 15px;
  border-bottom: 1px solid var(--line);
}
.tracks {
  display: grid;
  gap: 12px;
}
.track-container {
  display: flex;
  align-items: flex-start;
  gap: 10px;
  min-width: 0;
}
.track {
  display: flex;
  align-items: stretch;
  gap: 9px;
  position: relative;
  flex-wrap: wrap;
  overflow: clip;
  overscroll-behavior: contain;
  scrollbar-width: none;
  flex: 1;
  min-width: 0;
  padding: 2px;
}
.track > [inert] {
  visibility: hidden;
}
.brand-track {
  display: grid;
  grid-template-columns: repeat(auto-fit, minmax(136px, 1fr));
  grid-auto-rows: 58px;
  max-height: 62px;
}
.model-track {
  max-height: 36px;
}
.track.expanded {
  max-height: 240px;
  overflow-y: auto;
  scrollbar-width: thin;
}
.tile,
.chip,
.more {
  flex-shrink: 0;
  border: 1px solid var(--line);
  background: var(--wash);
  transition:
    background 0.15s,
    border-color 0.15s;
  color: var(--ink);
}
.tile {
  display: flex;
  align-items: center;
  text-align: left;
  justify-content: center;
  gap: 11px;
  border-radius: 14px;
  flex: 1 0 135px;
  padding: 10px 14px;
  line-height: 1.25;
}
.expanded .tile {
  flex-grow: 0;
}
.tile b {
  font-size: 14px;
  display: block;
  font-weight: 650;
}
.tile small {
  display: block;
  font-size: 11px;
  color: var(--muted);
  margin-top: 4px;
}
.brand-grid {
  background: var(--soft);
  color: var(--blue);
  display: grid;
  place-items: center;
  border-radius: 9px;
  width: 30px;
  height: 30px;
}
.chip,
.more {
  padding: 6px 13px;
  font-size: 12px;
  line-height: 18px;
  border-radius: 22px;
  font-weight: 600;
  max-width: 260px;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}
.more {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  color: var(--muted);
  align-self: center;
  font-weight: 500;
}
.tile:hover,
.chip:hover,
.more:hover {
  border-color: var(--brand-line);
  color: var(--blue);
}
.tile[aria-pressed='true'],
.chip[aria-pressed='true'] {
  color: var(--blue);
  border-color: var(--highlight);
  background: var(--soft);
}
.tile[aria-pressed='true'] {
  background: linear-gradient(118deg, var(--soft), var(--glow));
  box-shadow: inset 0 1px 1px #ffffff40;
}
.tile[aria-pressed='true'] small {
  color: var(--blue);
}
.track button:focus-visible {
  outline-offset: -2px;
}
@container (max-width:650px) {
  .filters-top {
    gap: 10px 6px;
  }
  .filters-top strong {
    display: none;
  }
  .tracks {
    gap: 8px;
    padding-block: 10px;
  }
  .brand-track {
    grid-template-columns: repeat(auto-fit, minmax(110px, 1fr));
    grid-auto-rows: 54px;
    max-height: 58px;
  }
  .model-track {
    max-height: 34px;
  }
  .tile {
    flex: 1 0 115px;
    gap: 7px;
    padding: 9px 10px;
  }
  .tile b {
    font-size: 13px;
  }
  .chip,
  .more {
    padding: 5px 10px;
    max-width: 200px;
  }
  .track-container {
    gap: 4px;
  }
  .chip {
    max-width: min(200px, 100%);
  }
  .more {
    flex-direction: column;
    gap: 0;
    border: none;
    font-size: 11px;
    line-height: 14px;
    padding: 3px 4px;
    border-radius: 8px;
    background: transparent;
  }
  .track {
    gap: 6px;
  }
}
</style>
