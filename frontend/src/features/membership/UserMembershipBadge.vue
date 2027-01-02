<template>
  <span class="user-tier" role="img" :title="description" :aria-label="description">
    <MemberEmblem :tier="tier ?? 0" :size="42" :ranked="customer" />
    <b v-if="customer">{{ tier == null ? '—' : 'V' + tier }}</b>
  </span>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import type { AdminUser } from '@/types'
import MemberEmblem from './MemberEmblem.vue'
import { useCopy } from './useCopy'

const props = defineProps<Pick<AdminUser, 'role' | 'membership'>>()
const { tr } = useCopy()
const customer = computed(() => props.role === 'user')
const tier = computed(() => customer.value ? props.membership?.tier : undefined)
const description = computed(() => {
  if (!customer.value) return tr('此角色不参与会员权益', 'This role has no membership benefits')
  if (tier.value == null) return tr('会员等级暂不可用', 'Membership tier unavailable')
  const state = props.membership?.preview ? tr('会员预览', 'VIP preview') : tr('会员等级', 'Membership tier')
  return state + ' · V' + tier.value
})
</script>

<style scoped>
.user-tier { position: relative; display: inline-flex; justify-content: center; flex: none; }
.user-tier b {
  position: absolute;
  top: 54%;
  color: #fff;
  font: 800 12px/1 system-ui, sans-serif;
  font-variant-numeric: tabular-nums;
  text-shadow: 0 1px 2px #14234577;
}
</style>
