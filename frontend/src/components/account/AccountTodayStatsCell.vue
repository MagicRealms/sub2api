<template>
  <div v-if="error" class="flex items-center gap-2 text-xs text-amber-700 dark:text-amber-300">
    {{ t('admin.accounts.console.unavailable') }}
    <button type="button" class="font-medium text-primary-600 hover:underline dark:text-primary-400"
      :disabled="loading" @click="$emit('retry')">{{ t('admin.accounts.console.retry') }}</button>
  </div>
  <div v-else-if="loading && !stats" class="grid gap-2 py-1 motion-safe:animate-pulse" aria-busy="true">
    <span class="h-3 w-36 rounded bg-gray-100 dark:bg-dark-700"></span>
    <span class="h-3 w-44 rounded bg-gray-100 dark:bg-dark-700"></span>
  </div>
  <div v-else-if="stats" class="usage-numbers" :class="{ detailed }">
    <div class="metric">
      <span>{{ t('admin.accounts.stats.requests') }}</span>
      <strong>{{ detailed ? stats.requests.toLocaleString('en-US') : formatNumber(stats.requests) }}</strong>
    </div>
    <div class="metric">
      <span>Token</span>
      <strong :title="stats.tokens.toLocaleString('en-US')">{{ detailed ? stats.tokens.toLocaleString('en-US') : formatCompactNumber(stats.tokens) }}</strong>
    </div>
    <div class="metric">
      <span>{{ t('usage.accountBilled') }}</span>
      <strong :title="usageAmount(stats.cost, true)">{{ usageAmount(stats.cost, detailed) }}</strong>
    </div>
    <div class="metric">
      <span>{{ t('usage.userBilled') }}</span>
      <strong class="charged" :title="usageAmount(stats.user_cost, true)">{{ usageAmount(stats.user_cost, detailed) }}</strong>
    </div>
    <div v-if="stats.upstream_errors != null && (detailed || stats.upstream_errors > 0)"
      class="errors" data-testid="today-upstream-errors">
      <span :class="{ 'text-red-600 dark:text-red-400': stats.upstream_errors > 0 }">
        {{ t('admin.accounts.stats.upstreamErrors') }} {{ formatNumber(stats.upstream_errors) }}
      </span>
    </div>
  </div>
  <span v-else class="text-xs text-gray-400">—</span>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { WindowStats } from '@/types'
import { formatCompactNumber, formatNumber } from '@/utils/format'
import { usageAmount } from './accountUsageDisplay'

defineProps<{
  stats?: WindowStats | null
  loading?: boolean
  error?: string | null
  detailed?: boolean
}>()
defineEmits<{ retry: [] }>()
const { t } = useI18n()
</script>

<style scoped>
.usage-numbers {
  @apply grid gap-x-4 gap-y-1.5 text-left text-xs tabular-nums text-gray-500 dark:text-dark-300;
  grid-template-columns: repeat(2, minmax(0, 1fr));
}
.metric { @apply flex min-w-0 items-baseline justify-between gap-2; }
.metric strong { @apply font-semibold text-gray-800 dark:text-gray-100; }
.metric .charged { @apply text-teal-700 dark:text-teal-300; }
.errors { @apply col-span-full; }
.detailed .metric {
  @apply flex-col gap-1 rounded-xl bg-gray-50 px-3 py-3 dark:bg-dark-700/60;
  overflow-wrap: anywhere;
}
.detailed { @apply gap-2; }
.detailed strong { @apply text-base; }
@media (min-width: 768px) {
  .usage-numbers:not(.detailed) { grid-template-columns: minmax(7.5rem, auto) minmax(7.5rem, auto); }
  .detailed { grid-template-columns: repeat(4, minmax(0, 1fr)); }
}
@media (max-width: 540px) {
  .metric { @apply flex-col gap-0.5; overflow-wrap: anywhere; }
}
</style>
