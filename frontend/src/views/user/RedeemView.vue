<template>
  <AppLayout>
    <div class="market-theme member-page">
      <div class="redeem-top">
        <section class="member-sheet">
          <MemberHeading icon="gift" primary :title="t('redeem.title')" :description="t('redeem.redeemCodeHint')" />
          <div class="member-body">
            <form class="redeem-form" @submit.prevent="handleRedeem">
              <label for="code" class="code-input">
                <Icon name="key" size="md" />
                <span class="sr-only">{{ t('redeem.redeemCodeLabel') }}</span>
                <input
                  id="code"
                  v-model="redeemCode"
                  type="text"
                  autocomplete="off"
                  autocapitalize="off"
                  spellcheck="false"
                  :placeholder="t('redeem.redeemCodePlaceholder')"
                  :disabled="submitting"
                  required
                />
              </label>
              <button type="submit" :disabled="!redeemCode || submitting" class="member-action is-primary">
                <Icon :name="submitting ? 'refresh' : 'arrowRight'" size="sm" :class="{ 'animate-spin': submitting }" />
                {{ submitting ? t('redeem.redeeming') : t('redeem.redeemButton') }}
              </button>
            </form>
            <MemberEntry variant="funds" />
            <details class="code-help member-note">
              <summary><Icon name="infoCircle" size="sm" />{{ t('redeem.aboutCodes') }}<Icon name="chevronDown" size="sm" /></summary>
              <ul class="list-disc space-y-1 pl-5 pt-2">
                <li>{{ t('redeem.codeRule1') }}</li>
                <li>{{ t('redeem.codeRule2') }}</li>
                <li>{{ t('redeem.codeRule4') }}</li>
                <li>{{ t('redeem.codeRule3') }} <b v-if="contactInfo">{{ contactInfo }}</b></li>
              </ul>
            </details>
          </div>
        </section>
        <aside class="member-sheet balance-panel">
          <div>
            <h2 class="member-caption"><Icon name="creditCard" size="md" />{{ t('redeem.currentBalance') }}</h2>
            <strong class="member-value">${{ user?.balance?.toFixed(2) || '0.00' }}</strong>
          </div>
          <div>
            <span class="member-caption"><Icon name="bolt" size="md" />{{ t('redeem.concurrency') }}</span>
            <strong class="member-value">{{ effectiveConcurrency }} <small>{{ t('redeem.requests') }}</small></strong>
          </div>
        </aside>
      </div>

      <transition name="fade">
        <section v-if="redeemResult" class="member-sheet member-body feedback" role="status">
          <Icon name="checkCircle" size="lg" class="shrink-0" />
          <div>
            <h2 class="font-bold">{{ t('redeem.redeemSuccess') }}</h2>
            <p>{{ redeemResult.message }}</p>
            <div class="mt-2 flex flex-wrap gap-x-6 gap-y-1 font-medium">
              <p v-if="redeemResult.type === 'balance'">
                {{ t('redeem.added') }} ${{ redeemResult.value.toFixed(2) }}
              </p>
              <p v-else-if="redeemResult.type === 'concurrency'">
                {{ t('redeem.added') }} {{ redeemResult.value }} {{ t('redeem.concurrentRequests') }}
              </p>
              <p v-else-if="redeemResult.type === 'subscription'">
                {{ t('redeem.subscriptionAssigned') }}
                <span v-if="redeemResult.group_name"> · {{ redeemResult.group_name }}</span>
                <span v-if="redeemResult.validity_days">
                  ({{ t('redeem.subscriptionDays', { days: redeemResult.validity_days }) }})
                </span>
              </p>
              <p v-if="redeemResult.new_balance !== undefined">
                {{ t('redeem.newBalance') }} ${{ redeemResult.new_balance.toFixed(2) }}
              </p>
              <p v-if="redeemResult.new_concurrency !== undefined">
                {{ t('redeem.newConcurrency') }} {{ redeemResult.new_concurrency }} {{ t('redeem.requests') }}
              </p>
            </div>
          </div>
        </section>
      </transition>

      <transition name="fade">
        <section v-if="errorMessage" role="alert" class="member-sheet member-body feedback is-error">
          <Icon name="exclamationCircle" size="lg" class="shrink-0" />
          <div>
            <h2 class="font-bold">{{ t('redeem.redeemFailed') }}</h2>
            <p>{{ errorMessage }}</p>
          </div>
        </section>
      </transition>

      <section class="member-sheet">
        <MemberHeading icon="clock" :title="t('redeem.recentActivity')">
          <span class="member-note">{{ t('common.total') }} {{ historyTotal }} {{ t('pagination.results') }}</span>
        </MemberHeading>
        <div v-if="loadingHistory" role="status" class="member-empty">
          <Icon name="refresh" size="md" class="animate-spin" />{{ t('common.loading') }}
        </div>
        <ul v-else-if="history.length">
          <li v-for="item in history" :key="item.id" class="history-row">
            <div class="history-label">
              <span class="member-symbol" :class="{ money: isBalanceType(item.type), plan: isSubscriptionType(item.type) }">
                <Icon :name="isBalanceType(item.type) ? 'dollar' : isSubscriptionType(item.type) ? 'badge' : 'bolt'" size="md" />
              </span>
              <div>
                <strong>{{ getHistoryItemTitle(item) }}</strong>
                <p class="member-note">{{ formatDateTime(item.used_at) }}</p>
              </div>
            </div>
            <div class="history-source">
              <code v-if="!isAdminAdjustment(item.type)">{{ item.gift_code || item.code.slice(0, 8) + '...' }}</code>
              <span v-else>{{ t('redeem.adminAdjustment') }}</span>
              <p v-if="item.notes" class="member-note" :title="item.notes">{{ item.notes }}</p>
            </div>
            <strong class="history-value" :class="{ negative: item.value < 0 }">{{ formatHistoryValue(item) }}</strong>
          </li>
        </ul>
        <div v-else class="member-empty">
          <Icon name="inbox" size="lg" />{{ t('redeem.historyWillAppear') }}
        </div>
        <div class="member-body history-footer">
          <label class="member-caption">
            {{ t('pagination.perPage') }}
            <span class="relative">
              <select v-model="historyPageSize" :disabled="loadingHistory || submitting" @change="fetchHistory(1)">
                <option v-for="size in [20, 50, 100]" :key="size" :value="size">{{ size }}</option>
              </select>
              <Icon name="chevronDown" size="sm" class="pointer-events-none absolute right-2 top-1/2 -translate-y-1/2" />
            </span>
          </label>
          <div class="flex items-center gap-3">
            <button
              class="member-action"
              :disabled="loadingHistory || submitting || historyPage <= 1"
              @click="fetchHistory(historyPage - 1)"
            ><Icon name="chevronLeft" size="sm" />{{ t('pagination.previous') }}</button>
            <span class="member-note">{{ historyPage }}</span>
            <button
              class="member-action"
              :disabled="loadingHistory || submitting || historyPage * historyPageSize >= historyTotal"
              @click="fetchHistory(historyPage + 1)"
            >{{ t('pagination.next') }}<Icon name="chevronRight" size="sm" /></button>
          </div>
        </div>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import MemberEntry from '@/features/membership/MemberEntry.vue'
