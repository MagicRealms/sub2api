<template>
  <section class="order-editor" data-test="account-order" :aria-busy="loading || saving">
    <header class="order-header">
      <div class="flex min-w-0 items-center gap-3">
        <span class="order-mark"><Icon name="arrowsUpDown" size="lg" /></span>
        <div>
          <div class="flex items-center gap-2">
            <h2 class="text-lg font-bold">{{ label('title') }}</h2>
            <span v-if="!loading && !loadFailed" class="count">{{ label('count', { n: rows.length }) }}</span>
          </div>
          <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ label('intro') }}</p>
        </div>
      </div>
      <div class="order-actions">
        <button class="btn btn-secondary" type="button" data-test="reset" :disabled="!canReset || locked" @click="organize('name')">
          <Icon name="refresh" size="sm" />{{ label('reset') }}
        </button>
        <button class="btn btn-secondary" type="button" data-test="cancel" :disabled="saving" @click="emit('close')">{{ label('cancel') }}</button>
        <button class="btn btn-primary" type="button" data-test="save" :disabled="!dirty || locked || conflict" @click="save">
          <Icon :name="saving ? 'refresh' : 'check'" size="sm" :class="{ 'animate-spin': saving }" />
          {{ saving ? t('common.saving') : label('save') }}
        </button>
      </div>
    </header>
    <div v-if="conflict || loadFailed" role="alert" class="notice">
      <span>{{ label(conflict ? 'conflict' : 'loadFailed') }}</span>
      <button type="button" class="btn btn-secondary shrink-0" @click="load">{{ label('reload') }}</button>
    </div>
    <div v-if="loading" class="card grid min-h-48 place-items-center"><LoadingSpinner /></div>
    <div v-else-if="!loadFailed && !rows.length" class="card grid min-h-48 place-items-center text-gray-500">{{ label('empty') }}</div>
    <div v-else-if="!loadFailed" class="card order-card">
      <div class="order-tools">
        <div class="organize">
          <button type="button" data-test="by-platform" :disabled="locked" @click="organize('platform')">
            <Icon name="grid" size="sm" />{{ label('byPlatform') }}
          </button>
          <button type="button" data-test="by-group" :disabled="locked" :title="label('groupHint')" @click="organize('group')">
            <Icon name="users" size="sm" />{{ label('byGroup') }}
          </button>
          <button type="button" data-test="undo" :disabled="locked || !history.length" @click="undo">
            <Icon name="arrowLeft" size="sm" />{{ label('undo') }}
          </button>
        </div>
        <div v-if="selected.size" class="bulk">
          <strong>{{ label('selected', { n: selected.size }) }}</strong>
          <button type="button" :aria-label="label('clear')" :title="label('clear')" @click="selected.clear()"><Icon name="x" size="xs" /></button>
          <div class="move-strip">
            <button v-for="action in moves" :key="action" type="button" :data-test="'bulk-' + action"
              :title="label(action)" :aria-label="label(action)" :disabled="locked || selected.size === rows.length"
              @click="move(action)">
              <Icon :name="iconFor(action)" size="sm" /><span class="hidden xl:inline">{{ label(action) }}</span>
            </button>
          </div>
        </div>
        <span v-else-if="dirty" class="change" role="status">{{ label(reset ? 'resetPreview' : 'dirty') }}</span>
      </div>
      <div class="order-grid order-labels">
        <input type="checkbox" :aria-label="label('selectAll')" :checked="selected.size === rows.length"
          :indeterminate="selected.size > 0 && selected.size < rows.length" :disabled="locked" @change="toggleAll">
        <span class="text-center">{{ label('position') }}</span><span>{{ label('account') }}</span>
        <span class="platform">{{ label('platform') }}</span>
        <span class="group">{{ label('group') }}</span><span class="state">{{ label('state') }}</span>
        <span class="text-center">{{ label('move') }}</span>
      </div>
      <div ref="scrollBox" class="order-scroll">
        <VueDraggable :model-value="rows" handle=".grip" :disabled="saving" :animation="reduceMotion ? 0 : 165"
          ghost-class="order-gap" chosen-class="order-chosen" fallback-class="order-float"
          :force-fallback="true" :fallback-on-body="true" :fallback-tolerance="4"
          :scroll-sensitivity="64" :scroll-speed="14" :delay="180" :delay-on-touch-only="true"
          :touch-start-threshold="6" @start="startDrag" @end="dragged = undefined" @update:model-value="drop">
          <div v-for="(row,index) in rows" :key="row.id" class="order-grid order-row"
            :data-account="row.id" :class="{ picked: selected.has(row.id) }">
            <input v-model="selected" type="checkbox" :value="row.id" :aria-label="row.name" :disabled="locked">
            <div class="rank">
              <span class="grip" :title="label('drag', { name: row.name })" aria-hidden="true">
                <svg viewBox="0 0 12 18" width="12" height="18" fill="currentColor">
                  <circle v-for="n in 6" :key="n" :cx="n % 2 ? 3 : 9" :cy="3 + 6 * Math.floor((n - 1) / 2)" r="1.5" />
                </svg>
              </span>
              <span>{{ String(index + 1).padStart(2, '0') }}</span>
            </div>
            <div class="identity">
              <span class="brand" :class="platformTextClass(row.platform)"><PlatformIcon :platform="row.platform" size="lg" /></span>
              <div class="min-w-0">
                <div class="truncate font-semibold" :title="row.name">{{ row.name }}</div>
                <div class="compact-sub truncate"><span class="state" :class="state(row)"><i></i>{{ label(state(row)) }}</span> · {{ platformLabel(row.platform) }} · {{ groupName(row) }}<span v-if="row.groups.some(g => g.fallback)"> · {{ label('fallback') }}</span></div>
              </div>
            </div>
            <span class="platform truncate">{{ platformLabel(row.platform) }}</span>
            <div class="group flex min-w-0 items-center gap-1.5" :title="groupDetails(row)">
              <span class="group-label truncate">{{ groupName(row) }}</span>
              <span v-if="row.groups.length > 1" class="muted text-xs">+{{ row.groups.length - 1 }}</span>
              <span v-if="row.groups.some(g => g.fallback)" class="fallback">{{ label('fallback') }}</span>
            </div>
            <span class="state" :class="state(row)"><i></i>{{ label(state(row)) }}</span>
            <div class="move-strip">
              <button v-for="action in moves" :key="action" type="button" :data-move="action"
                :title="label(action)" :aria-label="label(action) + ' · ' + row.name"
                :disabled="locked || (isUp(action) ? !index : index === rows.length - 1)"
                @click="move(action, row.id)">
                <Icon :name="iconFor(action)" size="sm" />
              </button>
            </div>
          </div>
        </VueDraggable>
      </div>
      <span class="sr-only" aria-live="polite">{{ announcement }}</span>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import { onBeforeRouteLeave } from 'vue-router'
