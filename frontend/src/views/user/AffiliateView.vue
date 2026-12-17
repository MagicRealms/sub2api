<template>
  <AppLayout>
    <div v-if="!detail" class="py-12 text-center text-sm text-gray-500 dark:text-dark-300">
      <span v-if="loading" role="status">{{ t('common.loading') }}</span>
      <template v-else>
        <p role="alert">{{ t('affiliate.loadFailed') }}</p>
        <button class="btn btn-secondary mt-3" @click="loadDetail">{{ t('affiliate.retry') }}</button>
      </template>
    </div>
    <div v-else class="mx-auto max-w-6xl space-y-4 text-gray-900 dark:text-dark-50 sm:space-y-5">
      <section class="card border-primary-200 bg-gradient-to-br from-primary-50 to-white p-4 dark:border-primary-800 dark:from-primary-950 dark:to-dark-900 sm:p-6">
        <div class="flex flex-wrap items-center justify-between gap-3">
          <h2 class="heading flex items-center gap-2"><Icon name="gift" class="text-primary-600 dark:text-primary-300" />{{ t('affiliate.invite') }}</h2>
          <button class="text-action" @click="dialog = 'rules'"><Icon name="questionCircle" size="sm" />{{ t('affiliate.rules') }}</button>
        </div>
        <div class="mt-2 flex flex-wrap items-center justify-between gap-4">
          <p class="text-sm leading-6 text-gray-700 dark:text-dark-200">{{ example }}</p>
          <div class="flex min-w-0 flex-wrap items-center gap-x-4 gap-y-2">
            <button class="flex min-h-10 min-w-0 max-w-full items-center gap-2 text-primary-800 dark:text-primary-200"
              :title="t('affiliate.copyCode')" :aria-label="t('affiliate.copyCode')" data-testid="copy-code" @click="copyToClipboard(detail.aff_code, t('affiliate.codeCopied'))">
              <span class="shrink-0 text-xs">{{ t('affiliate.code') }}</span>
              <code class="break-all font-semibold tracking-wide">{{ detail.aff_code }}</code>
              <Icon name="copy" size="sm" class="shrink-0" />
            </button>
            <div class="flex flex-wrap gap-2">
              <button class="btn btn-primary" data-testid="copy-link" @click="copyLink">
                <Icon name="link" size="sm" />{{ t('affiliate.copyLink') }}
              </button>
              <button class="btn btn-secondary" data-testid="show-qr" @click="openQR">
                <svg aria-hidden="true" class="h-4 w-4" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="2">
                  <path d="M2 2h6v6H2zM12 2h6v6h-6zM2 12h6v6H2zM11 12h3v3h4v4m-6-3v3m5-8h2"/>
                </svg>{{ t('affiliate.qr') }}
              </button>
            </div>
          </div>
        </div>
      </section>

      <div class="grid gap-4 lg:grid-cols-2 lg:gap-5">
        <section class="card flex min-w-0 flex-col gap-5 p-4 sm:p-6">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="heading">{{ t('affiliate.wallet') }}</h2>
            <button class="text-action" @click="dialog = 'example'">{{ t('affiliate.exampleTitle') }}</button>
          </div>
          <div class="grid grid-cols-2 divide-x divide-gray-200 dark:divide-dark-700">
            <div class="min-w-0 pr-3" data-testid="available">
              <p class="text-sm">{{ t(detail.transfer_frozen ? 'affiliate.unlocked' : 'affiliate.available') }}</p>
              <strong class="amount text-emerald-700 dark:text-emerald-400">{{ money(detail.aff_quota) }}</strong>
              <p class="hint">{{ t('affiliate.total', { amount: money(detail.aff_history_quota) }) }}</p>
            </div>
            <div class="min-w-0 pl-4 sm:pl-6" data-testid="pending">
              <p class="text-sm">{{ t('affiliate.pending') }}</p>
              <strong class="amount text-amber-700 dark:text-amber-400">{{ money(detail.aff_frozen_quota) }}</strong>
              <p class="hint">{{ unlockHint }}</p>
            </div>
          </div>
          <div v-if="detail.transfer_frozen" role="status" class="mt-auto rounded-xl bg-gray-50 px-4 py-3 dark:bg-dark-800">
            <p class="mb-1 flex items-center gap-1.5 text-sm font-medium"><Icon name="infoCircle" size="sm" />{{ t('affiliate.transfer.paused') }}</p>
            <p class="hint">{{ t('affiliate.transfer.hint') }}</p>
          </div>
          <button v-else class="btn btn-primary mt-auto w-full" data-testid="transfer"
            :disabled="loading || transferring || detail.aff_quota <= 0 || stale" @click="transferQuota">
            {{ transferring ? t('affiliate.transfer.busy') : detail.aff_quota > 0
              ? t('affiliate.transfer.button', { amount: money(detail.aff_quota) }) : t('affiliate.transfer.empty') }}
          </button>
          <button class="btn btn-secondary w-full" data-testid="payout" :disabled="loading || transferring" @click="showPayout = true">
            {{ t('affiliate.payout.title') }}
          </button>
          <button v-if="stale" class="text-action" @click="loadDetail">{{ t('affiliate.retry') }}</button>
        </section>

        <section class="card flex min-w-0 flex-col gap-4 p-4 sm:p-6" data-testid="tier">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <h2 class="heading">{{ t('affiliate.myRate') }}</h2>
            <button v-if="tiered" class="text-action" @click="dialog = 'tiers'">{{ t('affiliate.tiers') }}<Icon name="chevronRight" size="sm" /></button>
          </div>
          <div class="flex flex-wrap items-center gap-x-4 gap-y-2">
            <strong class="text-4xl font-bold tabular-nums text-primary-700 dark:text-primary-300">{{ percent(rate) }}</strong>
            <span v-if="detail.custom_rate" class="tier-mark">{{ t('affiliate.custom') }}</span>
            <span v-else-if="tiered" class="tier-mark">LV.{{ level }}</span>
            <span v-if="nextTier" class="text-sm">
              {{ t('affiliate.next', { amount: money(remaining), rate: percent(nextTier.rate) }) }}
            </span>
            <span v-else-if="tiered" class="text-sm">{{ t('affiliate.maxTier') }}</span>
          </div>
          <div v-if="tiered" class="space-y-2">
            <div class="flex flex-wrap items-center justify-between gap-1 text-sm">
              <span>{{ t('affiliate.qualified') }}</span>
              <b class="break-all tabular-nums">{{ money(qualified) }}<template v-if="nextTier"> / {{ money(nextTier.principal) }}</template></b>
            </div>
            <div class="h-2 overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700" role="progressbar"
              :aria-label="t('affiliate.qualified')" aria-valuemin="0" aria-valuemax="100" :aria-valuenow="tierProgress">
              <div class="h-full rounded-full bg-primary-500" :style="{ width: tierProgress + '%' }"></div>
            </div>
          </div>
          <p class="hint">{{ t(detail.custom_rate ? 'affiliate.customHint' : tiered ? 'affiliate.upgradeHint' : 'affiliate.fixedHint') }}</p>
        </section>
      </div>
      <AffiliatePayoutDialog v-if="showPayout" :quota="stale ? 0 : detail.aff_quota" @refresh="loadDetail" @close="showPayout = false" />
      <AffiliateRecords :count="detail.aff_count" :refresh="revision" />

      <BaseDialog :show="dialog !== null" :title="dialogTitle" width="narrow" @close="dialog = null">
        <div v-if="dialog === 'qr'" class="flex flex-col items-center gap-4 text-center">
          <img v-if="qrImage" class="max-w-full rounded-xl" :src="qrImage" :alt="t('affiliate.qrTitle')" width="240" height="240" />
          <p v-else role="status">{{ qrFailed ? t('affiliate.qrFailed') : t('common.loading') }}</p>
          <p class="hint">{{ t('affiliate.scan') }}</p>
          <code class="max-w-full break-all rounded-lg bg-gray-50 p-2 text-xs dark:bg-dark-800">{{ link }}</code>
          <div class="flex flex-wrap justify-center gap-2">
            <button class="btn btn-primary" @click="copyLink">{{ t('affiliate.copyLink') }}</button>
            <a v-if="qrImage" :href="qrImage" download="invite.png" class="btn btn-secondary">{{ t('affiliate.save') }}</a>
          </div>
        </div>
        <div v-else-if="dialog === 'tiers'" class="space-y-4 text-sm">
          <p>{{ t('affiliate.qualified') }}</p>
          <div v-for="(tier, index) in levels" :key="tier.principal" class="flex flex-wrap items-center gap-3 border-t border-gray-100 pt-3 dark:border-dark-700">
            <span class="font-medium">LV.{{ index + 1 }}</span>
            <span>{{ index === 0 ? t('affiliate.start') : money(tier.principal) }}</span>
            <span v-if="index + 1 === level" class="tier-mark">{{ t('affiliate.current') }}</span>
            <strong class="ml-auto tabular-nums">{{ percent(tier.rate) }}</strong>
          </div>
          <p class="hint">{{ t('affiliate.upgradeHint') }}</p>
        </div>
        <div v-else-if="dialog === 'example'" class="space-y-3 text-sm leading-6">
          <p>{{ example }}</p><p>{{ exampleUnlock }}</p><p>{{ t('affiliate.totalHint') }}</p>
          <p v-if="limits" class="hint">{{ limits }}</p>
        </div>
        <div v-else-if="dialog === 'rules'" class="divide-y divide-gray-100 text-sm dark:divide-dark-700">
          <details v-for="(answer, index) in questions" :key="answer.key" class="py-3" :open="index === 0">
            <summary class="cursor-pointer font-medium">{{ t('affiliate.questions.' + answer.key) }}</summary>
            <p class="mt-2 leading-6 text-gray-600 dark:text-dark-300">{{ answer.text }}</p>
          </details>
        </div>
      </BaseDialog>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import AffiliateRecords from './affiliate/AffiliateRecords.vue'
