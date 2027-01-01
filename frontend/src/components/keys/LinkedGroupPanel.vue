<template>
  <div v-if="targets.length" class="mt-3 space-y-2 rounded-xl border border-sky-200/60 bg-sky-50/60 p-3 text-sm dark:border-sky-900 dark:bg-sky-950/20">
    <h5 class="font-semibold text-sky-800 dark:text-sky-300">{{ t('keys.routing.autoGroups') }}</h5>
    <div v-for="item in targets" :key="item.id" class="flex items-center gap-2">
      <span class="min-w-0 flex-1">
        <span class="block truncate font-medium">{{ item.name }}</span>
        <span class="block text-xs text-gray-500 dark:text-gray-400">{{ item.detail }}</span>
      </span>
      <button v-if="editable" type="button" role="switch" :aria-checked="item.enabled" :aria-label="item.name"
        :disabled="disabled" class="inline-flex h-5 w-9 shrink-0 items-center rounded-full p-0.5 transition-colors disabled:opacity-60"
        :class="item.enabled ? 'bg-sky-500' : 'bg-gray-300 dark:bg-gray-600'" @click="emit('toggle', item.kind)">
        <span class="h-4 w-4 rounded-full bg-white shadow transition-transform" :class="{ 'translate-x-4': item.enabled }" />
      </button>
    </div>
    <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('keys.routing.autoHint') }}</p>
  </div>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import type { LinkPreference } from '@/api/linkedGroups'

defineProps<{
  targets: { id: number; kind: keyof LinkPreference; enabled: boolean; name: string; detail: string }[]
  editable?: boolean
  disabled?: boolean
}>()
const emit = defineEmits<{ toggle: [kind: keyof LinkPreference] }>()
const { t } = useI18n()
</script>
