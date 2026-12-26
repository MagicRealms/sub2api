<script setup lang="ts">
import { computed } from 'vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'

const props = defineProps<{ platform: string }>()
const brand = computed(() => props.platform?.trim().toLowerCase())
</script>

<template>
  <span aria-hidden="true" class="inline-flex h-6 w-6 shrink-0 items-center justify-center text-gray-950 dark:text-gray-100">
    <!-- Show the product marks here without changing provider badges elsewhere. -->
    <ModelIcon v-if="brand === 'anthropic' || brand === 'claude'" model="claude" size="24px" />
    <svg v-else-if="brand === 'kimi' || brand === 'moonshot' || brand === 'moonshotai'"
      class="h-5 w-5" viewBox="0 0 24 24" fill="currentColor">
      <path fill="#2684ff" d="M21.765.351C22.998.351 24 1.353 24 2.586S22.998 4.82 21.765 4.82h-1.974c-.15 0-.26-.12-.26-.26V2.586A2.237 2.237 0 0 1 21.765.35" />
      <path d="M9.41 13.388l8.447-8.377c.16-.16.07-.471-.14-.471h-4.55s-.1.02-.14.06l-9.099 9.029c-.14.14-.35.02-.35-.21V4.81c0-.15-.1-.27-.221-.27H.22c-.12 0-.22.12-.22.27v18.57c0 .15.1.27.22.27h3.137c.12 0 .22-.12.22-.27v-3.79c0-.08.03-.16.08-.21l2.826-2.796c.07-.07.16-.08.241-.03l7.546 5.551a8.9 8.9 0 0 0 4.018 1.493c.12.01.23-.11.23-.27V19.76c0-.14-.08-.25-.19-.26a5.8 5.8 0 0 1-2.355-.942l-6.533-4.73c-.14-.09-.15-.32-.03-.441" />
    </svg>
    <svg v-else-if="brand === 'zhipu' || brand === 'glm' || brand === 'zai'"
      class="h-6 w-6" viewBox="0 0 24 24" fill="currentColor">
      <path d="M5.1 2h9.5l-2.8 3.4H2.3zM16.5 2H24L7.5 22H0zM12.2 18.6h9.5L18.9 22H9.4z" />
    </svg>
    <PlatformIcon v-else :platform="brand" size="lg" class="!h-6 !w-6" />
  </span>
</template>