import { money, percent } from './affiliate/format'
import userAPI from '@/api/user'
import type { UserAffiliateDetail } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { extractApiErrorCode, extractApiErrorMessage } from '@/utils/apiError'

const AffiliatePayoutDialog = defineAsyncComponent(() => import('./affiliate/AffiliatePayoutDialog.vue'))
const showPayout = ref(false)
const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()
const detail = ref<UserAffiliateDetail | null>(null)
const loading = ref(true)
const transferring = ref(false)
const stale = ref(false)
const revision = ref(0)
const dialog = ref<'rules' | 'example' | 'tiers' | 'qr' | null>(null)
const dialogTitle = computed(() => dialog.value ? t('affiliate.' + ({ rules: 'rules', tiers: 'tiers', example: 'exampleTitle', qr: 'qrTitle' })[dialog.value]) : '')
const qrImage = ref('')
const qrFailed = ref(false)
const link = computed(() => {
  const code = detail.value?.aff_code
  return code ? new URL('/i/' + encodeURIComponent(code), window.location.origin).href : ''
})
const rate = computed(() => detail.value?.effective_rebate_rate_percent ?? 0)
const qualified = computed(() => detail.value?.qualified_principal ?? 0)
const tiered = computed(() => !detail.value?.custom_rate && detail.value?.consumption_unlock && !!detail.value.tiers?.length)
const levels = computed(() => [{ principal: 0, rate: detail.value?.base_rate ?? 0 }, ...(detail.value?.tiers ?? [])])
const level = computed(() => levels.value.filter(tier => tier.principal <= qualified.value).length)
const nextTier = computed(() => tiered.value ? detail.value?.next_tier : undefined)
const remaining = computed(() => Math.max(0, Number(((nextTier.value?.principal ?? 0) - qualified.value).toFixed(8))))
const tierProgress = computed(() => nextTier.value ? Math.min(99, Math.floor(qualified.value * 100 / nextTier.value.principal)) : 100)
const example = computed(() => t('affiliate.example', { amount: money(100), reward: money(rate.value) }))
const unlockHint = computed(() => {
  const threshold = detail.value?.unlock_percent
  if (threshold != null && threshold > 0) return t('affiliate.unlock', { threshold: percent(threshold) })
  if (threshold == null && detail.value?.freeze_hours) return t('affiliate.byTime', { hours: detail.value.freeze_hours })
  return t('affiliate.immediate')
})
const exampleUnlock = computed(() => {
  const threshold = detail.value?.unlock_percent
  const explanation = threshold != null && threshold > 0
    ? t('affiliate.useExample', { spend: money(threshold), reward: money(rate.value) }) : unlockHint.value
  return tiered.value ? explanation + ' ' + t('affiliate.addExample', { amount: money(100) }) : explanation
})
const limits = computed(() => {
  const rules: string[] = []
  if (detail.value?.duration_days) rules.push(t('affiliate.duration', { days: detail.value.duration_days }))
  if (detail.value?.per_invitee_cap) rules.push(t('affiliate.cap', { amount: money(detail.value.per_invitee_cap) }))
  return rules.join(' ')
})
const questions = computed(() => [
  { key: 'example', text: [example.value, exampleUnlock.value, limits.value].join(' ') },
  { key: 'unlock', text: unlockHint.value + ' ' + t('affiliate.snapshot') },
  ...(detail.value?.unlock_percent ? [{ key: 'spend', text: t('affiliate.spendHint') }] : []),
  { key: 'eligible', text: t('affiliate.eligible') },
  { key: 'upgrade', text: t(detail.value?.custom_rate ? 'affiliate.customHint' : tiered.value ? 'affiliate.upgradeHint' : 'affiliate.fixedHint') },
  { key: 'transfer', text: t('affiliate.transfer.rule') },
  { key: 'refund', text: t('affiliate.refundHint') },
  { key: 'total', text: t('affiliate.totalHint') },
])

