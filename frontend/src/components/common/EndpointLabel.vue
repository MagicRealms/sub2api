<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'

const props = defineProps<{ inbound?: string | null; upstream?: string | null }>()
const { t } = useI18n()
const paths = computed(() => {
  const inbound = props.inbound?.trim()
  const upstream = props.upstream?.trim()
  return { inbound, upstream, path: inbound || upstream }
})
const label = computed(() => {
  const path = paths.value.path?.split(/[?#]/, 1)[0].replace(/^https?:\/\/[^/]+/i, '').replace(/\/+$/, '')
  if (!path) return '—'
  // Keep meaningful suffixes such as responses/compact and chat/completions.
  const operation = path.split(/\/v\d+(?:beta\d*|alpha\d*)?\//i).pop() || path
  return operation.split(':').pop()?.replace(/^\/+/, '') || '—'
})
const title = computed(() => {
  const { inbound, upstream } = paths.value
  return [
    inbound && t('usage.inbound') + ' · ' + inbound,
    upstream && upstream !== inbound && t('usage.upstream') + ' · ' + upstream
  ].filter(Boolean).join('\n')
})
</script>

<template>
  <span class="inline-block max-w-48 whitespace-normal break-all align-middle font-mono text-xs text-gray-700 dark:text-gray-300"
    :title="title || undefined">{{ label }}</span>
</template>