import { VueDraggable } from 'vue-draggable-plus'
import { usePreferredReducedMotion } from '@vueuse/core'
import { adminAPI } from '@/api/admin'
import type { AccountDisplayItem as Row } from '@/api/admin/accounts'
import { useAppStore } from '@/stores/app'
import { platformLabel, platformTextClass } from '@/utils/platformColors'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { afterDrag, arrange, primaryGroup, shiftRows, type Move } from './accountOrder'

const emit = defineEmits<{ close: []; saved: [] }>()
const { t } = useI18n()
const label = (key: string, args: Record<string, string | number> = {}) => t('admin.accounts.order.' + key, args)
const app = useAppStore()
const motion = usePreferredReducedMotion()
const reduceMotion = computed(() => motion.value === 'reduce')
const selected = ref(new Set<number>())
const rows = shallowRef<Row[]>([])
const original = shallowRef<Row[]>([])
const history = shallowRef<{ rows: Row[]; reset: boolean }[]>([])
const reset = ref(false)
const custom = ref(false)
const version = ref(0)
const saving = ref(false)
const loading = ref(true)
const loadFailed = ref(false)
const conflict = ref(false)
const dragged = ref<number>()
const announcement = ref('')
const scrollBox = ref<HTMLElement>()
const request = new AbortController()
const locked = computed(() => loading.value || saving.value || dragged.value != null)
const same = (a: Row[], b: Row[]) => a.length === b.length && a.every((r, i) => r.id === b[i].id)
const dirty = computed(() => reset.value ? custom.value : !same(rows.value, original.value))
const canReset = computed(() => !reset.value && (custom.value || dirty.value))
const moves: Move[] = ['top', 'up', 'down', 'bottom']
const isUp = (action: Move) => action === 'up' || action === 'top'
const iconFor = (action: Move) => ({ up: 'chevronUp', down: 'chevronDown', top: 'arrowUp', bottom: 'arrowDown' } as const)[action]
const state = (row: Row) => row.status === 'error' ? 'error' : row.status !== 'active' ? 'disabled' : row.schedulable ? 'active' : 'paused'
const groupName = (row: Row) => primaryGroup(row)?.name || row.groups[0]?.name || label('none')
const groupDetails = (row: Row) => row.groups.map(g => g.name + (g.fallback ? ' · ' + label('fallback') : '')).join(' / ')

