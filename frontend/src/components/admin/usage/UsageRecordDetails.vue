<script setup lang="ts">
import EndpointLabel from '@/components/common/EndpointLabel.vue'
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AdminUsageLog } from '@/types'
import { getBillingModeBadgeLabel, getDisplayBillingMode } from '@/utils/billingMode'
import { formatReasoningEffort } from '@/utils/format'
import { formatMultiplier } from '@/utils/formatters'
import { formatImageBillingSize } from '@/utils/imageUsage'
import { formatUsageOutputRate } from '@/utils/latencyHealth'
import Icon from '@/components/icons/Icon.vue'
import UsagePriceDetails from './UsagePriceDetails.vue'

defineProps<{ row: AdminUsageLog; admin: boolean; accountCost?: number; copied: boolean }>()
defineEmits<{ copy: [id: string] }>()
const { t } = useI18n()
const detail = ref<HTMLElement | null>(null)

onMounted(() => {
  const el = detail.value
  if (el && window.innerWidth < 768 && el.getBoundingClientRect().top > window.innerHeight - 100) {
    el.scrollIntoView({ block: 'nearest' })
  }
})

const amount = (value: number) => Number.isFinite(value) ? '$' + value.toFixed(8) : '—'
</script>

<template>
  <dl ref="detail" class="usage-record-detail" data-testid="usage-record-detail">
    <dt>{{ t('usage.record.amount') }}</dt>
    <dd class="flex flex-wrap items-center gap-x-3 gap-y-1">
      <strong class="font-mono">{{ amount(row.actual_cost) }}</strong>
      <span>{{ getBillingModeBadgeLabel(getDisplayBillingMode(row), t) }} · {{ t(row.billing_type === 1 ? 'admin.usage.billingTypeSubscription' : 'admin.usage.billingTypeBalance') }}</span>
    </dd>
    <dt>{{ t('usage.rate') }}</dt>
    <dd class="flex flex-wrap gap-x-4">
      <span>×{{ formatMultiplier(row.rate_multiplier ?? 1) }}</span>
      <span>{{ t('usage.record.beforeRate') }} {{ amount(row.total_cost) }}</span>
    </dd>
    <template v-if="admin && (row.channel_id != null || row.account)">
      <dt>{{ t('usage.record.channel') }}</dt>
      <dd class="flex flex-wrap gap-x-3">
        <span v-if="row.channel_id != null">#{{ row.channel_id }}</span>
        <span v-if="row.account">{{ row.account.name }} · #{{ row.account.id }}</span>
      </dd>
    </template>
    <template v-if="admin && accountCost != null">
      <dt>{{ t('usage.accountBilled') }}</dt>
      <dd>{{ amount(accountCost) }} · {{ t('usage.accountMultiplier') }} ×{{ formatMultiplier(row.account_rate_multiplier ?? 1) }}</dd>
    </template>
    <template v-if="row.request_id">
      <dt>{{ t('admin.usage.requestId') }}</dt>
      <dd class="flex min-w-0 items-center gap-2">
        <span class="min-w-0 select-all font-mono">{{ row.request_id }}</span>
        <button type="button" class="shrink-0 hover:text-primary-600" :aria-label="t(copied ? 'keys.copied' : 'keys.copyToClipboard')" @click.stop="$emit('copy', row.request_id)">
          <Icon :name="copied ? 'check' : 'copy'" size="sm" />
        </button>
      </dd>
    </template>
    <template v-if="row.cache_read_tokens || row.cache_creation_tokens">
      <dt>{{ t('usage.cacheTotal') }} Token</dt>
      <dd>{{ t('usage.cacheRead') }} {{ (row.cache_read_tokens || 0).toLocaleString() }} · {{ t('usage.cacheWrite') }} {{ (row.cache_creation_tokens || 0).toLocaleString() }}</dd>
    </template>
    <template v-if="row.image_count > 0">
      <dt>{{ t('usage.record.size') }}</dt>
      <dd>{{ row.image_count }} {{ t('usage.imageUnit') }} · {{ formatImageBillingSize(row, t) }}</dd>
    </template>
    <dt>{{ t('usage.record.calculation') }}</dt>
    <dd><UsagePriceDetails :row="row" full /></dd>
    <template v-if="row.reasoning_effort">
      <dt>{{ t('usage.reasoningEffort') }}</dt>
      <dd>{{ formatReasoningEffort(row.reasoning_effort) }}</dd>
    </template>
    <template v-if="row.output_tokens > 0">
      <dt :title="t('usage.outputTpsHint')">{{ t('usage.outputTps') }}</dt>
      <dd>{{ formatUsageOutputRate(row) }}</dd>
    </template>
    <template v-if="row.inbound_endpoint">
      <dt>{{ t('usage.endpoint') }}</dt>
      <dd><EndpointLabel :inbound="row.inbound_endpoint" :upstream="admin ? row.upstream_endpoint : undefined" /></dd>
    </template>
  </dl>
</template>

<style scoped>
.usage-record-detail {
  @apply grid items-baseline gap-x-4 gap-y-2 rounded-lg bg-slate-50 p-3 text-left text-xs leading-5 text-gray-800 dark:bg-dark-800 dark:text-gray-200 md:sticky md:left-0 md:rounded-none md:px-6 md:py-4 md:text-[13px];
  grid-template-columns: minmax(0, 9.5rem) minmax(0, 1fr);
  max-width: 100cqw;
  white-space: normal;
  overflow-wrap: anywhere;
}

dt {
  @apply text-gray-500 dark:text-gray-400;
}

@container (max-width: 580px) {
  .usage-record-detail {
    grid-template-columns: minmax(0, 1fr);
    row-gap: 0.15rem;
  }
  dd {
    margin-bottom: 0.4rem;
  }
}
</style>
