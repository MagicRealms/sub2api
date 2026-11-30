<template>
  <section class="card flex flex-col gap-4 p-6 sm:flex-row sm:items-center sm:justify-between" data-testid="gateway-error-messages">
    <div>
      <h2 class="text-lg font-semibold text-gray-900 dark:text-white">{{ t('admin.settings.gatewayErrors.title') }}</h2>
      <p class="mt-1 text-sm text-gray-500 dark:text-gray-400">{{ t('admin.settings.gatewayErrors.description') }}</p>
    </div>
    <button type="button" class="btn btn-secondary shrink-0 self-start sm:self-auto" @click="openEditor">
      {{ t('admin.settings.gatewayErrors.edit') }}
    </button>

    <BaseDialog
      :show="open"
      :title="t('admin.settings.gatewayErrors.title')"
      :show-close-button="!saving"
      @close="closeEditor"
    >
      <div v-if="loading" role="status" class="py-3 text-sm text-gray-500">{{ t('common.loading') }}</div>
      <div v-else-if="loadError" role="alert" class="flex items-start justify-between gap-3 text-sm text-red-600 dark:text-red-400">
        {{ t('admin.settings.gatewayErrors.loadFailed') }}
        <button type="button" class="underline" @click="load">{{ t('admin.settings.gatewayErrors.retry') }}</button>
      </div>
      <div v-else-if="current" class="space-y-4">
        <div>
          <label for="gateway-error-reason" class="label">{{ t('admin.settings.gatewayErrors.reason') }}</label>
          <Select
            id="gateway-error-reason"
            v-model="selected"
            :options="reasonOptions"
            :disabled="saving"
            :aria-label="t('admin.settings.gatewayErrors.reason')"
            searchable
          />
        </div>
        <div>
          <label for="gateway-error-message" class="label">{{ t('admin.settings.gatewayErrors.message') }}</label>
          <textarea
            id="gateway-error-message"
            v-model="draft"
            class="input min-h-28 w-full resize-y"
            rows="4"
            :maxlength="maxLength * 2"
            :placeholder="current.default_message"
            :disabled="saving"
          />
          <div class="mt-1.5 flex items-start justify-between gap-2 text-xs">
            <p class="text-gray-500 dark:text-gray-400">{{ t('admin.settings.gatewayErrors.messageHint') }}</p>
            <span :class="messageLength > maxLength ? 'text-red-600 dark:text-red-400' : 'text-gray-500 dark:text-gray-400'">
              {{ messageLength }} / {{ maxLength }}
            </span>
          </div>
          <p v-if="current.recovery_hint" class="mt-2 break-words text-xs text-gray-500 dark:text-gray-400">
            {{ t('admin.settings.gatewayErrors.recoveryHint') }} <code>{{ current.recovery_hint }}</code>
          </p>
        </div>
        <div v-if="saveError" role="alert" class="rounded-lg bg-red-50 p-2.5 text-sm text-red-700 dark:bg-red-900/30 dark:text-red-300">
          {{ t(saveError) }}
        </div>
        <p v-else-if="savedReason === selected && !dirty" role="status" class="text-sm text-green-600 dark:text-green-400">
          {{ t('admin.settings.gatewayErrors.saved') }}
        </p>
      </div>
      <template #footer>
        <div class="flex w-full flex-wrap items-center justify-between gap-2">
          <button type="button" class="btn btn-secondary" :disabled="saving || !draft.trim()" @click="draft = ''">
            {{ t('admin.settings.gatewayErrors.restoreDefault') }}
          </button>
          <div class="flex flex-wrap gap-2">
            <button type="button" class="btn btn-secondary" :disabled="saving" @click="closeEditor">{{ t('common.close') }}</button>
            <button type="button" class="btn btn-primary" :disabled="saving || !dirty || messageLength > maxLength" @click="save">
              {{ t(saving ? 'common.saving' : 'common.save') }}
            </button>
          </div>
        </div>
      </template>
    </BaseDialog>
  </section>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { settingsAPI, type GatewayErrorMessage } from '@/api/admin/settings'
import { gatewayErrorKindForReason } from '@/api/testCenterErrors'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Select from '@/components/common/Select.vue'

const keys = 'admin.settings.gatewayErrors'
const { t } = useI18n()
const open = ref(false)
const loading = ref(false)
const loadError = ref(false)
const saveError = ref('')
const saving = ref(false)
const savedReason = ref('')
const items = ref<GatewayErrorMessage[]>([])
const selected = ref('INSUFFICIENT_BALANCE')
const maxLength = ref(240)
const drafts = ref<Record<string, string>>({})
let loadSequence = 0

const reasonOptions = computed(() => items.value.map(item => {
  const kind = gatewayErrorKindForReason(item.reason)
  const title = kind ? t(`testCenter.gatewayErrors.${kind}.title`) : item.reason
  return { value: item.reason, label: kind ? `${title} · ${item.reason}` : title }
}))
const current = computed(() => items.value.find(item => item.reason === selected.value))
const draft = computed({
  get: () => current.value ? drafts.value[selected.value] ?? current.value.message : '',
  set: value => { if (current.value) drafts.value[selected.value] = value },
})
const dirty = computed(() => !!current.value && draft.value.trim() !== current.value.message)
const messageLength = computed(() => Array.from(draft.value.trim()).length)
watch(selected, () => { saveError.value = '' })

function openEditor() {
  open.value = true
  drafts.value = {}
  savedReason.value = ''
  saveError.value = ''
  void load()
}

function closeEditor() {
  if (saving.value) return
  open.value = false
  loadSequence++
}

async function load() {
  const sequence = ++loadSequence
  loading.value = true
  loadError.value = false
  items.value = []
  try {
    const settings = await settingsAPI.getGatewayErrorMessages()
    if (sequence !== loadSequence) return
    items.value = settings.items
    maxLength.value = settings.max_length
    if (!current.value) selected.value = items.value[0]?.reason ?? ''
  } catch {
    if (sequence === loadSequence) loadError.value = true
  } finally {
    if (sequence === loadSequence) loading.value = false
  }
}

async function save() {
  const item = current.value
  if (!item || saving.value || !dirty.value || messageLength.value > maxLength.value) return
  saving.value = true
  saveError.value = ''
  try {
    const result = await settingsAPI.updateGatewayErrorMessage(item.reason, draft.value.trim())
    item.message = result.message
    delete drafts.value[item.reason]
    savedReason.value = item.reason
  } catch (error) {
    const failure = error as { status?: number; response?: { status?: number } } | null
    const status = failure?.status ?? failure?.response?.status
    saveError.value = `${keys}.${status === 400 ? 'invalidMessage' : 'saveFailed'}`
  } finally {
    saving.value = false
  }
}

onBeforeUnmount(() => { loadSequence++ })
</script>
