<template>
  <BaseDialog
    show width="narrow" :title="t(replacement ? 'keys.rotated' : 'keys.rotateTitle')"
    :show-close-button="!saving" :close-on-escape="!saving" @close="close"
  >
    <div class="rotation" data-testid="rotation-dialog">
      <div class="summary">
        <Icon :name="replacement ? 'checkCircle' : 'key'" size="md" />
        <strong>{{ target.name }}</strong>
        <code v-if="!replacement">{{ maskApiKey(target.key) }}</code>
      </div>
      <template v-if="replacement">
        <p>{{ t('keys.rotateNext') }}</p>
        <button type="button" class="btn btn-secondary w-full" data-testid="copy-new-key" @click="copyNew">
          <Icon :name="copied ? 'check' : 'copy'" size="sm" />
          {{ t(copied ? 'common.copiedToClipboard' : 'keys.copyNew') }}
        </button>
      </template>
      <template v-else>
        <p>{{ t('keys.rotatePreserved') }}</p>
        <div class="warning"><Icon name="exclamationTriangle" size="sm" />{{ t('keys.rotateWarning') }}</div>
      </template>
    </div>
    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" :disabled="saving" data-testid="rotate-cancel" @click="close">
          {{ t(replacement ? 'common.close' : 'common.cancel') }}
        </button>
        <button v-if="!replacement" type="button" class="btn btn-primary" :disabled="saving" data-testid="rotate-confirm" @click="confirm">
          <Icon name="refresh" :class="{ 'motion-safe:animate-spin': saving }" size="sm" />
          {{ t('keys.confirmRotate') }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { keysAPI } from '@/api'
import { useAppStore } from '@/stores/app'
import { useClipboard } from '@/composables/useClipboard'
import { maskApiKey } from '@/utils/maskApiKey'
import type { ApiKey } from '@/types'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ target: Pick<ApiKey, 'id' | 'name' | 'key'> }>()
const emit = defineEmits<{
  close: []
  reload: []
  rotated: [updated: Pick<ApiKey, 'id' | 'key' | 'updated_at'>]
}>()
const { t } = useI18n()
const { copyToClipboard, copied } = useClipboard()
const appStore = useAppStore()
const saving = ref(false)
const replacement = ref('')

function close() {
  if (!saving.value) emit('close')
}
function copyNew() {
  void copyToClipboard(replacement.value, null)
}
async function confirm() {
  if (saving.value || replacement.value) return
  saving.value = true
  try {
    const updated = await keysAPI.rotate(props.target.id, props.target.key)
    replacement.value = updated.key
    emit('rotated', updated)
  } catch (error) {
    const conflict = (error as { status?: number })?.status === 409
    appStore.showError(t(conflict ? 'keys.rotateChanged' : 'keys.rotateFailed'))
    emit('close')
    emit('reload')
  } finally {
    saving.value = false
  }
}
</script>

<style scoped>
.rotation { display: grid; gap: 16px; color: var(--sw-ink); font-size: 14px; line-height: 1.7; overflow-wrap: anywhere }
.summary,.warning { display: flex; align-items: center; gap: 9px; padding: 12px 14px; border-radius: 12px }
.summary { background: #649cf012; border: 1px solid var(--sw-line) }
.summary svg { color: var(--sw-mint) }
.summary code { margin-left: auto; font-size: 12px; white-space: nowrap }
.warning { color: #99500a; background: #f59e0b14 }
.warning svg,.summary svg { flex-shrink: 0 }
.dark .warning { color: #ffce87 }
</style>
