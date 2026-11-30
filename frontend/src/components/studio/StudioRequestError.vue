<template>
  <div role="alert" class="studio-request-error">
    <p v-if="error.publicMessage" class="whitespace-pre-line font-medium">{{ error.publicMessage }}</p>
    <template v-else>
      <strong>{{ t(`testCenter.gatewayErrors.${error.code}.title`) }}</strong>
      <p>{{ t(hintKey) }}</p>
    </template>
    <p v-if="error.diagnostics.retryAfter">
      {{ t('testCenter.retryAfter', { seconds: error.diagnostics.retryAfter }) }}
    </p>

    <div v-if="recharge || subscriptions || error.manageKey || $slots.actions" class="studio-error-actions">
      <RouterLink v-if="recharge" to="/purchase">{{ t('testCenter.recharge') }}</RouterLink>
      <RouterLink v-if="subscriptions" to="/subscriptions">{{ t('testCenter.viewSubscriptions') }}</RouterLink>
      <RouterLink v-if="error.manageKey" to="/keys">{{ t('testCenter.manageKeys') }}</RouterLink>
      <slot name="actions" />
    </div>
    <details v-if="diagnostics.length">
      <summary>{{ t('testCenter.errorDetails') }}</summary>
      <dl>
        <template v-for="item in diagnostics" :key="item.label">
          <dt>{{ item.label }}</dt><dd>{{ item.value }}</dd>
        </template>
      </dl>
      <button type="button" class="font-semibold underline" @click="copyDetails">{{ t('testCenter.copyErrorDetails') }}</button>
    </details>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import type { TestCenterError } from '@/api/testCenterErrors'
import { useClipboard } from '@/composables/useClipboard'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ error: TestCenterError }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const appStore = useAppStore()
const recharge = computed(() => props.error.code === 'insufficientBalance' &&
  appStore.cachedPublicSettings?.payment_enabled === true && appStore.cachedPublicSettings?.payment_balance_disabled !== true)
const subscriptions = computed(() => props.error.code === 'subscriptionUnavailable' &&
  appStore.cachedPublicSettings?.subscription_enabled !== false)
const hintKey = computed(() => props.error.code === 'insufficientBalance' && !recharge.value
  ? 'testCenter.balanceUnavailableHint'
  : `testCenter.gatewayErrors.${props.error.code}.hint`)

const diagnostics = computed(() => {
  const { status, reason, gatewayCode, requestId } = props.error.diagnostics
  const items: Array<{ label: string; value: string }> = []
  const code = reason || gatewayCode
  if (status) items.push({ label: t('testCenter.httpStatus'), value: String(status) })
  if (code) items.push({ label: t('testCenter.errorCode'), value: code })
  if (requestId) items.push({ label: t('testCenter.requestId'), value: requestId })
  return items
})

function copyDetails() {
  void copyToClipboard(diagnostics.value.map(item => `${item.label} ${item.value}`).join('\n'))
}
</script>

<style scoped>
.studio-request-error {
  @apply rounded-xl bg-red-50 px-3 py-2 text-xs leading-5 text-red-700 dark:bg-red-900/20 dark:text-red-300;
  overflow-wrap: anywhere;
  flex-shrink: 0;
}
.studio-request-error strong { @apply block text-sm font-semibold; }
.studio-error-actions { @apply mt-1 flex flex-wrap items-center gap-x-3 font-semibold underline; }
.studio-request-error details { @apply mt-1; }
.studio-request-error summary { @apply w-fit cursor-pointer; }
.studio-request-error dl { @apply mb-1 grid grid-cols-[auto_minmax(0,1fr)] gap-x-3; }
.studio-request-error dd { @apply font-mono; }
</style>
