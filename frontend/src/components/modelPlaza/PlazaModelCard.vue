<template>
  <article
    class="plaza-model-card group flex h-full min-w-0 cursor-pointer flex-col overflow-hidden p-4 focus-visible:outline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-primary-500"
    :style="{ '--plaza-accent': platformAccentColor(entry.platform) }"
    :data-model="entry.name"
    :aria-label="t('modelPlaza.cards.openModel', { name: entry.name })"
    role="button" tabindex="0" aria-haspopup="dialog"
    data-test="plaza-model-card"
    @click="emit('open', variant)"
    @keydown.enter.self.prevent="emit('open', variant)"
    @keydown.space.self.prevent="emit('open', variant)"
  >
    <div class="flex items-start gap-2.5">
      <span class="card-logo">
        <ModelIcon :model="entry.name" :fallback-platform="entry.platform" size="24px" aria-hidden="true" />
      </span>
      <div class="min-w-0 flex-1">
        <div class="flex flex-wrap items-center gap-x-1.5 gap-y-1 text-[11px] text-gray-500 dark:text-dark-400">
          <span>{{ modelPlazaPlatformLabel(entry.platform) }}</span>
          <span class="billing-mode rounded px-1.5 py-0.5 font-medium">{{ modeLabel }}</span>
          <span data-test="model-rate" :title="t('modelPlaza.cards.effectiveRate')" class="font-semibold text-gray-700 dark:text-gray-200"><span v-if="hasMemberRate(variant)" class="text-primary-600">VIP </span>{{ rate }}×</span>
        </div>
        <h2 class="mt-1 break-all text-[15px] font-semibold leading-5 text-gray-900 dark:text-gray-100">{{ entry.name }}</h2>
      </div>
      <button type="button" class="rounded-lg p-1.5 text-gray-400 transition hover:bg-gray-100 hover:text-primary-600 focus-visible:outline-primary-500 dark:hover:bg-dark-700 dark:hover:text-primary-400" :aria-label="t('modelPlaza.cards.copyModel', { name: entry.name })" @click.stop="copyToClipboard(entry.name)" @keydown.stop>
        <Icon :name="copied ? 'check' : 'copy'" size="sm" />
      </button>
    </div>

    <div class="my-3 flex min-w-0 items-center gap-2" @click.stop @keydown.stop>
      <label :for="selectId" class="shrink-0 text-[11px] text-gray-500 dark:text-dark-400">{{ t('modelPlaza.cards.availableGroups') }} <span class="tabular-nums">{{ entry.variants.length }}</span></label>
      <Select
        compact
        match-trigger-width
        :id="selectId"
        class="plaza-group-select min-w-0 flex-1"
        :model-value="variant.group.id"
        :options="groupOptions"
        :aria-label="t('modelPlaza.cards.selectModelGroup', { name: entry.name })"
        data-test="model-group-select"
        @update:model-value="selectGroup"
      >
        <template #selected="{ option }">
          <span v-if="option" class="flex min-w-0 items-center gap-1.5" :title="String(option.label)">
            <PlatformIcon :platform="option.platform as GroupPlatform" size="xs" aria-hidden="true" />
            <span class="truncate">{{ option.label }}</span>
          </span>
        </template>
        <template #option="{ option, selected }">
          <PlatformIcon :platform="option.platform as GroupPlatform" size="sm" aria-hidden="true" />
          <span class="min-w-0 flex-1 truncate" :title="option.label">{{ option.label }}</span>
          <Icon v-if="selected" name="check" size="sm" class="shrink-0 text-primary-500" aria-hidden="true" />
        </template>
      </Select>
    </div>

    <div class="plaza-price-panel flex flex-1 flex-col rounded-xl border px-3 py-2.5" aria-live="polite" aria-atomic="true">
      <p class="mb-2 flex items-center justify-between gap-1 text-[11px] text-gray-500 dark:text-dark-400"><span>{{ t('modelPlaza.cards.basePrice') }}</span><span v-if="tokenBilling">{{ t(currency === 'CNY' ? 'modelPlaza.table.unitPerMillionCny' : 'modelPlaza.table.unitPerMillion') }}</span></p>
      <dl v-if="tokenBilling" class="grid gap-2" :class="tokenPrices?.cache_read_price != null ? 'grid-cols-3' : 'grid-cols-2'">
        <div><dt class="text-[11px] text-gray-500 dark:text-dark-400">{{ t('modelPlaza.table.input') }}</dt><dd class="mt-1 break-all font-mono text-base font-semibold tabular-nums text-gray-900 dark:text-gray-100" data-test="model-input-price">{{ tokenPrice(tokenPrices?.input_price) }}</dd></div>
        <div><dt class="text-[11px] text-gray-500 dark:text-dark-400">{{ t('modelPlaza.table.output') }}</dt><dd class="mt-1 break-all font-mono text-base font-semibold tabular-nums text-gray-900 dark:text-gray-100" data-test="model-output-price">{{ tokenPrice(tokenPrices?.output_price) }}</dd></div>
        <div v-if="tokenPrices?.cache_read_price != null"><dt class="text-[11px] text-gray-500 dark:text-dark-400">{{ t('modelPlaza.cards.cachedInput') }}</dt><dd class="mt-1 break-all font-mono text-base font-semibold tabular-nums text-gray-900 dark:text-gray-100" data-test="model-cache-price">{{ tokenPrice(tokenPrices.cache_read_price) }}</dd></div>
      </dl>
      <div v-else class="font-mono text-lg font-semibold tabular-nums text-gray-900 dark:text-gray-100" data-test="model-request-price">{{ requestPrice }}<span class="ml-1 font-sans text-[11px] font-normal text-gray-500 dark:text-dark-400">{{ t(modelPriceUnitKey(variant.model)) }}</span></div>
      <p v-if="!variant.model.pricing" class="mt-1 text-[11px] text-gray-500 dark:text-dark-400">{{ t('modelPlaza.detail.noPricing') }}</p>
    </div>
    <div class="mt-3 flex items-center gap-1.5 text-[11px] text-gray-500 dark:text-dark-400">
      <span class="shrink-0">{{ t(`modelPlaza.kinds.${modelKind(variant.model)}`) }}</span>
      <span v-if="variant.group.is_exclusive" class="text-violet-500 dark:text-violet-300">{{ t('modelPlaza.badges.exclusive') }}</span>
      <span v-if="variant.group.subscription_type === 'subscription'">{{ t('modelPlaza.badges.subscription') }}</span>
      <span v-if="variablePricing" class="min-w-0 truncate">{{ t('modelPlaza.cards.variablePricing') }}</span>
      <span class="ml-auto shrink-0 font-medium text-sky-600 dark:text-sky-400">{{ t('modelPlaza.cards.viewPricing') }}</span>
      <Icon name="arrowRight" size="xs" class="shrink-0 text-sky-500 transition-transform group-hover:translate-x-0.5" />
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed, ref, useId } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Select from '@/components/common/Select.vue'
import { useClipboard } from '@/composables/useClipboard'
import { BILLING_MODE_IMAGE, BILLING_MODE_TOKEN } from '@/constants/channel'
import { formatScaled } from '@/utils/pricing'
import { platformAccentColor } from '@/utils/platformColors'
import type { GroupPlatform } from '@/types'
import { baseTokenPrices, hasMemberRate, modelKind, modelPlazaPlatformLabel, modelPriceUnitKey, modelPricingCurrency, modelRate, type PlazaModelEntry, type PlazaModelVariant } from './modelCards'

