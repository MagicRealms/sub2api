<template>
  <BaseDialog show width="wide" :title="t('admin.accounts.console.detail')" :close-on-click-outside="true" @close="$emit('close')">
    <section class="space-y-5" data-test="account-usage-dialog">
      <div class="flex flex-wrap items-center gap-3 rounded-2xl bg-sky-50/80 p-4 dark:bg-sky-400/10">
        <span class="grid h-11 w-11 place-items-center rounded-xl bg-white shadow-sm dark:bg-dark-800"
          :class="platformTextClass(account.platform)">
          <PlatformIcon :platform="account.platform" size="lg" />
        </span>
        <div class="min-w-0 flex-1">
          <h3 class="break-words font-bold text-gray-900 dark:text-white">{{ account.name }}</h3>
          <span class="text-xs text-gray-500 dark:text-dark-300">#{{ account.id }} · {{ t('admin.accounts.columns.lastUsed') }} {{ account.last_used_at ? formatDateTime(account.last_used_at) : '—' }}</span>
        </div>
        <div class="w-full sm:w-auto"><slot name="identity" /></div>
      </div>
      <div>
        <div class="mb-3 flex flex-wrap items-center justify-between gap-2">
          <h4>{{ t('admin.accounts.columns.usageWindows') }} </h4>
          <button class="action" type="button" data-test="account-trend" @click="$emit('trend')">
            <Icon name="chart" size="sm" />{{ t('admin.accounts.console.trend') }}<Icon name="chevronRight" size="xs" />
          </button>
        </div>
        <AccountTodayStatsCell :stats="stats" :loading="loading" :error="error" detailed @retry="$emit('retry')" />
        <p class="mt-2 text-xs leading-5 text-gray-500 dark:text-dark-300">{{ t('admin.accounts.console.explain') }}</p>
      </div>
      <div v-if="limits.length">
        <h4>{{ t('admin.accounts.console.limits') }}</h4>
        <div v-for="limit in limits" :key="limit.label" class="mt-2 flex flex-wrap items-center gap-3 text-sm text-gray-600 dark:text-gray-300">
          <span>{{ t(limit.label) }}</span>
          <progress class="h-2 min-w-12 flex-1 overflow-hidden rounded-full" :aria-label="t(limit.label)" :value="limit.used ?? undefined" :max="limit.max ?? undefined"></progress>
          <span class="tabular-nums">{{ usageAmount(limit.used) }} / {{ usageAmount(limit.max) }}</span>
        </div>
      </div>
      <div class="space-y-2.5">
        <slot name="groups" />
        <p v-if="account.notes" class="break-words text-sm text-gray-500 dark:text-dark-300">{{ t('admin.accounts.columns.notes') }} · {{ account.notes }}</p>
      </div>
      <div v-if="hasUpstream" class="upstream">
        <button type="button" data-test="upstream-tools" class="flex w-full items-center justify-between gap-2 text-left"
          :aria-expanded="expanded" @click="expanded = !expanded">
          <span class="flex items-center gap-2 text-sm font-semibold text-gray-800 dark:text-gray-100">
            <Icon name="bolt" size="sm" class="text-sky-500" />{{ t('admin.accounts.console.provider') }}
          </span>
          <Icon :name="expanded ? 'chevronUp' : 'chevronDown'" size="sm" class="text-gray-500" />
        </button>
        <div v-if="expanded" class="mt-3 border-t border-gray-100 pt-3 dark:border-dark-700">
          <slot name="upstream" />
        </div>
      </div>
    </section>
    <template #footer>
      <div class="flex flex-wrap items-center justify-end gap-3">
        <slot name="sync" />
        <button type="button" class="btn btn-secondary" data-test="close-usage" @click="$emit('close')">{{ t('common.close') }}</button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { AccountListItem, WindowStats } from '@/types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import AccountTodayStatsCell from '@/components/account/AccountTodayStatsCell.vue'
import { usageAmount } from '@/components/account/accountUsageDisplay'
import { platformTextClass } from '@/utils/platformColors'
import { formatDateTime } from '@/utils/format'
import { isOfficialGeminiBaseUrl } from '@/utils/geminiExplicitCache'
import { cnBalanceCellVisible, cnQuotaCellVisible, isMultiProtocolApiKeyPlatform } from '@/components/account/credentialsBuilder'

const { t } = useI18n()
const props = defineProps<{
  account: AccountListItem
  stats?: WindowStats
  loading: boolean
  error: string | null
}>()
defineEmits<{ close: []; trend: []; retry: [] }>()
const expanded = ref(false)
const hasUpstream = computed(() => {
  const a = props.account
  if (a.ollama_cloud_usage?.eligible || a.opencode_go_usage?.eligible) return true
  if (isMultiProtocolApiKeyPlatform(a.platform)) return cnBalanceCellVisible(a) || cnQuotaCellVisible(a)
  if (a.platform === 'gemini') return a.type !== 'apikey' || isOfficialGeminiBaseUrl(typeof a.credentials?.base_url === 'string' ? a.credentials.base_url : undefined)
  if (a.platform === 'anthropic') return a.type === 'oauth' || a.type === 'setup-token'
  return a.type === 'oauth' && ['openai', 'antigravity', 'grok'].includes(a.platform)
})
const limits = computed(() => {
  const a = props.account
  return [
    { label: 'admin.accounts.quotaDailyLimit', used: a.quota_daily_used, max: a.quota_daily_limit },
    { label: 'admin.accounts.quotaWeeklyLimit', used: a.quota_weekly_used, max: a.quota_weekly_limit },
    { label: 'admin.accounts.quotaTotalLimit', used: a.quota_used, max: a.quota_limit }
  ].filter(item => (item.max ?? 0) > 0)
})
</script>

<style scoped>
progress { appearance: none; @apply bg-slate-100 dark:bg-dark-700; }
progress::-webkit-progress-bar { background-color: transparent; }
progress::-webkit-progress-value { @apply rounded-full bg-sky-500; }
progress::-moz-progress-bar { @apply rounded-full bg-sky-500; }
h4 { @apply text-sm font-semibold text-gray-800 dark:text-gray-100; }
.action { @apply inline-flex items-center gap-1 text-sm font-medium text-sky-600 hover:underline dark:text-sky-300; }
.upstream { @apply rounded-2xl border border-gray-200 p-4 dark:border-dark-700; }
.upstream :deep(button) { font-size: 0.8125rem; min-height: 1.75rem; }
</style>
