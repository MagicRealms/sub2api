<template>
  <BaseDialog
    :show="show"
    :title="t('keys.routing.editTitle')"
    width="wide"
    :body-scroll="false"
    :close-on-escape="!saving"
    :show-close-button="!saving"
    @close="emit('close')"
  >
    <div data-test="key-group-dialog" class="grid min-h-0 flex-1 grid-cols-1 grid-rows-[auto_minmax(0,1fr)]" :aria-busy="saving">
      <p class="mb-2 truncate text-sm font-medium text-gray-600 dark:text-gray-300" :title="keyName">{{ keyName }}</p>

      <div class="col-start-1 row-start-2 flex min-h-0 flex-col" :class="detailId !== null && 'opacity-0'" :inert="detailId !== null">
        <div class="mb-3 grid shrink-0 grid-cols-2 gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-900 md:hidden">
          <button type="button" class="key-group-section" :aria-pressed="section === 'routes'" aria-controls="key-group-routes" data-test="view-key-group-routes" @click="section = 'routes'">
            {{ t('keys.routing.selectedGroups') }} <span class="ml-1 tabular-nums">{{ modelValue.length }}</span>
          </button>
          <button type="button" class="key-group-section" :aria-pressed="section === 'add'" aria-controls="key-group-options" data-test="view-key-group-options" @click="section = 'add'">
            {{ t('keys.routing.addGroup') }}
          </button>
        </div>

        <div class="grid min-h-0 flex-1 grid-cols-1 grid-rows-[minmax(0,1fr)] gap-6 md:grid-cols-[minmax(0,1fr)_minmax(0,1.1fr)]">
          <section id="key-group-routes" class="key-group-routes col-start-1 row-start-1 min-w-0 overflow-y-auto overscroll-contain" :class="section !== 'routes' && 'invisible md:visible'" aria-labelledby="key-group-routes-title">
            <div class="mb-3 flex items-center justify-between gap-2">
              <h4 id="key-group-routes-title" class="text-sm font-semibold text-gray-900 dark:text-white">{{ t('keys.routing.selectedGroups') }}</h4>
              <span class="text-xs tabular-nums text-gray-500 dark:text-gray-400" :aria-label="t('keys.routing.selectedCount', { count: modelValue.length })">{{ modelValue.length }}/{{ MAX_KEY_GROUPS }}</span>
            </div>
            <ol v-if="routes.length" role="list" class="divide-y divide-gray-100 overflow-clip rounded-xl border border-gray-200 dark:divide-dark-700 dark:border-dark-700">
              <li v-for="route in routes" :key="route.id" :data-route-id="route.id" class="flex min-w-0 items-center gap-1.5 p-2">
                <span class="key-group-rank" :class="route.index === 0 && 'is-primary'" :aria-label="t('keys.routing.priority', { order: route.index + 1 })">{{ route.index + 1 }}</span>
                <button type="button" class="key-group-description" data-test="show-key-group-details" :title="route.label" :disabled="saving" @click="showDetails(route.id, $event)">
                  <span class="flex min-w-0 items-center gap-1.5">
                    <PlatformIcon v-if="route.option" :platform="route.option.platform" size="xs" aria-hidden="true" />
                    <span class="truncate">{{ route.label }}</span>
                  </span>
                  <span v-if="route.index === 0 || route.rate" class="mt-0.5 flex flex-wrap items-center gap-x-2 text-xs font-normal text-gray-500 dark:text-gray-400">
                    <span v-if="route.index === 0" class="text-primary-700 dark:text-primary-300">{{ t('keys.routing.primary') }}</span>
                    <span v-if="route.rate" class="tabular-nums">{{ route.rate }}</span>
                  </span>
                </button>
                <div class="flex shrink-0 items-center">
                  <button type="button" class="key-group-action" data-test="move-key-group-up" :disabled="saving || route.index === 0" :aria-label="`${t('keys.routing.moveUp')} · ${route.label}`" :title="t('keys.routing.moveUp')" @click="reorder(route.id, route.index - 1)">
                    <Icon name="arrowUp" size="sm" aria-hidden="true" />
                  </button>
                  <button type="button" class="key-group-action" data-test="move-key-group-down" :disabled="saving || route.index === modelValue.length - 1" :aria-label="`${t('keys.routing.moveDown')} · ${route.label}`" :title="t('keys.routing.moveDown')" @click="reorder(route.id, route.index + 1)">
                    <Icon name="arrowDown" size="sm" aria-hidden="true" />
                  </button>
                  <button type="button" class="key-group-action key-group-remove" data-test="remove-key-group" :disabled="saving" :aria-label="`${t('common.remove')} · ${route.label}`" :title="t('common.remove')" @click="removeRoute(route.id)">
                    <Icon name="trash" size="sm" aria-hidden="true" />
                  </button>
                </div>
              </li>
            </ol>
            <p v-else class="rounded-xl border border-dashed border-gray-200 px-3 py-4 text-sm leading-5 text-gray-500 dark:border-dark-600 dark:text-gray-400">{{ t('keys.routing.emptySelection') }}</p>
            <slot name="linked" />
            <p v-if="routes.length" class="mt-3 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('keys.routing.billingHint') }}</p>
          </section>

          <section id="key-group-options" class="key-group-options col-start-1 row-start-1 flex min-h-0 min-w-0 flex-col md:col-start-2" :class="section !== 'add' && 'invisible md:visible'" aria-labelledby="key-group-options-title">
            <div class="shrink-0">
              <div class="mb-2 flex items-center justify-between gap-2">
                <h4 id="key-group-options-title" class="shrink-0 text-sm font-semibold text-gray-900 dark:text-white">{{ t('keys.routing.addGroup') }}</h4>
                <span :role="atLimit ? 'status' : undefined" class="min-w-0 truncate text-xs text-gray-500 dark:text-gray-400">{{ t(atLimit ? 'keys.routing.limitReached' : 'keys.routing.addHint', { count: MAX_KEY_GROUPS }) }}</span>
              </div>
              <fieldset class="mb-2 grid min-w-0 grid-cols-2 gap-2">
                <legend class="sr-only">{{ t('keys.providerLabel') }}</legend>
                <label v-for="category in categories" :key="category.provider" class="min-w-0">
                  <input type="radio" class="peer sr-only" name="key-group-provider" :value="category.provider" :checked="activeProvider === category.provider" :disabled="saving" @change="chooseProvider(category.provider)" />
                  <span class="key-group-category">
                    <span class="flex h-7 w-7 shrink-0 items-center justify-center rounded-md" :class="platformBadgeLightClass(KEY_GROUP_PROVIDER_ICONS[category.provider][0])" aria-hidden="true">
                      <PlatformIcon :platform="KEY_GROUP_PROVIDER_ICONS[category.provider][0]" size="sm" />
                    </span>
                    <span class="min-w-0 flex-1 break-words">{{ t(`keys.providers.${category.provider}`) }}</span>
                    <span class="shrink-0 text-xs font-normal tabular-nums text-gray-500 dark:text-gray-400" aria-hidden="true">{{ category.options.length }}</span>
                  </span>
                </label>
              </fieldset>
              <label class="key-group-search">
                <Icon name="search" size="sm" class="shrink-0 text-gray-500 dark:text-gray-400" aria-hidden="true" />
                <input v-model="searchText" type="search" autocomplete="off" data-test="key-group-search" class="min-w-0 flex-1 bg-transparent text-sm text-gray-900 outline-none placeholder:text-gray-500 dark:text-gray-100 dark:placeholder:text-dark-400" :aria-label="t('keys.searchGroup')" :placeholder="t('keys.searchGroup')" :disabled="saving" />
              </label>
            </div>
            <div ref="optionResults" class="key-group-results min-h-0 overflow-y-auto overscroll-contain rounded-xl">
              <ul v-if="filteredOptions.length" role="list" class="divide-y divide-gray-100 overflow-clip rounded-xl border border-gray-200 dark:divide-dark-700 dark:border-dark-700">
                <li v-for="option in filteredOptions" :key="option.value" :data-group-id="option.value" class="key-group-option flex min-w-0 items-center gap-2 px-2">
                  <PlatformIcon :platform="option.platform" class="shrink-0 text-gray-500 dark:text-gray-400" aria-hidden="true" />
                  <button type="button" class="key-group-description" data-test="show-key-group-details" :title="option.label" :disabled="saving" @click="showDetails(option.value, $event)">
                    <span class="block truncate">{{ option.label }}</span>
                    <span v-if="option.allowImageGeneration || option.description" class="mt-0.5 flex min-w-0 items-center gap-1.5 text-xs font-normal text-gray-500 dark:text-gray-400">
                      <span v-if="option.allowImageGeneration" class="shrink-0 font-medium text-primary-700 dark:text-primary-300">{{ t('keys.routing.imageCapable') }}</span>
                      <span v-if="option.description" class="truncate">{{ option.description }}</span>
                    </span>
                  </button>
                  <span v-if="rateLabel(option)" class="shrink-0 text-xs tabular-nums text-gray-600 dark:text-gray-300">{{ rateLabel(option) }}</span>
                  <span v-if="selectedIds.has(option.value)" class="key-group-added" data-test="key-group-added">
                    <Icon name="check" size="xs" aria-hidden="true" /> {{ t('keys.routing.added') }}
                  </span>
                  <button v-else type="button" class="btn btn-secondary btn-sm shrink-0 gap-1" data-test="add-key-group" :aria-label="`${t('common.add')} · ${option.label}`" :disabled="saving || atLimit" @click="addOption(option.value)">
                    <Icon name="plus" size="xs" aria-hidden="true" /> {{ t('common.add') }}
                  </button>
                </li>
              </ul>
              <p v-else class="rounded-xl border border-dashed border-gray-200 px-3 py-4 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-gray-400">
                {{ t(categoryOptions.length ? 'keys.noGroupFound' : 'keys.routing.emptyCategory') }}
              </p>
            </div>
          </section>
        </div>
      </div>

      <div v-if="detailId !== null" class="key-group-details col-start-1 row-start-2 min-h-0 space-y-4 overflow-y-auto overscroll-contain" data-test="key-group-details">
        <button type="button" class="btn btn-secondary btn-sm gap-1.5" data-test="back-to-key-groups" :disabled="saving" @click="closeDetails">
          <Icon name="chevronLeft" size="sm" aria-hidden="true" /> {{ t('keys.routing.backToGroups') }}
        </button>
        <div>
          <h4 ref="detailHeading" tabindex="-1" class="text-base font-semibold text-gray-900 outline-none [overflow-wrap:anywhere] dark:text-white">{{ detailOption?.label ?? `#${detailId}` }}</h4>
          <p v-if="detailIndex >= 0" aria-live="polite" class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('keys.routing.priority', { order: detailIndex + 1 }) }}</p>
          <p v-if="detailOption?.description" class="mt-2 whitespace-pre-line text-sm leading-6 text-gray-600 [overflow-wrap:anywhere] dark:text-gray-300">{{ detailOption.description }}</p>
        </div>
        <dl v-if="detailOption" class="key-group-facts">
          <div v-if="detailOption.subscriptionType"><dt>{{ t('keys.routing.billingMode') }}</dt><dd>{{ t(detailOption.subscriptionType === 'subscription' ? 'groups.subscription' : 'keys.routing.usageBilling') }}</dd></div>
          <div v-if="detailRate && detailOption.subscriptionType !== 'subscription'"><dt>{{ t('keys.routing.effectiveRate') }}</dt><dd class="tabular-nums">{{ detailRate }}</dd></div>
          <div v-if="peakWindow"><dt>{{ t('keys.routing.peakRate') }}</dt><dd class="tabular-nums">{{ peakWindow }}</dd></div>
          <div v-if="detailOption.allowImageGeneration !== undefined"><dt>{{ t('keys.routing.imageGeneration') }}</dt><dd>{{ t(detailOption.allowImageGeneration ? 'common.enabled' : 'common.disabled') }}</dd></div>
        </dl>
        <p v-else class="text-sm text-gray-500 dark:text-gray-400">{{ t('keys.routing.detailsUnavailable') }}</p>
        <button v-if="detailIndex > 0" type="button" class="btn btn-secondary" data-test="make-key-group-primary" :disabled="saving" @click="setPrimary">
          <Icon name="checkCircle" size="sm" aria-hidden="true" /> {{ t('keys.routing.setPrimary') }}
        </button>
        <button v-else-if="detailIndex < 0 && availableById.has(detailId)" type="button" class="btn btn-secondary" :disabled="saving || atLimit" :title="atLimit ? t('keys.routing.limitReached', { count: MAX_KEY_GROUPS }) : undefined" @click="addFromDetails">
          <Icon name="plus" size="sm" aria-hidden="true" /> {{ t('keys.routing.addGroup') }}
        </button>
      </div>
    </div>

    <template #footer>
      <div class="w-full" :aria-busy="saving">
        <p v-if="saveFailed" role="alert" class="mb-2 text-sm text-rose-600 dark:text-rose-300">{{ t('keys.failedToChangeGroup') }}</p>
        <div class="flex flex-wrap justify-end gap-2">
          <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</button>
          <button type="button" class="btn btn-primary" data-test="save-group-routes" :disabled="saving || !canSave" @click="emit('save')">
            <Icon v-if="saving" name="refresh" size="sm" class="animate-spin" aria-hidden="true" />
            {{ t(saving ? 'common.saving' : 'keys.routing.save') }}
          </button>
        </div>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { getKeyGroupProvider, KEY_GROUP_PROVIDER_ICONS, KEY_GROUP_PROVIDERS, type KeyGroupProvider } from '@/utils/keyGroupProviders'
