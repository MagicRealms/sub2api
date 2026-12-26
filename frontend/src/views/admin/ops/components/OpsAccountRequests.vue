<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { opsAPI, type OpsAccountRequest, type OpsAccountStatsParams } from '@/api/admin/ops'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import { formatMultiplier } from '@/utils/formatters'
import { formatDateTime, formatOpsLatency } from '../utils/opsFormatters'

const props = defineProps<{ accountId: number; scope: OpsAccountStatsParams }>()
const { t, locale } = useI18n()
const label = (key: string) => t('admin.ops.accountStats.' + key)
const items = ref<OpsAccountRequest[]>()
const failed = ref(false)
const count = (n: number) => n.toLocaleString(locale.value)
function requestType(kind: OpsAccountRequest['request_type']) {
  if (kind === 'stream' || kind === 'sync') return label(kind)
  return { ws_v2: 'WS', live: 'Live', cyber: 'Cyber', unknown: '—' }[kind]
}

// This component only exists for the expanded account. Cancel on collapse or scope change.
watch(() => [props.accountId, props.scope] as const, async ([id, scope], _, onCleanup) => {
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  items.value = undefined
  failed.value = false
  try {
    const data = await opsAPI.getAccountRequests(id, scope, { signal: controller.signal })
    if (!controller.signal.aborted) items.value = data
  } catch {
    if (!controller.signal.aborted) failed.value = true
  }
}, { immediate: true })
</script>

<template>
  <section class="px-3 pb-3 lg:px-4" data-testid="account-recent-requests">
    <div class="flex flex-wrap items-baseline gap-x-3 gap-y-1 py-3">
      <h4 class="font-semibold text-gray-900 dark:text-white">{{ label('lastRequest') }}</h4>
      <span class="text-gray-500 dark:text-gray-400">{{ label('recentHint') }}</span>
    </div>
    <p v-if="failed" role="alert" class="pb-1 text-red-600 dark:text-red-400">{{ label('detailError') }}</p>
    <p v-else-if="!items" role="status" class="pb-1">{{ t('admin.ops.loadingText') }}</p>
    <p v-else-if="!items.length">{{ label('noRequests') }}</p>
    <ol v-else class="divide-y divide-gray-100 rounded-lg border border-gray-200 bg-white text-gray-900 dark:divide-dark-700 dark:border-dark-700 dark:bg-dark-800 dark:text-gray-100">
      <li v-for="(item, i) in items" :key="i"
        class="grid grid-cols-2 items-center gap-x-3 gap-y-2 px-3 py-3 sm:grid-cols-3 lg:grid-cols-[1.15fr_1.75fr_1.45fr_1.05fr_.7fr_1.05fr] lg:gap-x-4 lg:px-4 lg:py-2.5">
        <div class="min-w-0">
          <span v-if="item.group_name" class="flex items-center gap-1.5 font-semibold" :title="item.group_name">
            <Icon name="key" size="sm" class="shrink-0 text-gray-500 dark:text-gray-400" aria-hidden="true" />
            <span class="truncate">{{ item.group_name }}</span>
          </span>
          <time :datetime="item.created_at" class="block text-xs text-gray-500 dark:text-gray-400">{{ formatDateTime(item.created_at) }}</time>
        </div>
        <div class="col-span-2 row-start-1 flex min-w-0 items-center gap-2 sm:col-span-1 sm:row-auto">
          <ModelIcon :model="item.model" size="20px" class="shrink-0" aria-hidden="true" />
          <span class="min-w-0 flex-1 font-mono text-[13px] font-semibold [overflow-wrap:anywhere]">{{ item.model }}</span>
          <span class="rounded px-1.5 py-0.5 font-semibold"
            :class="item.request_type === 'stream' ? 'bg-blue-50 text-blue-600 dark:bg-blue-900/50 dark:text-blue-300' : 'bg-gray-100 text-gray-600 dark:bg-dark-700 dark:text-gray-300'">
            {{ requestType(item.request_type) }}
          </span>
        </div>
        <div class="min-w-0 [overflow-wrap:anywhere]">
          <span class="sr-only">{{ label('tokens') }}</span>
          <div class="font-mono text-[13px] font-semibold" :title="label('tokens')">{{ count(item.prompt_tokens) }} / {{ count(item.output_tokens) }}</div>
          <div class="mt-0.5 text-xs text-gray-500 dark:text-gray-400">{{ label('read') }} {{ count(item.cache_read_tokens) }}</div>
        </div>
        <div class="font-mono text-[13px] font-semibold [overflow-wrap:anywhere]" :title="label('charge')">
          <span class="sr-only">{{ label('charge') }}</span>${{ item.actual_cost.toFixed(6) }}
        </div>
        <div class="font-mono text-[13px] [overflow-wrap:anywhere]" :title="label('multiplier')">
          <span class="sr-only">{{ label('multiplier') }}</span>×{{ formatMultiplier(item.rate_multiplier) }}
        </div>
        <div class="col-span-2 flex flex-wrap gap-x-4 gap-y-1 sm:col-span-1 lg:block lg:space-y-1">
          <div class="border-l-[3px] border-emerald-500 pl-2 text-emerald-700 dark:text-emerald-400">{{ label('first') }} {{ formatOpsLatency(item.first_token_ms) }}</div>
          <div class="border-l-[3px] border-emerald-500 pl-2">{{ label('elapsed') }} {{ formatOpsLatency(item.duration_ms) }}</div>
        </div>
      </li>
    </ol>
  </section>
</template>
