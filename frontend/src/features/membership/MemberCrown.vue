<template>
  <img class="member-crown" :src="crowns[tier] ?? crowns[0]" :width="size" :height="size" alt="" />
</template>

<script lang="ts">
import art from './membership-crown.svg?raw'

// Recolour only the shield of the bundled icon, keeping its gold crown legible.
const crowns = [
  ['#a5b8cf', '#536a87'],
  ['#40c3ba', '#0a827f'],
  ['#54b6f4', '#2161c7'],
  ['#b399ff', '#6137c8'],
  ['#ffaf4c', '#b64a1e'],
  ['#347cec', '#1b286b']
].map(([light, deep]) => 'data:image/svg+xml,' + encodeURIComponent(
  art.replace('#43b4f6', light).replace('#2f55c5', deep)
))
</script>

<script setup lang="ts">
withDefaults(defineProps<{ tier: number; size?: number }>(), { size: 48 })
</script>

<style scoped>
.member-crown { flex: none; object-fit: contain; }
</style>