import { MAX_KEY_GROUPS, keyGroupRateLabel, moveKeyGroup, searchKeyGroupOptions, type OrderedGroupOption } from '@/utils/orderedKeyGroups'
import { formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { platformBadgeLightClass } from '@/utils/platformColors'

const props = defineProps<{
  show: boolean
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
  close: []
}>()

const { t } = useI18n()
const section = ref<'routes' | 'add'>('routes')
const provider = ref<KeyGroupProvider | null>(null)
const searchText = ref('')
const detailId = ref<number | null>(null)
const optionResults = ref<HTMLElement | null>(null)
const detailHeading = ref<HTMLElement | null>(null)
let detailTrigger: HTMLButtonElement | null = null

const selectedIds = computed(() => new Set(props.modelValue))
const atLimit = computed(() => props.modelValue.length >= MAX_KEY_GROUPS)
const rateLabel = (option?: OrderedGroupOption) => keyGroupRateLabel(option, t('groups.subscription'))
const availableById = computed(() => new Map(props.options.map(option => [option.value, option])))

function groupOption(id: number) {
  return availableById.value.get(id) ?? (props.retainedGroup?.value === id ? props.retainedGroup : undefined)
}

const routes = computed(() => props.modelValue.map((id, index) => {
  const option = groupOption(id)
  return { id, index, option, label: option?.label ?? `#${id}`, rate: rateLabel(option) }
}))
const categories = computed(() => KEY_GROUP_PROVIDERS.map(provider => ({
  provider,
  options: props.options.filter(option => getKeyGroupProvider(option.platform) === provider),
})))
const activeProvider = computed(() => {
  if (provider.value) return provider.value
  const primary = routes.value[0]?.option
  const preferred = primary && getKeyGroupProvider(primary.platform)
  return categories.value.find(category => category.provider === preferred && category.options.length)?.provider ??
    categories.value.find(category => category.options.length)?.provider ?? 'openai'
})
const categoryOptions = computed(() => categories.value.find(category => category.provider === activeProvider.value)?.options ?? [])
const filteredOptions = computed(() => searchKeyGroupOptions(categoryOptions.value, searchText.value))

const detailIndex = computed(() => detailId.value === null ? -1 : props.modelValue.indexOf(detailId.value))
const detailOption = computed(() => detailId.value === null ? undefined : groupOption(detailId.value))
const detailRate = computed(() => rateLabel(detailOption.value))
const peakWindow = computed(() => {
  const option = detailOption.value
  return formatPeakRateWindow({
    peak_rate_enabled: option?.peakRateEnabled,
    peak_start: option?.peakStart,
    peak_end: option?.peakEnd,
    peak_rate_multiplier: option?.peakRateMultiplier,
  }, serverTimezoneLabel(props.serverUtcOffset))
})

watch(() => props.show, (show) => {
  if (!show) return
  section.value = 'routes'
  provider.value = null
  searchText.value = ''
  detailId.value = null
  detailTrigger = null
})

watch([activeProvider, searchText], () => {
  if (optionResults.value) optionResults.value.scrollTop = 0
}, { flush: 'post' })

function chooseProvider(category: KeyGroupProvider) {
  provider.value = category
  searchText.value = ''
}

async function showDetails(id: number, event: MouseEvent) {
  detailTrigger = event.currentTarget as HTMLButtonElement
  detailId.value = id
  await nextTick()
  detailHeading.value?.focus()
}

async function closeDetails() {
  detailId.value = null
  await nextTick()
  detailTrigger?.focus()
  detailTrigger = null
}

function changeRoutes(ids: number[]) {
  provider.value ??= activeProvider.value
  emit('update:modelValue', ids)
}

function addRoute(id: number) {
  if (props.saving || atLimit.value || selectedIds.value.has(id) || !availableById.value.has(id)) return
  changeRoutes([...props.modelValue, id])
}

async function addOption(id: number) {
  addRoute(id)
  await nextTick()
  optionResults.value?.querySelector<HTMLButtonElement>(`[data-group-id="${id}"] [data-test="show-key-group-details"]`)?.focus({ preventScroll: true })
}

function reorder(id: number, to: number) {
  if (props.saving) return
  const next = moveKeyGroup(props.modelValue, props.modelValue.indexOf(id), to)
  if (next) changeRoutes(next)
}

function removeRoute(id: number) {
  if (!props.saving) changeRoutes(props.modelValue.filter(value => value !== id))
}

async function setPrimary() {
  if (detailId.value === null) return
  reorder(detailId.value, 0)
  await nextTick()
  detailHeading.value?.focus()
}

async function addFromDetails() {
  if (detailId.value === null) return
  addRoute(detailId.value)
  await closeDetails()
}
</script>

<style scoped>
.key-group-options {
  --key-group-row-height: 3.5rem;
  --key-group-results-height: calc(4 * var(--key-group-row-height) + 2px);
}

.key-group-results {
  block-size: var(--key-group-results-height);
  scrollbar-gutter: stable;
}

.key-group-option {
  block-size: var(--key-group-row-height);
}

/* Only the available groups column sets the height of the shared grid row. */
.key-group-routes,
.key-group-details {
  contain: size;
}

.key-group-routes {
  scrollbar-width: none;
}

.key-group-routes::-webkit-scrollbar {
  display: none;
}

/* A short window scrolls the controls and results together. */
@media (max-height: 33rem) {
  .key-group-options {
    @apply overflow-y-auto overscroll-contain;
    scrollbar-gutter: stable;
  }

  .key-group-results {
    @apply shrink-0 overflow-visible;
    block-size: auto;
    min-block-size: var(--key-group-results-height);
    scrollbar-gutter: auto;
  }
}

.key-group-section {
  @apply rounded-lg px-2 py-2 text-sm font-medium text-gray-600 focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500 dark:text-gray-300;
}

.key-group-section[aria-pressed='true'] {
  @apply bg-white text-primary-700 shadow-sm dark:bg-dark-700 dark:text-primary-300;
}

.key-group-rank {
  @apply flex h-6 w-6 shrink-0 items-center justify-center rounded-md bg-gray-100 text-xs font-semibold tabular-nums text-gray-600 dark:bg-dark-700 dark:text-gray-300;
}

.key-group-rank.is-primary {
  @apply bg-primary-50 text-primary-700 dark:bg-primary-900/50 dark:text-primary-200;
}

.key-group-description {
  @apply min-w-0 flex-1 rounded-md px-1 py-1.5 text-left text-sm font-medium text-gray-900 hover:bg-gray-50 hover:text-primary-700 focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500 dark:text-gray-100 dark:hover:bg-dark-700/70 dark:hover:text-primary-300;
}

.key-group-action {
  @apply flex h-8 w-8 items-center justify-center rounded-md text-gray-500 transition-colors hover:bg-gray-100 hover:text-primary-700 focus-visible:outline focus-visible:outline-2 focus-visible:outline-primary-500 disabled:cursor-not-allowed disabled:opacity-35 dark:text-gray-400 dark:hover:bg-dark-700 dark:hover:text-primary-300;
}

.key-group-remove {
  @apply hover:bg-rose-50 hover:text-rose-600 dark:hover:bg-rose-950/40 dark:hover:text-rose-300;
}

.key-group-category {
  @apply flex h-full cursor-pointer items-center gap-1.5 rounded-lg border border-gray-200 bg-white px-2 py-1.5 text-sm font-semibold text-gray-800 transition-colors hover:border-primary-300 peer-checked:border-primary-500 peer-checked:bg-primary-50/70 peer-checked:ring-1 peer-checked:ring-primary-500 peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary-500 peer-disabled:opacity-50 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-100 dark:peer-checked:border-primary-500 dark:peer-checked:bg-primary-500/10;
}

.key-group-search {
  @apply mb-2 flex h-9 items-center gap-2 rounded-lg border border-gray-200 bg-gray-50 px-3 focus-within:border-primary-500 dark:border-dark-600 dark:bg-dark-900;
}

.key-group-added {
  @apply inline-flex shrink-0 items-center gap-1 rounded-lg bg-primary-50 px-2.5 py-1.5 text-xs font-medium text-primary-700 dark:bg-primary-900/40 dark:text-primary-300;
}

.key-group-facts {
  @apply grid gap-3 rounded-xl bg-gray-50 p-4 text-sm dark:bg-dark-900/70 sm:grid-cols-2;
}

.key-group-facts dt {
  @apply text-gray-500 dark:text-gray-400;
}

.key-group-facts dd {
  @apply mt-1 font-medium text-gray-900 dark:text-gray-100;
}
</style>
