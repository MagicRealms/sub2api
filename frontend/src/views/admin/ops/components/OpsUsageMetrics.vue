<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { OpsUsageMetrics } from '@/api/admin/ops'
import { formatOpsLatency } from '../utils/opsFormatters'

defineProps<{ row: OpsUsageMetrics }>()
const { t, locale } = useI18n()
const label = (key: string) => t('admin.ops.accountStats.' + key)
const number = computed(() => new Intl.NumberFormat(locale.value, { maximumFractionDigits: 1 }))
const count = (value: number) => number.value.format(value)
</script>

<template>
  <td class="metric">
    <span class="caption">{{ t('admin.ops.openaiTokenStats.table.requestCount') }}</span>
    <strong>{{ count(row.request_count) }}</strong>
    <span class="secondary">{{ label('samples') }} {{ count(row.requests_with_first_token) }}</span>
  </td>
  <td class="metric">
    <span class="caption">{{ label('tokens') }}</span>
    <strong>{{ count(row.total_prompt_tokens) }} / {{ count(row.total_output_tokens) }}</strong>
    <span class="secondary">{{ label('read') }} {{ count(row.total_cache_read_tokens) }}</span>
  </td>
  <td class="metric">
    <span class="caption">{{ t('admin.ops.openaiTokenStats.table.cacheHitRate') }}</span>
    <template v-if="row.cache_hit_rate != null">
      <strong class="!text-emerald-700 dark:!text-emerald-400">{{ row.cache_hit_rate.toFixed(1) }}%</strong>
      <div class="mt-2 h-1 w-20 max-w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-600" aria-hidden="true">
        <div class="h-full rounded-full bg-emerald-500" :style="{ width: row.cache_hit_rate + '%' }" />
      </div>
    </template>
    <span v-else>—</span>
  </td>
  <td class="metric">
    <span class="caption">{{ label('tps') }}</span>
    <strong>{{ row.avg_tokens_per_sec?.toFixed(2) ?? '—' }}</strong>
  </td>
  <td class="metric">
    <span class="caption">{{ label('median') }}</span>
    <strong>{{ formatOpsLatency(row.median_first_token_ms) }}</strong>
    <span class="secondary">P95 {{ formatOpsLatency(row.p95_first_token_ms) }}</span>
  </td>
  <td class="metric">
    <span class="caption">{{ label('mean') }}</span>
    <div class="border-l-[3px] border-emerald-500 pl-2 font-mono text-[13px] font-semibold text-emerald-700 dark:text-emerald-400">
      {{ formatOpsLatency(row.avg_first_token_ms) }}
    </div>
    <div class="mt-1 border-l-[3px] border-emerald-500 pl-2 text-xs">
      {{ label('duration') }} {{ formatOpsLatency(row.avg_duration_ms) }}
    </div>
  </td>
</template>

<style scoped>
.metric {
  @apply min-w-0 [overflow-wrap:anywhere] lg:px-2 lg:py-3;
}

.metric strong {
  @apply block font-mono text-[13px] font-semibold text-gray-950 dark:text-gray-100;
}

.caption {
  @apply mb-1 block text-gray-500 lg:hidden dark:text-gray-400;
}

.secondary {
  @apply mt-1 block text-xs text-gray-500 dark:text-gray-400;
}
</style>
