<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { DASHBOARD_TIMEZONE } from '@/utils/dashboardTime'
import Icon from '@/components/icons/Icon.vue'

const props = defineProps<{ loading: boolean; failed?: boolean; lastUpdated: Date | null }>()
const { t } = useI18n()
const status = computed(() => {
  if (props.loading) return t('admin.ops.loadingText')
  if (props.failed) return t('admin.ops.failedToLoadData')
  return t('admin.ops.ready')
})
const title = computed(() => {
  if (!props.lastUpdated || props.loading) return status.value
  return status.value + ' · ' + props.lastUpdated.toLocaleTimeString('en-GB', { timeZone: DASHBOARD_TIMEZONE })
})

// Give even a cached refresh one visible turn without delaying data or controls.
const animating = ref(false)
let timer: number | undefined
watch(() => props.loading, (loading) => {
  if (!loading) return
  window.clearTimeout(timer)
  animating.value = true
  timer = window.setTimeout(() => { animating.value = false }, 650)
}, { immediate: true })
onBeforeUnmount(() => window.clearTimeout(timer))
const spinning = computed(() => props.loading || (animating.value && !props.failed))
</script>

<template>
  <span role="img" :aria-label="status" :title="title" data-testid="ops-refresh-status"
    class="inline-flex h-6 w-6 shrink-0 items-center justify-center"
    :class="spinning ? 'text-blue-500' : failed ? 'text-amber-500' : 'text-emerald-500'">
    <Icon v-if="spinning" name="refresh" class="!h-[22px] !w-[22px] motion-safe:animate-spin [animation-duration:650ms]" aria-hidden="true" />
    <svg v-else class="h-6 w-6" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" aria-hidden="true">
      <rect x="3" y="12" width="5" height="9" rx="1.5" />
      <rect x="10" y="7" width="5" height="14" rx="1.5" />
      <rect x="17" y="3" width="4" height="18" rx="1.5" />
    </svg>
  </span>
</template>
