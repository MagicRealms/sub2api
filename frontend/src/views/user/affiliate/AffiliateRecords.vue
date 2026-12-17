<template>
  <section class="card min-w-0 px-4 pb-4 sm:px-6">
    <div class="flex items-center gap-2 border-b border-gray-100 dark:border-dark-700">
      <nav class="flex min-w-0 flex-1 flex-wrap gap-x-4 sm:gap-x-7" :aria-label="t('affiliate.records.title')">
        <button v-for="tab in tabs" :key="tab" type="button" :aria-pressed="kind === tab"
          class="flex items-center gap-1 border-b-2 py-4 text-sm font-semibold"
          :class="kind === tab ? 'border-primary-500 text-primary-700 dark:text-primary-300' : 'border-transparent text-gray-500 hover:text-gray-800 dark:text-dark-400 dark:hover:text-white'"
          @click="selectTab(tab)">
          {{ t('affiliate.records.' + tab) }}
          <span v-if="tab === 'invitees'" class="rounded-md bg-gray-100 px-1.5 text-xs tabular-nums dark:bg-dark-700">{{ count }}</span>
        </button>
      </nav>
    </div>
    <div v-if="loading" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400" role="status">{{ t('common.loading') }}</div>
    <div v-else-if="failed" role="alert" class="space-y-3 py-8 text-center text-sm">
      <p>{{ t('affiliate.records.error') }}</p>
      <button class="btn btn-secondary btn-sm" @click="load">{{ t('affiliate.retry') }}</button>
    </div>
    <p v-else-if="!rows.length" class="py-10 text-center text-sm text-gray-500 dark:text-dark-400">
      {{ t(!count && kind === 'rebates' ? 'affiliate.records.empty.invitees' : 'affiliate.records.empty.' + kind) }}
    </p>
    <template v-else-if="history">
      <table v-if="kind === 'rebates'" class="records" data-testid="rebates">
        <thead><tr>
          <th v-for="field in rebateColumns" :key="field" scope="col">{{ label(field) }}</th>
        </tr></thead>
        <tbody v-for="(record, index) in history.records" :key="index">
          <tr class="cursor-pointer hover:bg-gray-50 dark:hover:bg-dark-800" @click="toggle(index)">
            <td>
              <button class="flex max-w-full items-center gap-2 rounded text-left" :aria-expanded="expanded === index" @click.stop="toggle(index)">
                <Icon :name="expanded === index ? 'chevronDown' : 'chevronRight'" size="sm" class="shrink-0 text-gray-400" />
                <span class="min-w-0">
                  <strong class="font-medium">{{ sourceLabel(record) }}</strong>
                  <span class="secondary">{{ record.friend || t('affiliate.records.anonymous') }}</span>
                </span>
              </button>
            </td>
            <td :data-label="label('principal')">{{ money(record.principal) }}</td>
            <td :data-label="label('rate')">{{ percent(record.rate) }}</td>
            <td :data-label="label('amount')" class="font-semibold text-emerald-700 dark:text-emerald-400">{{ money(record.amount) }}</td>
            <td :data-label="label('status')">
              <span :class="['badge-state', record.status]">{{ t('affiliate.records.state.' + record.status) }}</span>
              <span v-if="record.refunded_at && record.status !== 'refunded'" class="secondary">{{ t('affiliate.records.partial') }}</span>
            </td>
          </tr>
          <tr v-if="expanded === index" class="expanded">
            <td colspan="5">
              <div class="space-y-2 rounded-xl bg-gray-50 p-4 text-sm text-gray-600 dark:bg-dark-800 dark:text-dark-300">
                <div class="flex flex-wrap justify-between gap-2">
                  <span>{{ t('affiliate.records.created', { time: formatDateTime(record.created_at) }) }}</span>
                  <span v-if="record.unlocked_at">{{ t('affiliate.records.unlockedAt', { time: formatDateTime(record.unlocked_at) }) }}</span>
                  <span v-else-if="record.frozen_until">{{ t('affiliate.records.until', { time: formatDateTime(record.frozen_until) }) }}</span>
                </div>
                <template v-if="record.progress != null">
                  <div class="flex flex-wrap items-center justify-between gap-2">
                    <span>{{ record.unlock_percent === 0 ? t('affiliate.immediate') : t('affiliate.records.target', { threshold: percent(record.unlock_percent) }) }}</span>
                    <strong>{{ t('affiliate.records.progress', { progress: percent(record.progress) }) }}</strong>
                  </div>
                  <progress class="block h-2 w-full overflow-hidden rounded-full" max="100" :value="record.progress" :aria-label="t('affiliate.records.progress', { progress: percent(record.progress) })" />
                </template>
                <p v-if="record.refunded_at">{{ t('affiliate.records.adjusted', { original: money(record.original_principal), rebate: money(record.original_amount), time: formatDateTime(record.refunded_at) }) }}</p>
                <p v-if="record.capped">{{ t('affiliate.records.capped') }}</p>
                <p v-if="record.rate == null || record.principal == null">{{ t('affiliate.records.missing') }}</p>
                <p v-if="record.status === 'pending' && record.progress != null">{{ t('affiliate.records.pendingHint') }}</p>
              </div>
            </td>
          </tr>
        </tbody>
      </table>
      <table v-else-if="kind === 'invitees'" class="records" data-testid="invitees">
        <thead><tr><th v-for="field in ['friend', 'joined', 'pending', 'unlocked', 'total']" :key="field" scope="col">{{ label(field) }}</th></tr></thead>
        <tbody>
          <tr v-for="friend in history.invitees" :key="friend.user_id">
            <td>{{ friend.email || friend.username || t('affiliate.records.anonymous') }}
              <span class="ml-2 badge badge-success">{{ t('affiliate.payout.invited') }}</span>
              <span v-if="friend.username && friend.email" class="secondary">{{ friend.username }}</span>
            </td>
            <td :data-label="label('joined')">{{ formatDateTime(friend.created_at) || '—' }}</td>
            <td :data-label="label('pending')">{{ money(friend.pending_rebate) }}</td>
            <td :data-label="label('unlocked')">{{ money(friend.unlocked_rebate) }}</td>
            <td :data-label="label('total')" class="font-semibold">{{ money(friend.total_rebate) }}</td>
          </tr>
        </tbody>
      </table>
      <table v-else class="records" data-testid="transfers">
        <thead><tr><th v-for="field in ['type', 'time', 'transferred', 'result']" :key="field" scope="col">{{ label(field) }}</th></tr></thead>
        <tbody>
          <tr v-for="(record, index) in history.records" :key="index">
            <td>{{ t('affiliate.records.' + record.action) }}</td>
            <td :data-label="label('time')">{{ formatDateTime(record.created_at) }}</td>
            <td :data-label="label('transferred')" class="font-semibold">{{ money(record.amount) }}</td>
            <td :data-label="label('result')"><span class="badge-state unlocked">{{ t('affiliate.records.state.completed') }}</span></td>
          </tr>
        </tbody>
      </table>
    </template>
    <div v-if="page > 1 || history?.has_more" class="mt-3 flex items-center justify-end gap-3 text-sm">
      <button class="btn btn-secondary btn-sm" :disabled="page <= 1 || loading" @click="page--">{{ t('affiliate.records.prev') }}</button>
      <span>{{ page }}</span>
      <button class="btn btn-secondary btn-sm" :disabled="!history?.has_more || loading" @click="page++">{{ t('affiliate.records.next') }}</button>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import userAPI from '@/api/user'
