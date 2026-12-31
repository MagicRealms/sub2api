<template>
  <BaseDialog :show="true" :title="t('affiliate.payout.queue')" width="wide" @close="!saving && emit('close')">
    <div class="space-y-4 text-sm">
      <div class="flex flex-wrap items-center gap-2">
        <select v-model="status" class="input max-w-48" :disabled="loading || saving" @change="load(1)">
          <option v-for="s in statuses" :key="s" :value="s">{{ t('affiliate.payout.' + (s || 'allStates')) }}</option>
        </select>
        <button class="btn btn-secondary" :disabled="loading || saving" @click="reload">{{ t('common.refresh') }}</button>
        <span class="text-gray-500">{{ t('affiliate.payout.total', { n: total }) }}</span>
      </div>
      <p class="rounded-lg bg-amber-50 p-3 leading-6 text-amber-800 dark:bg-amber-900/30 dark:text-amber-200">{{ t('affiliate.payout.manual') }}</p>
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <p v-else-if="!rows.length" class="text-gray-500">{{ t('affiliate.payout.empty') }}</p>
      <article v-for="row in rows" :key="row.id" class="space-y-3 border-t border-gray-200 pt-3 dark:border-dark-700">
        <div class="flex flex-wrap items-center gap-3">
          <div class="min-w-0 flex-1 basis-48 break-all">
            <strong>{{ row.email }}</strong> · UID {{ row.user_id }}
            <p class="mt-1 text-xs text-gray-500">#{{ row.id }} · {{ formatDateTime(row.created_at) }}</p>
          </div>
          <div>
            <strong class="tabular-nums">{{ displayAmount(row.amount) }}</strong> · {{ t('affiliate.payout.' + row.method) }}
            <p class="text-xs text-gray-500">{{ t('affiliate.payout.' + row.status) }}
              <span v-if="row.reviewer_id"> · {{ t('affiliate.payout.operator') }} #{{ row.reviewer_id }}</span>
            </p>
          </div>
          <button v-if="row.status === 'pending' || (row.status === 'approved' && row.reviewer_id === auth.user?.id)"
            class="btn btn-secondary" :disabled="saving" @click="select(row.id)">
            {{ t(selected === row.id ? 'common.close' : 'affiliate.payout.process') }}
          </button>
        </div>
        <p v-if="row.rejection_reason" class="break-all text-red-600">{{ row.rejection_reason }}</p>
        <p v-if="row.payment_reference" class="break-all">{{ t('affiliate.payout.reference') }} · {{ row.payment_reference }}</p>
        <div v-if="selected === row.id" class="grid items-center gap-4 rounded-xl bg-gray-50 p-4 dark:bg-dark-800 sm:grid-cols-2">
          <img v-if="url" :src="url" class="mx-auto max-h-96 max-w-full rounded-lg" :alt="t('affiliate.payout.code')" />
          <p v-else role="status">{{ t(codeFailed ? 'affiliate.payout.PAYOUT_NOT_FOUND' : 'common.loading') }}</p>
          <form class="space-y-3" @submit.prevent="submit(row)">
            <div class="flex flex-wrap gap-2">
              <button v-for="d in choices(row)" :key="d" type="button" class="btn" :disabled="saving || (!url && d !== 'reject')"
                :class="decision === d ? 'btn-primary' : 'btn-secondary'" @click="decision = d; note = ''">
                {{ t('affiliate.payout.' + (d === 'paid' ? 'markPaid' : d)) }}
              </button>
            </div>
            <template v-if="decision">
              <label v-if="decision !== 'approve'" class="block">
                {{ t('affiliate.payout.' + (decision === 'reject' ? 'reason' : 'reference')) }}
                <input v-model.trim="note" class="input mt-1" :maxlength="decision === 'reject' ? 300 : 100" :disabled="saving" required />
              </label>
              <button class="btn btn-primary w-full" type="submit" :disabled="saving || (decision !== 'approve' && !note)">
                {{ t(confirmLabel[decision]) }}
              </button>
            </template>
          </form>
        </div>
      </article>
      <div v-if="pages > 1" class="flex items-center justify-between">
        <button class="btn btn-secondary" :disabled="page <= 1 || loading || saving" @click="load(page - 1)">←</button>
        <span>{{ page }} / {{ pages }}</span>
        <button class="btn btn-secondary" :disabled="page >= pages || loading || saving" @click="load(page + 1)">→</button>
      </div>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { onMounted, onUnmounted, ref } from 'vue'
import { usePayoutReview } from '@/composables/usePayoutReview'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { formatDateTime } from '@/utils/format'
import { displayAmount, payoutAPI, payoutError, type Payout, type PayoutDecision, type PayoutStatus } from '@/api/affiliatePayout'

const emit = defineEmits<{ close: []; changed: [] }>()
const { t } = useI18n()
const auth = useAuthStore()
const app = useAppStore()
const confirmLabel = {
  approve: 'affiliate.payout.confirm_approve',
  reject: 'affiliate.payout.confirm_reject',
  paid: 'affiliate.payout.confirm_paid'
}
const statuses = ['pending', 'approved', 'paid', 'rejected', ''] as const
const { counts, refresh } = usePayoutReview()
const status = ref<PayoutStatus | ''>(!counts.value.pending && counts.value.awaiting_me ? 'approved' : 'pending')
const rows = ref<Payout[]>([])
const page = ref(1)
const pages = ref(1)
const total = ref(0)
const selected = ref(0)
const url = ref('')
const note = ref('')
const decision = ref<PayoutDecision>()
const saving = ref(false)
const loading = ref(false)
const codeFailed = ref(false)
let sequence = 0
function choices(row: Payout): PayoutDecision[] {
  return row.status === 'pending' ? ['approve', 'reject'] : ['paid', 'reject']
}
function clear() {
  sequence++
  selected.value = 0
  decision.value = undefined
  note.value = ''
  codeFailed.value = false
  if (url.value) URL.revokeObjectURL(url.value)
  url.value = ''
}
async function select(id: number) {
  const same = selected.value === id
  clear()
  if (same) return
  selected.value = id
  const seq = sequence
  try {
    const blob = await payoutAPI.code(id)
    if (seq === sequence) url.value = URL.createObjectURL(blob)
  } catch {
    if (seq === sequence) codeFailed.value = true
  }
}
async function load(target: number) {
  clear()
  loading.value = true
  rows.value = []
  try {
    const data = await payoutAPI.list(target, status.value)
    rows.value = data.items
    total.value = data.total
    pages.value = data.pages
    page.value = target
  } catch (err) { app.showError(t(payoutError(err))) }
  finally { loading.value = false }
}
async function submit(row: Payout) {
  const action = decision.value
  if (saving.value || !action || (action !== 'approve' && !note.value)) return
  saving.value = true
  try {
    await payoutAPI.review(row.id, action, note.value)
    app.showSuccess(t('affiliate.payout.saved'))
    emit('changed')
    if (action === 'approve') status.value = 'approved'
    await load(1)
  } catch (err) {
    app.showError(t(payoutError(err)))
    if ((err as { reason?: string }).reason === 'PAYOUT_STATE') await load(1)
  } finally {
    saving.value = false
    void refresh(true)
  }
}
function reload() {
  void refresh()
  void load(page.value)
}
onMounted(reload)
onUnmounted(clear)
</script>
