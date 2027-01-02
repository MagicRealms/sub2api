<template>
  <img class="member-emblem" :src="icons[variant][tier] ?? icons[variant][0]" :width="size" :height="size" alt="" />
</template>

<script lang="ts">
import art from './membership-sun.svg?raw'

// Standalone images keep the gradient IDs local, even on a full page of badges.
const enamel = [
  ['#b5c6dc', '#7389a5', '#3e5272'],
  ['#62ded2', '#129e99', '#075565'],
  ['#60c8ff', '#317be2', '#173c94'],
  ['#c2a5ff', '#8751de', '#492396'],
  ['#ffbb60', '#eb6c32', '#962738'],
  ['#516de1', '#263989', '#101738', '#ffda7e']
]
function renderIcons(pin: string) {
  return enamel.map(([light, mid, deep, rim = '#e5faff']) => {
    const style = ['--light:' + light, '--mid:' + mid, '--deep:' + deep, '--rim:' + rim, pin].join(';')
    return 'data:image/svg+xml,' + encodeURIComponent(art.replace('<svg ', '<svg style="' + style + '" '))
  })
}
const icons = {
  full: renderIcons(''),
  small: renderIcons('--pin:translate(32px,35px) scale(1.09);--ribbon:none'),
  ranked: renderIcons('--pin:translate(32px,23px) scale(.78);--ribbon:none')
}
</script>

<script setup lang="ts">
import { computed } from 'vue'
const props = withDefaults(defineProps<{ tier: number; size?: number; ranked?: boolean }>(), { size: 48 })
const variant = computed(() => props.ranked ? 'ranked' : props.size < 24 ? 'small' : 'full')
</script>

<style scoped>
.member-emblem { flex: none; object-fit: contain; }
</style>
