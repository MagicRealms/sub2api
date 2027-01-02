<template>
  <div class="account-page-overview" data-test="page-overview">
    <div class="overview-title">
      <span class="overview-icon"><Icon name="chartBar" size="lg" /></span>
      <div>
        <h2>{{ t('admin.accounts.console.page') }}</h2>
        <span>{{ t('admin.accounts.console.beijing') }}</span>
      </div>
    </div>
    <div class="metric">
      <span>{{ t('admin.accounts.console.accounts') }}</span>
      <b>{{ accounts.length }}<small> / {{ total }}</small></b>
    </div>
    <div class="metric">
      <span>{{ t('admin.accounts.console.enabled') }}</span>
      <b class="flex items-center gap-1.5"><i class="h-2 w-2 rounded-full bg-teal-500"></i>{{ enabled }}</b>
    </div>
    <template v-if="showUsage">
      <div class="metric">
        <span>{{ t('admin.accounts.console.calls') }}</span>
        <b>{{ totals ? formatNumber(totals.requests) : '—' }}</b>
      </div>
      <div class="metric">
        <span>{{ t('admin.accounts.console.tokens') }}</span>
        <b>{{ totals ? formatCompactNumber(totals.tokens) : '—' }}</b>
      </div>
      <div v-for="item in amounts" :key="item.label" class="metric amount">
        <span>{{ t(item.label) }}</span>
        <b :title="usageAmount(item.value, true)">{{ usageAmount(item.value) }}</b>
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import type { AccountListItem, WindowStats } from '@/types'
import { formatCompactNumber, formatNumber } from '@/utils/format'
import { pageUsage, usageAmount } from '@/components/account/accountUsageDisplay'

const { t } = useI18n()
const props = defineProps<{
  accounts: AccountListItem[]
  total: number
  stats: Record<string, WindowStats>
  showUsage: boolean
  error: string | null
}>()
const enabled = computed(() => props.accounts.filter(row => row.schedulable).length)
const totals = computed(() => props.showUsage && !props.error ? pageUsage(props.accounts, props.stats) : null)
const amounts = computed(() => [
  { label: 'usage.accountBilled', value: totals.value?.cost },
  { label: 'usage.userBilled', value: totals.value?.userCost }
])
</script>

<style scoped>
.account-page-overview {
  @apply flex min-w-0 flex-wrap items-center gap-x-6 gap-y-2;
}
.overview-title { @apply flex items-center gap-2.5; }
.overview-icon { @apply grid h-10 w-10 place-items-center rounded-2xl bg-sky-100/90 text-sky-600 dark:bg-sky-400/15 dark:text-sky-300; }
h2 { @apply text-base font-bold tracking-tight text-gray-900 dark:text-white; }
span { @apply block text-xs text-gray-500 dark:text-dark-300; }
.metric { @apply flex flex-col gap-0.5; }
b { @apply text-base font-bold tabular-nums leading-5 text-gray-900 dark:text-gray-100; }
small { @apply text-xs font-medium text-gray-500 dark:text-dark-300; }
.amount:last-child b { @apply text-teal-700 dark:text-teal-300; }
@container (min-width: 840px) and (max-width: 1320px) {
  .account-page-overview { @apply flex-1 justify-between gap-x-3; }
}
@container (min-width: 840px) and (max-width: 1040px) {
  .amount { display: none; }
}
@container (max-width: 839px) {
  .account-page-overview { @apply w-full justify-between gap-x-3; }
}
@container (max-width: 690px) {
  .account-page-overview { @apply grid grid-cols-3 gap-3; }
  .overview-title { @apply col-span-full justify-start; }
  .overview-title > div { @apply flex flex-1 flex-wrap items-center justify-between gap-x-2; }
  .overview-icon { @apply h-7 w-7 rounded-lg; }
  .metric { @apply min-w-0; overflow-wrap: anywhere; }
  b { @apply text-sm; }
}
@media (max-width: 767px) {
  .account-page-overview { @apply grid grid-cols-3 gap-2; }
  .overview-title { @apply col-span-full; }
}
</style>