import type { AffiliateHistory, AffiliateHistoryKind, AffiliateLedgerItem } from '@/types'
import { formatDateTime } from '@/utils/format'
import { money, percent } from './format'

const props = defineProps<{ count: number; refresh: number }>()
const { t } = useI18n()
const tabs: AffiliateHistoryKind[] = ['rebates', 'invitees', 'transfers']
const rebateColumns = ['source', 'principal', 'rate', 'amount', 'status']
const kind = ref<AffiliateHistoryKind>('rebates')
const page = ref(1)
const history = ref<AffiliateHistory | null>(null)
const expanded = ref<number | null>(null)
const failed = ref(false)
const loading = ref(false)
const rows = computed(() => (kind.value === 'invitees' ? history.value?.invitees : history.value?.records) ?? [])
let request: AbortController | undefined

function label(field: string) { return t('affiliate.records.columns.' + field) }
function sourceLabel(record: AffiliateLedgerItem) {
  const known = ['balance_recharge', 'balance_redeem', 'manual_recharge', 'order']
  return t('affiliate.records.source.' + (record.source && known.includes(record.source) ? record.source : 'legacy'))
}
function toggle(index: number) { expanded.value = expanded.value === index ? null : index }
function selectTab(tab: AffiliateHistoryKind) {
  if (kind.value === tab) return
  kind.value = tab
  page.value = 1
}
async function load() {
  request?.abort()
  const current = new AbortController()
  request = current
  expanded.value = null
  history.value = null
  loading.value = true
  failed.value = false
  try {
    const result = await userAPI.getAffiliateHistory(kind.value, page.value, current.signal)
    if (!current.signal.aborted) history.value = result
  } catch {
    if (!current.signal.aborted) failed.value = true
  } finally {
    if (!current.signal.aborted) loading.value = false
  }
}
watch([kind, page, () => props.refresh], load, { immediate: true })
onBeforeUnmount(() => request?.abort())
</script>

<style scoped>
.records { @apply w-full text-right text-sm tabular-nums text-gray-800 dark:text-dark-100; }
.records th { @apply py-3 text-xs font-medium text-gray-500 dark:text-dark-400; }
.records td { @apply py-3.5; overflow-wrap: anywhere; }
.records :is(td, th):first-child { @apply text-left; }
.records :is(td, th):not(:first-child) { @apply pl-3; }
.records tr:not(.expanded) { @apply border-t border-gray-100 dark:border-dark-700; }
.records thead tr { border: 0; }
.records .expanded td { @apply pt-0; }
.secondary { @apply mt-1 block text-xs text-gray-500 dark:text-dark-400; }
.badge-state { @apply inline-flex whitespace-nowrap rounded-full bg-gray-100 px-2.5 py-1 text-xs font-medium text-gray-600 dark:bg-dark-700 dark:text-dark-200; }
.badge-state.unlocked { @apply bg-emerald-50 text-emerald-700 dark:bg-emerald-900/40 dark:text-emerald-300; }
.badge-state.pending { @apply bg-amber-50 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300; }
progress { accent-color: #059669; }
progress::-webkit-progress-bar { background: #dce5e5; }
progress::-webkit-progress-value { background: #059669; }
@media (max-width: 767px) {
  .records, .records tbody, .records tr, .records td { display: block; }
  .records thead { @apply sr-only; }
  .records tr:not(.expanded) { @apply space-y-2 py-4; }
  .records tr:not(.expanded) td { @apply p-0; }
  .records tr:not(.expanded) td:not(:first-child) { @apply flex flex-wrap items-center justify-between gap-1; }
  .records td[data-label]::before { content: attr(data-label); @apply mr-auto text-xs font-normal text-gray-500 dark:text-dark-400; }
}
</style>