async function load() {
  loading.value = true
  loadFailed.value = false
  conflict.value = false
  try {
    const result = await adminAPI.accounts.getDisplayOrder(request.signal)
    original.value = rows.value = result.items
    version.value = result.version
    custom.value = result.custom
    reset.value = false
    history.value = []
    selected.value.clear()
  } catch {
    if (!request.signal.aborted) loadFailed.value = true
  } finally {
    loading.value = false
  }
}

function stage(next: Row[], resetting = false) {
  if (resetting === reset.value && same(next, rows.value)) return
  history.value = [...history.value.slice(-29), { rows: rows.value, reset: reset.value }]
  reset.value = resetting
  rows.value = next
}
function undo() {
  const previous = history.value.at(-1)
  if (!previous) return
  rows.value = previous.rows
  reset.value = previous.reset
  history.value = history.value.slice(0, -1)
}
function organize(by: 'platform' | 'group' | 'name') {
  stage(arrange(rows.value, by), by === 'name')
  scrollBox.value?.scrollTo?.({ top: 0, behavior: reduceMotion.value ? 'instant' : 'smooth' })
}
function toggleAll() {
  selected.value = selected.value.size === rows.value.length ? new Set() : new Set(rows.value.map(row => row.id))
}
function startDrag(e: { item: HTMLElement }) {
  dragged.value = Number(e.item.dataset.account)
}
function drop(sorted: Row[]) {
  stage(afterDrag(rows.value, sorted, selected.value, dragged.value))
}
async function move(action: Move, id?: number) {
  const ids = id == null ? selected.value : new Set([id])
  const next = shiftRows(rows.value, ids, action)
  stage(next)
  const moved = isUp(action) ? next.find(row => ids.has(row.id)) : [...next].reverse().find(row => ids.has(row.id))
  if (!moved) return
  announcement.value = label('target', { name: moved.name, n: next.indexOf(moved) + 1 })
  await nextTick()
  scrollBox.value?.querySelector<HTMLElement>('[data-account="' + moved.id + '"]')?.scrollIntoView?.({ block: 'nearest' })
}

async function save() {
  if (!dirty.value || locked.value || conflict.value) return
  saving.value = true
  try {
    await adminAPI.accounts.saveDisplayOrder(version.value, reset.value ? [] : rows.value.map(row => row.id), reset.value)
    app.showSuccess(label(reset.value ? 'resetDone' : 'saved'))
    emit('saved')
  } catch (error) {
    if ((error as { status?: number })?.status === 409) conflict.value = true
    else app.showError(label('saveFailed'))
  } finally {
    saving.value = false
  }
}

