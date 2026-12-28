<template>
  <BaseDialog
    :show="true"
    :title="t('admin.subscriptions.renewal.title')"
    width="narrow"
    :show-close-button="!saving"
    :close-on-escape="!saving"
    @close="emit('close')"
  >
    <div class="space-y-4 text-sm leading-6 text-gray-700 dark:text-dark-200" aria-live="polite">
      <p v-if="error" role="alert" class="text-red-600 dark:text-red-400">{{ error }}</p>
      <p v-else-if="!plan">{{ t('common.loading') }}</p>
      <p v-else-if="!plan.count">{{ t('admin.subscriptions.renewal.empty') }}</p>
      <template v-else>
        <div class="flex items-center gap-3 rounded-xl border border-primary-100 bg-primary-50/70 p-4 dark:border-primary-800 dark:bg-primary-900/20">
          <Icon name="calendar" class="shrink-0 text-primary-600 dark:text-primary-400" size="lg" />
          <div>
            <p class="text-xs text-gray-500 dark:text-dark-300">{{ t('admin.subscriptions.renewal.deadline') }}</p>
            <time class="mt-1 block text-xl font-semibold tabular-nums text-gray-900 dark:text-white" :datetime="plan.expires_at">
              {{ formatDeadline(plan.expires_at) }}
            </time>
          </div>
        </div>
        <div class="space-y-1">
          <p class="font-semibold">{{ t('admin.subscriptions.renewal.scope', { count: plan.count }) }}</p>
          <p>{{ t('admin.subscriptions.renewal.reset') }}</p>
          <p v-if="plan.reactivated">{{ t('admin.subscriptions.renewal.reactivate', { count: plan.reactivated }) }}</p>
          <p v-if="plan.suspended">{{ t('admin.subscriptions.renewal.suspended', { count: plan.suspended }) }}</p>
        </div>
        <p v-if="plan.shortened" class="flex items-start gap-2 rounded-xl bg-amber-50 px-3 py-2.5 text-amber-800 dark:bg-amber-900/30 dark:text-amber-200">
          <Icon name="exclamationTriangle" class="mt-1 shrink-0" size="sm" />
          {{ t('admin.subscriptions.renewal.shorten', { count: plan.shortened }) }}
        </p>
      </template>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" data-test="cancel-renewal" :disabled="saving" @click="emit('close')">
        {{ t('common.cancel') }}
      </button>
      <button v-if="error" type="button" class="btn btn-primary" data-test="preview-again" @click="preview">
        {{ t('admin.subscriptions.renewal.previewAgain') }}
      </button>
      <button v-else type="button" class="btn btn-primary" data-test="confirm-renewal" :disabled="!plan?.count || saving" @click="confirm">
        {{ t(saving ? 'admin.subscriptions.renewal.saving' : 'admin.subscriptions.renewal.confirm') }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { SubscriptionRenewal } from '@/api/admin/subscriptions'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'

const emit = defineEmits<{ close: []; completed: [] }>()
const { t } = useI18n()
const app = useAppStore()
const plan = ref<SubscriptionRenewal | null>(null)
const saving = ref(false)
const error = ref('')

// The server returns the Beijing boundary with its offset. Keep that wall
// time even if the browser is in a different time zone.
const formatDeadline = (value: string) => value.slice(0, 16).replace(/-/g, '/').replace('T', ' ')

async function preview() {
  error.value = ''
  plan.value = null
  try {
    plan.value = await adminAPI.subscriptions.previewRenewal()
  } catch {
    error.value = t('admin.subscriptions.renewal.previewError')
  }
}

async function confirm() {
  if (saving.value || !plan.value?.count || error.value) return
  saving.value = true
  try {
    const result = await adminAPI.subscriptions.renewAll(plan.value.revision)
    app.showSuccess(t('admin.subscriptions.renewal.success', {
      count: result.count,
      date: formatDeadline(result.expires_at)
    }))
    emit('completed')
  } catch (err) {
    error.value = (err as { reason?: string })?.reason === 'SUBSCRIPTION_RENEWAL_CHANGED'
      ? t('admin.subscriptions.renewal.changed')
      : t('admin.subscriptions.renewal.submitError')
  } finally {
    saving.value = false
  }
}

onMounted(preview)
</script>
