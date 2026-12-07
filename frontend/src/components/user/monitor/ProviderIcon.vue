<template>
  <PlatformIcon
    v-if="hasIcon"
    :platform="provider"
    :style="dimensions"
    aria-hidden="true"
  />
  <span
    v-else
    class="inline-flex items-center justify-center font-bold text-gray-500"
    :style="{ ...dimensions, fontSize: `${Math.round(size * 0.5)}px` }"
  >
    {{ fallbackText }}
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { Provider } from '@/api/admin/channelMonitor'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import { getPlatformLogo } from '@/utils/platformLogos'

const props = withDefaults(defineProps<{
  provider: Provider | string
  size?: number
}>(), {
  size: 20,
})

const hasIcon = computed(() => Boolean(getPlatformLogo(props.provider)) ||
  ['antigravity', 'opencode_go', 'ollama_cloud'].includes(props.provider))
const dimensions = computed(() => ({ width: `${props.size}px`, height: `${props.size}px` }))
const fallbackText = computed(() => (props.provider || '?').charAt(0).toUpperCase())
</script>
