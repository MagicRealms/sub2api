<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ModelIcon from './ModelIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import '@/styles/market-theme.css'

export interface ModelFilterTile {
  key: string
  label: string
  sample: string
  count: number
  disabled?: boolean
}
const { t } = useI18n()
const props = defineProps<{
  tiles: ModelFilterTile[]
  names: string[]
  activeBrand: string
  allSelected: boolean
  selected: string[]
  counts?: Map<string, number>
}>()
const emit = defineEmits<{ brand: [key: string]; all: []; toggle: [name: string] }>()
const showBrands = ref(false)
const showModels = ref(false)
const brandTrack = ref<HTMLElement>()
const chipTrack = ref<HTMLElement>()
const brandLimit = ref(Infinity)
const chipLimit = ref(Infinity)

watch(() => props.activeBrand, () => {
  if (chipTrack.value) chipTrack.value.scrollTop = 0
  showModels.value = false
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
watch([() => props.tiles, () => props.names, showBrands, showModels], measure, { flush: 'post' })
onMounted(() => {
  if (typeof ResizeObserver === 'undefined') return
  observer = new ResizeObserver(measure)
  if (brandTrack.value) observer.observe(brandTrack.value)
  if (chipTrack.value) observer.observe(chipTrack.value)
})
onBeforeUnmount(() => observer?.disconnect())
</script>

<template>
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
          :disabled="tile.disabled"
          @click="emit('brand', tile.key)"
        >
          <ModelIcon v-if="tile.key" :model="tile.sample" :fallback-platform="tile.key" size="25px" />
          <span v-else class="brand-grid"><Icon name="grid" size="md" /></span>
          <span>
            <b>{{ tile.key ? tile.label : t('channelMonitorV2.market.allBrands') }}</b>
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
        <button class="chip" type="button" :aria-pressed="allSelected" @click="emit('all')">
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
          @click="emit('toggle', name)"
        >
          {{ name }}<small v-if="counts" class="chip-count">{{ counts.get(name) }}</small>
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
</template>

<style scoped>
.tracks {
  padding: 14px var(--pad);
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
  grid-template-columns: repeat(auto-fit, minmax(min(136px, 100%), 1fr));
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
.tile > span { min-width: 0; }
.tile b {
  font-size: 14px;
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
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
.tile:disabled {
  opacity: .45;
  cursor: not-allowed;
}
.chip-count {
  display: inline-block;
  margin-left: 6px;
  font-size: 11px;
  font-weight: 500;
  color: var(--muted);
  font-variant-numeric: tabular-nums;
}
.tile:enabled:hover,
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
  .tracks {
    gap: 8px;
    padding-block: 10px;
  }
  .brand-track {
    grid-template-columns: repeat(auto-fit, minmax(min(110px, 100%), 1fr));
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
