<template>
  <div ref="menu" data-test="key-group-menu">
    <header class="sticky top-0 z-10 border-b border-gray-200 bg-white px-4 py-3 dark:border-dark-700 dark:bg-dark-800">
      <div class="flex items-center gap-2">
        <button
          v-if="pane !== 'routes'"
          type="button"
          data-test="back-to-key-routes"
          class="btn btn-secondary btn-sm h-9 w-9 shrink-0 !p-0"
          :disabled="saving"
          :aria-label="t('keys.routing.backToGroups')"
          :title="t('keys.routing.backToGroups')"
          @click="backToRoutes"
        >
          <Icon name="chevronLeft" size="sm" aria-hidden="true" />
        </button>
        <div class="min-w-0 flex-1">
          <h2 id="key-group-menu-title" ref="heading" tabindex="-1" class="truncate text-base font-semibold text-gray-900 focus:outline-none dark:text-gray-100" :title="activeRoute?.label">
            {{ title }}
          </h2>
          <p v-if="activeRoute" aria-live="polite" class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">
            {{ t('keys.routing.priority', { order: activeRoute.index + 1 }) }}
          </p>
          <p v-else class="mt-0.5 truncate text-xs text-gray-500 dark:text-gray-400" :title="keyName">{{ keyName }}</p>
        </div>
        <button
          v-if="pane === 'routes'"
          ref="addButton"
          type="button"
          class="btn btn-secondary btn-sm shrink-0 gap-1.5"
          data-test="open-key-group-picker"
          :disabled="saving || availableOptions.length === 0 || modelValue.length >= MAX_KEY_GROUPS"
          @click="openPicker"
        >
          <Icon name="plus" size="sm" aria-hidden="true" />
          {{ t('keys.routing.addGroup') }}
        </button>
      </div>
      <label v-if="pane === 'add'" class="mt-3 flex h-9 items-center gap-2 rounded-lg border border-gray-200 bg-gray-50 px-3 focus-within:border-primary-500 dark:border-dark-600 dark:bg-dark-900">
        <Icon name="search" size="sm" class="shrink-0 text-gray-400" aria-hidden="true" />
        <input
          v-model="searchText"
          type="search"
          autocomplete="off"
          data-test="key-group-search"
          class="min-w-0 flex-1 bg-transparent text-sm text-gray-900 outline-none placeholder:text-gray-500 dark:text-gray-100 dark:placeholder:text-dark-400"
          :aria-label="t('keys.searchGroup')"
          :placeholder="t('keys.searchGroup')"
          :disabled="saving"
        />
      </label>
    </header>

    <div class="px-4 py-3">
      <section v-if="pane === 'routes'" aria-labelledby="key-route-order-title">
        <div class="mb-2 flex items-center justify-between gap-3">
          <h3 id="key-route-order-title" class="text-xs font-semibold text-gray-600 dark:text-gray-300">{{ t('keys.routing.selectedGroups') }}</h3>
          <span class="text-xs tabular-nums text-gray-500 dark:text-gray-400" :aria-label="selectionCount">{{ modelValue.length }}/{{ MAX_KEY_GROUPS }}</span>
        </div>
        <ol v-if="routes.length" role="list" class="divide-y divide-gray-100 rounded-lg border border-gray-200 dark:divide-dark-700 dark:border-dark-700">
          <li v-for="route in routes" :key="route.id" :data-route-id="route.id">
            <button type="button" class="key-group-menu-row" :disabled="saving" @click="openRoute(route.id)">
              <span
                class="flex h-6 w-6 shrink-0 items-center justify-center rounded-md text-xs font-semibold tabular-nums"
                :class="route.index === 0 ? 'bg-primary-50 text-primary-700 dark:bg-primary-900/50 dark:text-primary-200' : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'"
                :aria-label="t('keys.routing.priority', { order: route.index + 1 })"
              >{{ route.index + 1 }}</span>
              <PlatformIcon v-if="route.option" :platform="route.option.platform" class="shrink-0 text-gray-500 dark:text-gray-400" aria-hidden="true" />
              <span class="min-w-0 flex-1">
                <span class="block truncate font-medium" :title="route.label">{{ route.label }}</span>
                <span v-if="route.option?.description" class="mt-0.5 block truncate text-xs text-gray-500 dark:text-gray-400">{{ route.option.description }}</span>
              </span>
              <span v-if="route.rate" class="shrink-0 text-xs tabular-nums text-gray-600 dark:text-gray-300">{{ route.rate }}</span>
              <Icon name="chevronRight" size="xs" class="shrink-0 text-gray-400" aria-hidden="true" />
            </button>
          </li>
        </ol>
        <p v-else class="rounded-lg border border-dashed border-gray-200 px-3 py-3 text-sm leading-5 text-gray-500 dark:border-dark-600 dark:text-gray-400">
          {{ t('keys.routing.emptySelection') }}
        </p>
        <p v-if="routes.length" class="mt-3 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('keys.routing.billingHint') }}</p>
      </section>

      <div v-else-if="pane === 'add'">
        <p aria-live="polite" class="mb-2 text-xs text-gray-500 dark:text-gray-400">{{ selectionCount }}</p>
        <ul v-if="matchingOptions.length && modelValue.length < MAX_KEY_GROUPS" role="list" class="divide-y divide-gray-100 rounded-lg border border-gray-200 dark:divide-dark-700 dark:border-dark-700">
          <li v-for="option in matchingOptions" :key="option.value">
            <button
              type="button"
              class="key-group-menu-row"
              :data-group-id="option.value"
              :disabled="saving"
              @click="addRoute(option.value)"
            >
              <PlatformIcon :platform="option.platform" class="shrink-0 text-gray-500 dark:text-gray-400" aria-hidden="true" />
              <span class="min-w-0 flex-1">
                <span class="block truncate font-medium" :title="option.label">{{ option.label }}</span>
                <span v-if="option.description" class="mt-0.5 block truncate text-xs text-gray-500 dark:text-gray-400">{{ option.description }}</span>
              </span>
              <span v-if="rateLabel(option)" class="shrink-0 text-xs tabular-nums text-gray-600 dark:text-gray-300">{{ rateLabel(option) }}</span>
              <Icon name="plus" size="sm" class="shrink-0 text-primary-600 dark:text-primary-300" aria-hidden="true" />
            </button>
          </li>
        </ul>
        <p v-else-if="modelValue.length < MAX_KEY_GROUPS" class="py-3 text-center text-sm text-gray-500 dark:text-gray-400">
          {{ t(availableOptions.length ? 'keys.noGroupFound' : 'keys.routing.noMoreGroups') }}
        </p>
      </div>

      <div v-else-if="activeRoute" data-test="key-group-details" class="space-y-3">
        <p v-if="activeRoute.option?.description" class="whitespace-pre-line text-sm leading-5 text-gray-600 [overflow-wrap:anywhere] dark:text-gray-300">{{ activeRoute.option.description }}</p>
        <dl v-if="activeRoute.option" class="space-y-2 rounded-lg bg-gray-50 px-3 py-2.5 text-sm dark:bg-dark-900/70">
          <div v-if="activeRoute.option.subscriptionType" class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
            <dt>{{ t('keys.routing.billingMode') }}</dt>
            <dd>{{ t(activeRoute.option.subscriptionType === 'subscription' ? 'groups.subscription' : 'keys.routing.usageBilling') }}</dd>
          </div>
          <div v-if="activeRoute.rate && activeRoute.option.subscriptionType !== 'subscription'" class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
            <dt>{{ t('keys.routing.effectiveRate') }}</dt>
            <dd class="tabular-nums">{{ activeRoute.rate }}</dd>
          </div>
          <div v-if="peakWindow" class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
            <dt>{{ t('keys.routing.peakRate') }}</dt>
            <dd class="tabular-nums">{{ peakWindow }}</dd>
          </div>
          <div v-if="activeRoute.option.allowImageGeneration !== undefined" class="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5">
            <dt>{{ t('keys.routing.imageGeneration') }}</dt>
            <dd>{{ t(activeRoute.option.allowImageGeneration ? 'common.enabled' : 'common.disabled') }}</dd>
          </div>
        </dl>
        <p v-else class="text-sm text-gray-500 dark:text-gray-400">{{ t('keys.routing.detailsUnavailable') }}</p>

        <div class="divide-y divide-gray-100 rounded-lg border border-gray-200 dark:divide-dark-700 dark:border-dark-700">
          <button v-if="activeRoute.index > 0" type="button" class="key-group-menu-action" data-test="make-key-group-primary" :disabled="saving" @click="moveRoute(0)">
            <Icon name="checkCircle" size="sm" class="text-primary-600 dark:text-primary-300" aria-hidden="true" />
            {{ t('keys.routing.setPrimary') }}
          </button>
          <button v-if="activeRoute.index > 1" type="button" class="key-group-menu-action" data-test="move-key-group-up" :disabled="saving" @click="moveRoute(activeRoute.index - 1)">
            <Icon name="arrowUp" size="sm" class="text-gray-500 dark:text-gray-400" aria-hidden="true" />
            {{ t('keys.routing.moveUp') }}
          </button>
          <button v-if="activeRoute.index < modelValue.length - 1" type="button" class="key-group-menu-action" data-test="move-key-group-down" :disabled="saving" @click="moveRoute(activeRoute.index + 1)">
            <Icon name="arrowDown" size="sm" class="text-gray-500 dark:text-gray-400" aria-hidden="true" />
            {{ t('keys.routing.moveDown') }}
          </button>
          <button type="button" class="key-group-menu-action !text-rose-600 dark:!text-rose-300" data-test="remove-key-group" :disabled="saving" @click="removeRoute">
            <Icon name="trash" size="sm" aria-hidden="true" />
            {{ t('common.remove') }}
          </button>
        </div>
      </div>
    </div>

    <footer class="sticky bottom-0 z-10 border-t border-gray-200 bg-white px-4 py-2.5 dark:border-dark-700 dark:bg-dark-800">
      <p v-if="saveFailed" role="alert" class="mb-2 text-sm text-rose-600 dark:text-rose-300">{{ t('keys.failedToChangeGroup') }}</p>
      <div class="flex flex-wrap justify-end gap-2">
        <button type="button" class="btn btn-secondary btn-sm" :disabled="saving" @click="emit('cancel')">{{ t('common.cancel') }}</button>
        <button type="button" class="btn btn-primary btn-sm gap-1.5" data-test="save-group-routes" :disabled="saving || !canSave" @click="emit('save')">
          <Icon v-if="saving" name="refresh" size="sm" class="animate-spin" aria-hidden="true" />
          {{ t(saving ? 'common.saving' : 'keys.routing.save') }}
        </button>
      </div>
    </footer>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { MAX_KEY_GROUPS, keyGroupRateLabel, moveKeyGroup, searchKeyGroupOptions, type OrderedGroupOption } from '@/utils/orderedKeyGroups'
import { formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'

const props = defineProps<{
  keyName: string
  modelValue: number[]
  options: OrderedGroupOption[]
  retainedGroup?: OrderedGroupOption
  serverUtcOffset?: string | null
  saving: boolean
  canSave: boolean
  saveFailed: boolean
}>()

const emit = defineEmits<{
  'update:modelValue': [value: number[]]
  save: []
  cancel: []
}>()

const { t } = useI18n()
const pane = ref<'routes' | 'add' | number>('routes')
const searchText = ref('')
const menu = ref<HTMLElement | null>(null)
const heading = ref<HTMLElement | null>(null)
const addButton = ref<HTMLButtonElement | null>(null)

const rateLabel = (option?: OrderedGroupOption) => keyGroupRateLabel(option, t('groups.subscription'))

const optionsById = computed(() => new Map(props.options.map(option => [option.value, option])))
const routes = computed(() => props.modelValue.map((id, index) => {
  const option = optionsById.value.get(id) ?? (props.retainedGroup?.value === id ? props.retainedGroup : undefined)
  return { id, index, option, label: option?.label ?? `#${id}`, rate: rateLabel(option) }
}))
const availableOptions = computed(() => props.options.filter(option => !props.modelValue.includes(option.value)))
const matchingOptions = computed(() => searchKeyGroupOptions(availableOptions.value, searchText.value))
const activeRoute = computed(() => routes.value.find(route => route.id === pane.value))
const title = computed(() => activeRoute.value?.label ?? t(pane.value === 'add' ? 'keys.routing.addGroup' : 'keys.routing.editTitle'))
const selectionCount = computed(() => t('keys.routing.selectedCount', { count: props.modelValue.length }))
const peakWindow = computed(() => {
  const option = activeRoute.value?.option
  return formatPeakRateWindow({
    peak_rate_enabled: option?.peakRateEnabled,
    peak_start: option?.peakStart,
    peak_end: option?.peakEnd,
    peak_rate_multiplier: option?.peakRateMultiplier,
  }, serverTimezoneLabel(props.serverUtcOffset))
})

let focusFrame = 0
onMounted(() => {
  focusFrame = window.requestAnimationFrame(() => heading.value?.focus({ preventScroll: true }))
})
onBeforeUnmount(() => window.cancelAnimationFrame(focusFrame))

async function showPane(nextPane: typeof pane.value, returnTo?: typeof pane.value) {
  pane.value = nextPane
  await nextTick()
  const panel = menu.value?.parentElement
  if (panel) panel.scrollTop = 0
  const previousButton = typeof returnTo === 'number'
    ? menu.value?.querySelector<HTMLButtonElement>(`[data-route-id="${returnTo}"] button`)
    : returnTo === 'add' && !addButton.value?.disabled ? addButton.value : null
  if (previousButton) previousButton.focus()
  else heading.value?.focus({ preventScroll: true })
}

function openPicker() {
  searchText.value = ''
  void showPane('add')
}

function openRoute(id: number) {
  void showPane(id)
}

function backToRoutes() {
  void showPane('routes', pane.value)
}

async function addRoute(id: number) {
  const index = matchingOptions.value.findIndex(option => option.value === id)
  if (props.saving || index < 0 || props.modelValue.length >= MAX_KEY_GROUPS) return
  emit('update:modelValue', [...props.modelValue, id])
  await nextTick()
  const remaining = matchingOptions.value
  const next = remaining[index] ?? remaining[remaining.length - 1]
  const nextButton = next && menu.value?.querySelector<HTMLButtonElement>(`[data-group-id="${next.value}"]`)
  if (nextButton) nextButton.focus()
  else heading.value?.focus({ preventScroll: true })
}

async function moveRoute(to: number) {
  const route = activeRoute.value
  if (props.saving || !route) return
  const next = moveKeyGroup(props.modelValue, route.index, to)
  if (!next) return
  emit('update:modelValue', next)
  await nextTick()
  if (!menu.value?.contains(document.activeElement)) heading.value?.focus({ preventScroll: true })
}

function removeRoute() {
  const route = activeRoute.value
  if (props.saving || !route) return
  emit('update:modelValue', props.modelValue.filter(id => id !== route.id))
  void showPane('routes')
}
</script>

<style scoped>
.key-group-menu-row,
.key-group-menu-action {
  @apply flex min-h-11 w-full min-w-0 items-center gap-2.5 rounded-md px-2.5 py-2 text-left text-sm text-gray-900 transition-colors hover:bg-gray-50 focus-visible:outline focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-primary-500 disabled:cursor-not-allowed disabled:opacity-50 dark:text-gray-100 dark:hover:bg-dark-700/70;
}

.key-group-menu-action {
  @apply font-medium;
}

dt {
  @apply text-gray-500 dark:text-gray-400;
}

dd {
  @apply font-medium text-gray-900 dark:text-gray-100;
}
</style>
