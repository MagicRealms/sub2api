<template>
  <header class="member-heading">
    <span class="member-symbol" aria-hidden="true">
      <Icon :name="icon" :size="primary ? 'lg' : 'md'" />
    </span>
    <div class="member-title">
      <component :is="primary ? 'h1' : 'h2'">{{ title }}</component>
      <p v-if="description">{{ description }}</p>
    </div>
    <slot />
  </header>
</template>

<script setup lang="ts">
import Icon from '@/components/icons/Icon.vue'

defineProps<{
  icon: InstanceType<typeof Icon>['$props']['name']
  title: string
  description?: string
  primary?: boolean
}>()
</script>
