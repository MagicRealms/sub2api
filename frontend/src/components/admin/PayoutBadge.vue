<template>
  <span
    v-if="hasPayouts"
    data-test="payout-badge"
    role="status"
    :title="summary"
    :aria-label="summary"
    :class="dot ? 'absolute right-1.5 top-1.5 h-2.5 w-2.5 rounded-full ring-2 ring-white dark:ring-dark-800' : 'inline-flex shrink-0 items-center gap-1'"
    :style="dot ? { backgroundColor: counts.pending ? '#e11d48' : '#d97706' } : undefined"
  >
    <template v-if="!dot">
      <span v-if="counts.pending" class="payout-count bg-rose-600 text-white">
        {{ detailed ? pendingLabel : compact(counts.pending) }}
      </span>
      <span v-if="counts.awaiting_me && (detailed || !counts.pending)" class="payout-count bg-amber-100 text-amber-900 dark:bg-amber-900 dark:text-amber-100">
        {{ detailed ? paymentLabel : compact(counts.awaiting_me) }}
      </span>
    </template>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { usePayoutReview } from '@/composables/usePayoutReview'

defineProps<{ dot?: boolean; detailed?: boolean }>()
const { t } = useI18n()
const { counts, hasPayouts } = usePayoutReview()
const compact = (n: number) => n > 99 ? '99+' : n
const pendingLabel = computed(() => t('affiliate.payout.pendingCount', { n: counts.value.pending }))
const paymentLabel = computed(() => t('affiliate.payout.awaitingMe', { n: counts.value.awaiting_me }))
const summary = computed(() => [
  counts.value.pending && pendingLabel.value,
  counts.value.awaiting_me && paymentLabel.value
].filter(Boolean).join(' · '))
</script>

<style scoped>
.payout-count {
  @apply inline-flex h-5 min-w-5 items-center justify-center whitespace-nowrap rounded-full px-1.5 text-[11px] font-semibold tabular-nums;
}
</style>
