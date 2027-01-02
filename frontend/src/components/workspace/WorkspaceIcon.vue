<template>
  <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true">
    <path :d="shape" />
    <circle v-if="accent" :cx="accent[0]" :cy="accent[1]" r="2.1" fill="currentColor" stroke="none" opacity=".3" />
  </svg>
</template>

<script setup lang="ts">
import { computed } from 'vue'
const props = defineProps<{ name?: string }>()
// An original, soft geometric icon family for the Sunworld console.
const shapes: Record<string, string> = {
  sunPin: 'M5.6 14.2a6.5 6.5 0 0 1 12.6-3.4M2.7 17.2c-1-2.9 16.8-8.9 18.6-6.5 2.1 3-16.7 10-18.6 6.5ZM3 11 1.5 10M6.5 6.5 5 4.8M12 5V2.6M17.5 6.5 19 5M12.5 17.7l.6 3.7 2-2 2.8.6-1.7-4',
  board: 'M4 5a1 1 0 0 1 1-1h5v8H4V5Zm10-1h5a1 1 0 0 1 1 1v3h-6V4ZM4 16h6v4H5a1 1 0 0 1-1-1v-3Zm10-4h6v7a1 1 0 0 1-1 1h-5v-8Z',
  key: 'M15.5 3a5.5 5.5 0 0 0-5.2 7.3L3 17.6V21h3.5l1-1v-2h2.2v-2.1H12l1.9-2A5.5 5.5 0 1 0 15.5 3ZM17 7.5h.01',
  records: 'M8 4h10a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H6a2 2 0 0 1-2-2V8m4-4v4H4l4-4Zm1 8h7m-7 4h4',
  analysis: 'M4 4v15a1 1 0 0 0 1 1h15M8 15v-4m5 4V5m5 10V8',
  models: 'm12 3 8 4.5v9L12 21l-8-4.5v-9L12 3Zm0 0v9m8-4.5L12 12 4 7.5m8 4.5v9m-4-6.7 4 2.2 4-2.2',
  users: 'M15 8a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM3 21v-2a7 7 0 0 1 14 0v2M18 5a3 3 0 0 1 0 6m2 4a5 5 0 0 1 2 4',
  channels: 'M5 5h5v5H5V5Zm9 9h5v5h-5v-5ZM10 7.5h4a3.5 3.5 0 0 1 3.5 3.5v3M7.5 10v4a3.5 3.5 0 0 0 3.5 3.5h3',
  group: 'm12 3 9 5-9 5-9-5 9-5ZM3 12l9 5 9-5M3 16l9 5 9-5',
  pulse: 'M3 12h4l3-7 4 14 3-7h4',
  wallet: 'M20 7H6a2 2 0 0 1 0-4h11v4M4 5v13a3 3 0 0 0 3 3h13V7M16 12h5v5h-5a2.5 2.5 0 0 1 0-5Z',
  guide: 'M12 6C9 3 5 3 3 4v15c3-1 6-.5 9 2m0-15c3-3 7-3 9-2v15c-3-1-6-.5-9 2V6ZM7 8h1m8 0h1',
  settings: 'M12 8a4 4 0 1 0 0 8 4 4 0 0 0 0-8ZM12 2v3m0 14v3M2 12h3m14 0h3M5 5l2 2m10 10 2 2M5 19l2-2M17 7l2-2',
  bot: 'M12 3v3m-1-3h2M7 7h10a3 3 0 0 1 3 3v7a3 3 0 0 1-3 3H7a3 3 0 0 1-3-3v-7a3 3 0 0 1 3-3ZM1 12v4m22-4v4M8 12v2m8-2v2m-6 3h4',
  lab: 'M9 3h6m-5 0v6L4 19a1.3 1.3 0 0 0 1 2h14a1.3 1.3 0 0 0 1-2L14 9V3M7 15h10m-8 3h.01m5-1h.01',
  image: 'M6 3h12a3 3 0 0 1 3 3v12a3 3 0 0 1-3 3H6a3 3 0 0 1-3-3V6a3 3 0 0 1 3-3Zm-3 13 6-6 5 6 3-3 4 5M15 7h.01',
  sun: 'M16 12a4 4 0 1 1-8 0 4 4 0 0 1 8 0ZM12 2v2m0 16v2M2 12h2m16 0h2M5 5l1.5 1.5m11 11L19 19M5 19l1.5-1.5m11-11L19 5',
}
const aliases: Record<string,string> = { dashboard:'board', chart:'analysis', document:'records', server:'channels', cube:'models', dollar:'wallet', clock:'pulse', folder:'group', user:'users', sparkles:'sun', beaker:'lab', book:'guide' }
const key = computed(() => aliases[props.name || ''] || props.name || 'board')
const shape = computed(() => shapes[key.value] || shapes.models)
const accent = computed(() => ({ board:[7,7], key:[14,8], records:[17,5], analysis:[19,7], models:[12,12], users:[11,8], channels:[7.5,7.5], wallet:[18,14.5] } as Record<string,number[]>)[key.value])
</script>