async function copyLink() {
  if (!await copyToClipboard(link.value, t('affiliate.linkCopied')) && dialog.value !== 'qr') await openQR()
}
async function openQR() {
  dialog.value = 'qr'
  qrFailed.value = false
  qrImage.value = ''
  const url = link.value
  try {
    const QRCode = await import('qrcode')
    const image = await QRCode.default.toDataURL(url, { width: 480, margin: 4, errorCorrectionLevel: 'M' })
    if (url === link.value) qrImage.value = image
  } catch {
    qrFailed.value = true
  }
}
async function loadDetail() {
  loading.value = true
  try {
    detail.value = await userAPI.getAffiliateDetail()
    stale.value = false
    revision.value++
  } catch (error) {
    stale.value = true
    appStore.showError(extractApiErrorMessage(error, t('affiliate.loadFailed')))
  } finally {
    loading.value = false
  }
}
async function transferQuota() {
  if (!detail.value || detail.value.aff_quota <= 0 || detail.value.transfer_frozen || transferring.value || stale.value) return
  transferring.value = true
  try {
    const result = await userAPI.transferAffiliateQuota()
    appStore.showSuccess(t('affiliate.transfer.success', { amount: money(result.transferred_quota) }))
    await Promise.all([loadDetail(), authStore.refreshUser().catch(() => undefined)])
  } catch (error) {
    if (extractApiErrorCode(error) === 'AFFILIATE_TRANSFER_FROZEN') {
      appStore.showError(t('affiliate.transfer.paused'))
      await loadDetail()
    } else {
      appStore.showError(extractApiErrorMessage(error, t('affiliate.transferFailed')))
    }
  } finally {
    transferring.value = false
  }
}
onMounted(loadDetail)
</script>

<style scoped>
.heading { @apply text-base font-semibold sm:text-lg; }
.text-action { @apply inline-flex min-h-8 items-center gap-1 text-sm font-medium text-primary-700 hover:underline dark:text-primary-300; }
.hint { @apply text-xs leading-5 text-gray-500 dark:text-dark-400 sm:text-sm; }
.amount { @apply my-1 block break-all text-2xl font-semibold tabular-nums xl:text-3xl; }
.tier-mark { @apply rounded-full bg-primary-50 px-2.5 py-1 text-xs font-semibold text-primary-800 dark:bg-primary-900 dark:text-primary-200; }
</style>