import { useMembership } from '@/features/membership/useMembership'
import { useAuthStore } from '@/stores/auth'
import { useAppStore } from '@/stores/app'
import { useSubscriptionStore } from '@/stores/subscriptions'
import { redeemAPI, authAPI, type RedeemHistoryItem } from '@/api'
import AppLayout from '@/components/layout/AppLayout.vue'
import MemberHeading from '@/components/user/MemberHeading.vue'
import '@/styles/member-pages.css'
import Icon from '@/components/icons/Icon.vue'
import { formatDateTime } from '@/utils/format'

const { t } = useI18n()
const authStore = useAuthStore()
const { refresh: refreshMembership, effectiveConcurrency } = useMembership()
const appStore = useAppStore()
const subscriptionStore = useSubscriptionStore()

const user = computed(() => authStore.user)

const redeemCode = ref('')
const submitting = ref(false)
const redeemResult = ref<{
  message: string
  type: string
  value: number
  new_balance?: number
  new_concurrency?: number
  group_name?: string
  validity_days?: number
} | null>(null)
const errorMessage = ref('')

// History data
const history = ref<RedeemHistoryItem[]>([])
const loadingHistory = ref(false)
const historyPage = ref(1)
const historyPageSize = ref(20)
const historyTotal = ref(0)
let historyRequest = 0
let loadedHistoryPageSize = 20
const contactInfo = ref('')

// Helper functions for history display
const isBalanceType = (type: string) => {
  return type === 'balance' || type === 'admin_balance'
}

const isSubscriptionType = (type: string) => {
  return type === 'subscription'
}

const isAdminAdjustment = (type: string) => {
  return type === 'admin_balance' || type === 'admin_concurrency'
}