const props = defineProps<{ entry: PlazaModelEntry }>()
const emit = defineEmits<{ open: [variant: PlazaModelVariant] }>()
const { t } = useI18n()
const { copied, copyToClipboard } = useClipboard()
const selectId = useId()
const selectedGroupId = ref<number>()
const variant = computed(() => props.entry.variants.find(v => v.group.id === selectedGroupId.value) ?? props.entry.variants[0]!)
const groupOptions = computed(() => props.entry.variants.map(item => ({
  value: item.group.id,
  label: `${item.group.name} · ${hasMemberRate(item) ? 'VIP ' : ''}${modelRate(item)}×${item.group.is_exclusive ? ` · ${t('modelPlaza.badges.exclusive')}` : ''}`,
  platform: item.group.platform
})))
const currency = computed(() => modelPricingCurrency(variant.value.model))
const rate = computed(() => modelRate(variant.value))
const mode = computed(() => variant.value.model.pricing?.billing_mode ?? BILLING_MODE_TOKEN)
const tokenBilling = computed(() => mode.value === BILLING_MODE_TOKEN)
const modeLabel = computed(() => {
  if (tokenBilling.value) return t('modelPlaza.cards.perToken')
  if (variant.value.model.official_pricing?.unit === 'hour') return t('modelPlaza.table.perHour')
  return t(mode.value === BILLING_MODE_IMAGE ? 'modelPlaza.table.perImage' : 'modelPlaza.table.perRequest')
})
const tokenPrices = computed(() => baseTokenPrices(variant.value.model))
const variablePricing = computed(() => (variant.value.model.pricing?.intervals.length ?? 0) > 1 || !!variant.value.model.time_pricing?.periods.length || variant.value.group.peak_rate_enabled || Object.keys(variant.value.model.pricing?.reasoning_effort_multipliers ?? {}).length > 0)
const requestPrice = computed(() => {
  const pricing = variant.value.model.pricing
  if (variant.value.model.official_pricing?.unit === 'hour') {
    const hourly = pricing?.intervals.find(iv => iv.tier_label === 'stt')?.per_request_price
    return hourly == null ? '-' : formatScaled(hourly * rate.value, 1, 2, currency.value)
  }
  const values = pricing?.intervals.flatMap(iv => iv.per_request_price == null ? [] : [iv.per_request_price]) ?? []
  if (!values.length && pricing?.per_request_price != null) values.push(pricing.per_request_price)
  if (!values.length) return '-'
  const prices = values.map(value => value * rate.value)
  const low = formatScaled(Math.min(...prices), 1, 2, currency.value)
  const high = formatScaled(Math.max(...prices), 1, 2, currency.value)
  return low === high ? low : `${low} – ${high}`
})

function tokenPrice(value: number | null | undefined): string {
  return value == null ? '-' : formatScaled(value * rate.value, 1_000_000, 2, currency.value)
}

function selectGroup(value: unknown) {
  if (typeof value === 'number') selectedGroupId.value = value
}
</script>

<style scoped>
.plaza-model-card {
  color: var(--ink);
  background: var(--surface);
  border: 1px solid var(--line);
  border-radius: 16px;
  transition: border-color .18s, box-shadow .18s;
}
.plaza-model-card:hover, .plaza-model-card:focus-within {
  border-color: var(--brand-line);
  box-shadow: 0 6px 20px #1575b710;
}
.card-logo {
  display: grid;
  flex-shrink: 0;
  place-items: center;
  width: 42px;
  height: 42px;
  background: var(--wash);
  border: 1px solid var(--line);
  border-radius: 12px;
}
.billing-mode {
  color: color-mix(in srgb, var(--plaza-accent) 62%, var(--ink));
  background: color-mix(in srgb, var(--plaza-accent) 9%, var(--surface));
  font-weight: 550;
}
.plaza-price-panel {
  border-color: var(--line);
  background: var(--wash);
}
.plaza-price-panel dd { font-size: clamp(13px, 1.1vw, 16px); }
</style>