const warnOnClose = (e: BeforeUnloadEvent) => {
  if (dirty.value) {
    e.preventDefault()
    e.returnValue = true
  }
}
onBeforeRouteLeave(() => !saving.value && (!dirty.value || window.confirm(label('leave'))))
onMounted(() => {
  window.addEventListener('beforeunload', warnOnClose)
  void load()
})
onBeforeUnmount(() => {
  request.abort()
  window.removeEventListener('beforeunload', warnOnClose)
})
</script>

<style scoped>
.order-editor,.order-row.order-float {
  --edge: #e2ebf5;
  --ink: #1c324e;
  --dim: #6b819f;
  --wash: #f5f9fe;
  --panel: #fff;
  --accent: #087aca;
  --tint: #e9f5ff;
}
.order-editor {
  display: flex;
  flex-direction: column;
  height: calc(100dvh - 9rem);
  min-height: 360px;
  gap: 16px;
  color: var(--ink);
  font-size: 14px;
}
.dark .order-editor,.dark .order-row.order-float {
  --edge: #293d56;
  --ink: #e1eaf6;
  --dim: #9aadcb;
  --wash: #18283c;
  --panel: #111e30;
  --accent: #70c7ff;
  --tint: #153350;
}
.order-header,.order-tools,.order-actions,.order-mark,.rank,.identity,.move-strip,.order-tools button,.bulk,.organize,.notice,.state,.grip,.brand {
  display: flex;
  align-items: center;
}
.order-header,.order-tools,.notice { justify-content: space-between; flex-wrap: wrap; gap: 12px }
.order-header {
  padding: 18px 22px;
  border: 1px solid var(--edge);
  border-radius: 18px;
  background: linear-gradient(110deg,var(--tint),var(--panel) 62%);
}
.order-mark,.brand { justify-content: center; flex: none; background: var(--panel); border: 1px solid var(--edge) }
.order-mark { width: 42px; height: 42px; color: var(--accent); border-radius: 14px; box-shadow: 0 4px 12px #214d8510 }
.order-actions { gap: 8px }
.order-actions button { gap: 6px }
.count,.group-label,.fallback { border-radius: 7px; padding: 3px 8px; font-size: 12px }
.count { background: var(--panel); font-weight: 600; color: var(--accent) }
.order-card { display: flex; flex: 1; min-height: 0; flex-direction: column; overflow: hidden; background: var(--panel) }
.order-tools { padding: 12px 18px; border-bottom: 1px solid var(--edge); font-size: 13px }
.order-tools button,.move-strip button {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 5px;
  min-width: 30px;
  min-height: 30px;
  padding: 4px;
  color: var(--dim);
  border-radius: 8px;
  transition: color .14s, background-color .14s;
}
.organize { gap: 6px }
.organize button { padding: 7px 11px; border: 1px solid var(--edge); color: var(--ink) }
.order-tools button:hover:enabled,.move-strip button:hover:enabled,.grip:hover { background: var(--tint); color: var(--accent) }
.order-editor button:disabled { opacity: .36; cursor: not-allowed }
.order-editor button:focus-visible,.order-editor input:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px }
.notice { font-size: 13px; background: #ffefce; color: #965409; border-radius: 12px; padding: 10px 16px }
.bulk { color: var(--accent); margin-left: auto }
.bulk .move-strip { padding-left: 8px; border-left: 1px solid var(--edge) }
.change { font-size: 12px; color: var(--dim) }
.change::before,.state i { display:inline-block; width: 7px; height: 7px; border-radius: 50%; background: currentColor; margin-right: 6px }
.change::before { content: ''; background: #f5aa35 }
.order-grid {
  display: grid;
  grid-template-columns: 20px 78px minmax(130px,1.4fr) minmax(86px,.6fr) minmax(102px,1fr) 83px 134px;
  align-items: center;
  gap: 12px;
  padding: 0 20px;
}
.order-grid input { width: 15px; height: 15px; cursor: pointer; accent-color: #1287d5 }
.order-labels { min-height: 40px; background: var(--wash); font-size: 12px; color: var(--dim); font-weight: 600 }
.order-scroll { overflow-y: auto; overscroll-behavior: contain; min-height: 0; flex: 1; scrollbar-width: thin }
.order-row { -webkit-user-select: none; user-select: none; min-height: 60px; border-top: 1px solid var(--edge); background: var(--panel); transition: background-color .14s }
.order-row:hover { background: var(--wash) }
.order-row.picked,.order-row.order-gap { background: var(--tint) }
.order-row.order-chosen { border-radius: 10px; box-shadow: 0 8px 22px #1f6cb420 }
.order-row.order-gap { box-shadow: inset 0 2px #389feb; color: var(--accent); border-radius: 0 }
.order-row.order-float {
  color: var(--ink);
  background: var(--tint);
  opacity: .96 !important;
  border: 1px solid #6bb6f3;
  border-radius: 10px;
  box-shadow: 0 8px 26px #1f6cb42b;
  font-size: 14px;
}
.rank,.muted,.compact-sub,.state { font-size: 12px; color: var(--dim) }
.rank { gap: 6px; font-variant-numeric: tabular-nums }
.grip { width: 30px; height: 36px; justify-content: center; border-radius: 8px; touch-action: none; -webkit-touch-callout: none; cursor: grab; color: var(--dim) }
.grip:active { cursor: grabbing }
.identity { min-width: 0; gap: 10px }
.brand { width: 32px; height: 32px; border-radius: 10px }
.compact-sub { display: none }
.group-label { background: var(--wash); border: 1px solid var(--edge) }
.fallback { color: #b27314; background: #f7af331f; flex-shrink: 0 }
.state { font-weight: 500 }
.state.active { color: #079d7b }
.state.error { color: #e45457 }
.state.paused { color: #d8931b }
.move-strip { justify-content: center; gap: 2px }
@media(max-width:1200px) {
  .order-grid { grid-template-columns: 18px 63px minmax(110px,1fr) minmax(110px,.85fr) 70px 128px; padding: 0 14px; gap: 8px }
  .platform { display: none }
}
@media(max-width:1023px) {
  .order-editor { height: calc(100dvh - 7rem); gap: 10px }
  .order-header { padding: 13px 14px }
  .order-actions { margin-left: auto }
}
@media(max-width:760px) {
  .order-grid { grid-template-columns: 17px 52px minmax(0,1fr) 68px; gap: 5px; padding: 0 10px }
  .order-row { min-height: 66px }
  .order-grid .platform,.order-grid .group,.order-grid > .state,.order-mark,.order-row [data-move="top"],.order-row [data-move="bottom"],.change { display:none }
  .compact-sub .state { display: inline-flex; font-size: inherit }
  .compact-sub { display:block; font-size: 11px; margin-top: 3px }
  .rank { gap: 0 }
  .grip { height: 44px }
  .identity { gap: 6px; font-size: 13px }
  .brand { width: 25px; height: 25px; border-radius: 8px }
  .order-tools { gap: 8px; padding: 9px 10px; font-size: 12px }
  .organize { width: 100%; gap: 4px }
  .organize button { flex: auto; padding: 7px 2px; gap: 3px }
  .order-actions { width: 100%; gap: 6px }
  .order-actions button { flex: auto; padding: 8px 4px; font-size: 12px }
  .order-actions button:first-child svg { display: none }
  .move-strip button { min-height: 36px; min-width: 32px }
  .order-header { gap: 9px }
  .order-labels { min-height: 32px }
}
@media(max-width:415px) {
  .identity .brand { display:none }
  .organize button svg { display:none }
}
</style>
