<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { UsageLog } from '@/types'
import { formatTokenPricePerMillion } from '@/utils/usagePricing'
import { textInputTokens, textOutputTokens } from '@/utils/imageUsage'
import { BILLING_MODE_PER_REQUEST, BILLING_MODE_TOKEN, getDisplayBillingMode, imageUnitPrice, isImageUsage } from '@/utils/billingMode'

const props = defineProps<{ row: UsageLog; full?: boolean }>()
const { t } = useI18n()
const mode = computed(() => getDisplayBillingMode(props.row))
const tokenBilling = computed(() => !isImageUsage(props.row) && (!mode.value || mode.value === BILLING_MODE_TOKEN))

// Use the request's recorded cost components. Current list prices and
// exchange rates cannot describe historical requests.
const parts = computed(() => {
  const r = props.row
  const entries: { name: string; quantity: number; unit: string; cost: number }[] = []
  if (tokenBilling.value) {
    const add = (label: string, tokens: number, cost: number) => {
      if (!(tokens > 0) || !Number.isFinite(cost)) return
      const unit = formatTokenPricePerMillion(cost, tokens, { fractionDigits: 6 }) + ' ' + t('usage.perMillionTokens')
      entries.push({ name: t(label), quantity: tokens, cost, unit })
    }
    add(props.full ? 'usage.record.textIn' : 'usage.in', textInputTokens(r), r.input_cost)
    add('usage.record.read', r.cache_read_tokens, r.cache_read_cost)
    add('usage.out', textOutputTokens(r), r.output_cost)
    add('usage.record.write', r.cache_creation_tokens, r.cache_creation_cost)
    add('usage.record.imageIn', r.image_input_tokens, r.image_input_cost)
    add('usage.record.imageOut', r.image_output_tokens, r.image_output_cost)
  } else if (Number.isFinite(r.total_cost)) {
    if (isImageUsage(r)) {
      entries.push({ name: t('usage.imageUnitPrice'), quantity: r.image_count, cost: r.total_cost,
        unit: '$' + imageUnitPrice(r).toFixed(6) + ' ' + t('usage.record.perImage') })
    } else if (mode.value === BILLING_MODE_PER_REQUEST) {
      entries.push({ name: t('usage.unitPrice'), quantity: 1, cost: r.total_cost,
        unit: '$' + r.total_cost.toFixed(6) + ' ' + t('usage.record.perCall') })
    }
  }
  return props.full ? entries : entries.slice(0, 2)
})
</script>

<template>
  <div class="space-y-1 text-xs leading-4 text-gray-500 dark:text-gray-400" :title="t('usage.record.priceBasis')">
    <div v-for="part in parts" :key="part.name" class="tabular-nums">
      {{ part.name }}
      <span v-if="full">{{ part.quantity.toLocaleString() }} × </span>
      {{ part.unit }}
      <span v-if="full" class="font-mono text-gray-800 dark:text-gray-200"> = ${{ part.cost.toFixed(8) }}</span>
    </div>
    <span v-if="!parts.length">{{ full ? t('usage.record.noPrice') : '—' }}</span>
    <div v-if="full && parts.length" class="pt-0.5">{{ t('usage.record.priceBasis') }}</div>
  </div>
</template>