const getHistoryItemTitle = (item: RedeemHistoryItem) => {
  if (item.gift_code) return t('redeem.giftReceived')
  if (item.type === 'balance') {
    return t('redeem.balanceAddedRedeem')
  } else if (item.type === 'admin_balance') {
    return item.value >= 0 ? t('redeem.balanceAddedAdmin') : t('redeem.balanceDeductedAdmin')
  } else if (item.type === 'concurrency') {
    return t('redeem.concurrencyAddedRedeem')
  } else if (item.type === 'admin_concurrency') {
    return item.value >= 0 ? t('redeem.concurrencyAddedAdmin') : t('redeem.concurrencyReducedAdmin')
  } else if (item.type === 'subscription') {
    return t('redeem.subscriptionAssigned')
  }
  return t('common.unknown')
}

const formatHistoryValue = (item: RedeemHistoryItem) => {
  if (isBalanceType(item.type)) {
    const sign = item.value >= 0 ? '+' : ''
    return `${sign}$${item.value.toFixed(2)}`
  } else if (isSubscriptionType(item.type)) {
    // 订阅类型显示有效天数和分组名称
    const days = item.validity_days || Math.round(item.value)
    const groupName = item.group?.name || ''
    return groupName ? `${days}${t('redeem.days')} - ${groupName}` : `${days}${t('redeem.days')}`
  } else {
    const sign = item.value >= 0 ? '+' : ''
    return `${sign}${item.value} ${t('redeem.requests')}`
  }
}

const fetchHistory = async (page = 1) => {
  const request = ++historyRequest
  const pageSize = historyPageSize.value
  loadingHistory.value = true
  try {
    const result = await redeemAPI.getHistory(page, pageSize)
    if (request !== historyRequest) return
    history.value = result.items
    historyTotal.value = result.total
    historyPage.value = page
    historyPageSize.value = pageSize
    loadedHistoryPageSize = pageSize
  } catch (error) {
    if (request !== historyRequest) return
    historyPageSize.value = loadedHistoryPageSize
    appStore.showError(t('redeem.historyLoadFailed'))
    console.error('Failed to fetch history:', error)
  } finally {
    if (request === historyRequest) loadingHistory.value = false
  }
}

const handleRedeem = async () => {
  if (!redeemCode.value.trim()) {
    appStore.showError(t('redeem.pleaseEnterCode'))
    return
  }

  submitting.value = true
  errorMessage.value = ''
  redeemResult.value = null

  try {
    const result = await redeemAPI.redeem(redeemCode.value.trim())

    redeemResult.value = result
    if (result.type === 'balance') void refreshMembership(true)

    // Refresh user data to get updated balance/concurrency
    try {
      await authStore.refreshUser()
    } catch (error) {
      console.error('Failed to refresh user after redeem:', error)
      appStore.showWarning(t('redeem.userRefreshFailed'))
    }

    // If subscription type, immediately refresh subscription status
    if (result.type === 'subscription') {
      try {
        await subscriptionStore.fetchActiveSubscriptions(true) // force refresh
      } catch (error) {
        console.error('Failed to refresh subscriptions after redeem:', error)
        appStore.showWarning(t('redeem.subscriptionRefreshFailed'))
      }
    }

    // Clear the input
    redeemCode.value = ''

    // Refresh history
    await fetchHistory()

    // Show success toast
    appStore.showSuccess(t('redeem.codeRedeemSuccess'))
  } catch (error: any) {
    const messages: Record<string, string> = {
      PROMO_CODE_ALREADY_USED: t('redeem.giftAlreadyClaimed'),
      PROMO_CODE_MAX_USED: t('redeem.giftExhausted'),
      PROMO_CODE_DISABLED: t('redeem.giftDisabled'),
      PROMO_CODE_EXPIRED: t('redeem.giftExpired'),
      REDEEM_CODE_NOT_FOUND: t('redeem.codeNotFound')
    }
    errorMessage.value = messages[error.reason] || error.response?.data?.detail || t('redeem.failedToRedeem')

    appStore.showError(t('redeem.redeemFailed'))
  } finally {
    submitting.value = false
  }
}

onMounted(async () => {
  fetchHistory()
  try {
    const settings = await authAPI.getPublicSettings()
    contactInfo.value = settings.contact_info || ''
  } catch (error) {
    console.error('Failed to load contact info:', error)
  }
})
</script>

