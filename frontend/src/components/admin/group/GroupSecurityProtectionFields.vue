<template>
  <section
    class="overflow-hidden rounded-xl border border-gray-200 dark:border-dark-700"
    :aria-labelledby="`${idPrefix}-protection-title`"
  >
    <div class="flex items-center justify-between gap-3 bg-gray-50 px-4 py-3.5 dark:bg-dark-800/70">
      <div>
        <h3 :id="`${idPrefix}-protection-title`" class="text-sm font-medium text-gray-900 dark:text-gray-100">
          {{ t('admin.groups.form.securityProtection') }}
        </h3>
        <p class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
          {{ t('admin.groups.form.securityProtectionHint') }}
        </p>
      </div>
      <div class="flex shrink-0 items-center gap-2">
        <span :id="`${idPrefix}-protection-count`" class="text-xs text-gray-500 dark:text-gray-400">
          {{ t('admin.groups.form.securityProtectionCount', { count: enabledCount, total: options.length }) }}
        </span>
        <Toggle
          :id="`${idPrefix}-protection-all`"
          :model-value="enabledCount === options.length"
          :aria-label="t('admin.groups.form.securityProtectionAll')"
          :aria-describedby="`${idPrefix}-protection-count`"
          @update:model-value="setAll"
        />
      </div>
    </div>
    <div
      v-if="enabledCount === 0"
      class="border-t border-gray-100 px-4 py-2 text-xs leading-5 text-gray-600 dark:border-dark-700 dark:text-gray-300"
      role="status"
    >
      <span class="badge badge-success mr-1">{{ t('admin.groups.form.securityProtectionExempt') }}</span>
      {{ t('admin.groups.form.securityProtectionExemptHint') }}
    </div>
    <div class="divide-y divide-gray-100 border-t border-gray-100 dark:divide-dark-700 dark:border-dark-700">
      <div v-for="option in options" :key="option.id" class="flex items-start justify-between gap-3 px-4 py-3">
        <div>
          <div class="flex flex-wrap items-center gap-x-3 gap-y-1">
            <label :for="`${idPrefix}-protection-${option.id}`" class="text-sm font-medium text-gray-700 dark:text-gray-200">
              {{ t(`admin.groups.form.securityProtectionOptions.${option.id}.label`) }}
            </label>
            <RouterLink
              v-if="option.settings"
              :to="option.settings"
              target="_blank"
              rel="noopener"
              :aria-label="t(`admin.groups.form.securityProtectionOptions.${option.id}.configure`)"
              class="text-xs font-medium text-primary-600 hover:underline dark:text-primary-400"
            >
              {{ t('admin.groups.form.securityProtectionConfigure') }}
            </RouterLink>
          </div>
          <p :id="`${idPrefix}-protection-${option.id}-hint`" class="mt-1 text-xs leading-5 text-gray-500 dark:text-gray-400">
            {{ t(`admin.groups.form.securityProtectionOptions.${option.id}.hint`) }}
          </p>
        </div>
        <Toggle
          :id="`${idPrefix}-protection-${option.id}`"
          :model-value="modelValue[option.id]"
          :aria-label="t(`admin.groups.form.securityProtectionOptions.${option.id}.label`)"
          :aria-describedby="`${idPrefix}-protection-${option.id}-hint`"
          @update:model-value="setOption(option.id, $event)"
        />
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import type { GroupSecurityProtection } from '@/types'

const props = defineProps<{
  idPrefix: string
  modelValue: GroupSecurityProtection
}>()
const emit = defineEmits<{ 'update:modelValue': [value: GroupSecurityProtection] }>()
const { t } = useI18n()
const options: { id: keyof GroupSecurityProtection; settings?: string }[] = [
  { id: 'content_audit', settings: '/admin/risk-control' },
  { id: 'prompt_audit', settings: '/admin/prompt-audit' },
  { id: 'cyber_session_block' }
]
const enabledCount = computed(() => options.filter(option => props.modelValue[option.id]).length)

function setAll(enabled: boolean) {
  emit('update:modelValue', { content_audit: enabled, prompt_audit: enabled, cyber_session_block: enabled })
}

function setOption(option: keyof GroupSecurityProtection, enabled: boolean) {
  emit('update:modelValue', { ...props.modelValue, [option]: enabled })
}
</script>