<style scoped>
.redeem-top { display: grid; grid-template-columns: minmax(0, 1.55fr) minmax(340px, 1fr); gap: 14px; }
.redeem-form, .code-input, .code-help summary, .feedback, .history-label, .history-footer {
  display: flex;
  align-items: center;
  gap: 11px;
}
.redeem-form .member-action { min-height: 44px; min-width: 105px; font-size: 14px; }
.code-input {
  min-width: 0;
  flex: 1;
  min-height: 44px;
  padding-inline: 13px;
  background: var(--wash);
  border: 1px solid var(--line);
  border-radius: 11px;
  color: var(--muted);
}
.code-input:focus-within {
  background: var(--surface);
  color: var(--blue);
  border-color: var(--highlight);
  box-shadow: 0 0 0 3px var(--soft);
}
.code-input input {
  flex: 1;
  min-width: 0;
  padding: 0;
  background: transparent;
  color: var(--ink);
  font: 15px/1.5 ui-monospace, monospace;
  border: 0;
  outline: none;
  box-shadow: none;
}
.code-input input::placeholder { color: var(--muted); font: 14px/1.5 system-ui, sans-serif; }
.code-help { padding-top: 12px; }
.code-help summary { width: fit-content; gap: 6px; cursor: pointer; list-style: none; }
.code-help summary::-webkit-details-marker { display: none; }
.code-help summary:hover, .code-help[open] summary { color: var(--blue); }
.code-help[open] summary svg:last-child { transform: rotate(180deg); }
.balance-panel {
  display: grid;
  grid-template-columns: 1.3fr 1fr;
  align-items: center;
  padding: 20px var(--pad);
  background:
    radial-gradient(circle, color-mix(in srgb, var(--brand-line) 23%, transparent) 1px, transparent 1.2px) right top / 14px 14px,
    linear-gradient(110deg, var(--surface), var(--soft));
}
.balance-panel > div + div { padding-left: var(--pad); border-left: 1px solid var(--line); }
.balance-panel .member-value { margin-top: 10px; }
.balance-panel > div:first-child strong { color: var(--blue); }
.balance-panel small { color: var(--muted); font-size: 13px; font-weight: 500; letter-spacing: 0; }
.feedback { align-items: start; color: var(--success); }
.feedback.is-error, .history-value.negative { color: #ca403f; }
.dark .feedback.is-error, .dark .history-value.negative { color: #ff908b; }
.history-row {
  display: grid;
  align-items: center;
  gap: 14px;
  grid-template-columns: minmax(220px, 1fr) 1fr minmax(120px, .8fr);
  padding: 14px var(--pad);
  font-variant-numeric: tabular-nums;
}
.history-row + .history-row, .history-footer { border-top: 1px solid var(--line); }
.history-row:hover { background: var(--wash); }
.history-label strong { font-weight: 600; }
.history-label .money { background: color-mix(in srgb, var(--success) 10%, transparent); color: var(--success); }
.history-label .plan { background: #9373ef1c; color: #8862df; }
.dark .history-label .plan { color: #bda3ff; }
.history-source { color: var(--muted); font-size: 13px; }
.history-source code { background: var(--wash); padding: 3px 7px; border: 1px solid var(--line); border-radius: 6px; }
.history-source p { margin-top: 4px; }
.history-value { color: var(--success); text-align: right; font-size: 16px; }
.history-footer { justify-content: space-between; flex-wrap: wrap; }
.history-footer select {
  appearance: none;
  background: var(--surface);
  color: var(--ink);
  border-radius: 9px;
  border: 1px solid var(--line);
  padding: 7px 28px 7px 12px;
}
@container member (max-width: 840px) {
  .redeem-top { grid-template-columns: minmax(0,1fr); }
}
@container member (max-width: 620px) {
  .history-row { grid-template-columns: 1fr auto; gap: 8px; }
  .history-value { grid-row: 1; grid-column: 2; max-width: 32cqi; font-size: 14px; }
  .history-source { grid-column: 1 / -1; padding-left: 40px; }
  .history-label { font-size: 13px; gap: 8px; }
  .history-row .member-note { font-size: 12px; }
  .redeem-form { gap: 7px; }
  .code-input { padding-inline: 9px; gap: 7px; }
  .code-input input { font-size: 16px; }
  .redeem-form .member-action { min-width: auto; }
  .balance-panel { padding-block: 16px; }
  .balance-panel .member-value { margin-top: 4px; }
}
@media (prefers-reduced-motion: no-preference) {
  .fade-enter-active { transition: opacity .18s ease, transform .18s ease; }
  .fade-enter-from { opacity: 0; transform: translateY(-5px); }
}
</style>
