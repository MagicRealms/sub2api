<template>
  <component
    :is="badge ? 'span' : RouterLink"
    v-if="customer && view"
    :to="badge ? undefined : '/profile?tab=membership'"
    :class="['member-entry', 'member-' + variant]"
    :data-testid="'membership-' + variant"
    :title="label"
  >
    <MemberEmblem :tier="view.tier" :size="hero ? 58 : funds ? 34 : badge ? 16 : 21" />
    <span class="member-info">
      <span class="member-line">
        <strong v-if="variant === 'menu'">{{ tr('我的会员', 'My membership') }}</strong>
        <b>{{ label }}</b>
        <small v-if="!live">{{ tr('预览', 'Preview') }}</small>
      </span>
      <span v-if="funds" class="benefit-note">
        {{ tr('每 $1 有效充值本金计 1 点，赠送不计分。', 'Earn 1 point per eligible $1 added, excluding bonuses.') }}
        <template v-if="next">{{ tr('再得 ', 'Earn ') }}{{ gap }}{{ tr(' 点升至 ', ' more to reach ') }}{{ next.name }}</template>
        <template v-else>{{ tr('已达到最高等级', 'Top tier reached') }}</template>
      </span>
    </span>
    <span v-if="!badge && variant !== 'menu'" class="benefit-link">
      {{ funds ? tr('会员规则', 'Rules') : tr('会员权益', 'Benefits') }}
      <Icon name="chevronRight" size="xs" />
    </span>
  </component>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { RouterLink } from 'vue-router'
import { Icon } from '@/components/icons'
import { balance } from './rules'
import MemberEmblem from './MemberEmblem.vue'
import { useCopy } from './useCopy'
import { useMembership } from './useMembership'

const props = defineProps<{ variant: 'badge' | 'hero' | 'menu' | 'funds' | 'catalog' }>()
const badge = computed(() => props.variant === 'badge')
const hero = computed(() => props.variant === 'hero')
const funds = computed(() => props.variant === 'funds')
const { tr } = useCopy()
const { membership, view, customer, live } = useMembership()
const label = computed(() => view.value?.levels?.[view.value.tier - 1]?.name ?? tr('普通会员', 'Standard'))
const next = computed(() => view.value?.levels?.[view.value.tier])
const gap = computed(() => {
  if (!next.value || !view.value) return 0
  const deposits = (view.value.days ?? []).map(d => ({ date: d.date, amount: Number(d.amount), bonus: 0 }))
  const current = balance(deposits, view.value.cycle, membership.value.today ?? '')
  return Math.max(0, +(next.value.points - current.score).toFixed(8))
})
</script>

<style scoped>
.member-entry {
  --member-ink: #254775;
  --member-link: #1768b6;
  --member-soft: #428ef011;
  --member-border: #4589dd30;
  display: inline-flex;
  align-items: center;
  gap: 7px;
  min-width: 0;
  color: var(--member-ink);
  font-size: 12px;
  line-height: 1.4;
  text-decoration: none;
  border-radius: 10px;
}
.dark .member-entry { --member-ink: #d0e5ff; --member-link: #8bc7ff; --member-soft: #6aabff12; --member-border: #9cbeef35; }
.member-info { display: grid; gap: 3px; min-width: 0; }
.member-line, .benefit-link { display: flex; align-items: center; gap: 5px; white-space: nowrap; }
.member-line b { font-weight: 650; max-width: 9em; white-space: nowrap; text-overflow: ellipsis; overflow: hidden; }
.member-line small { padding: 1px 4px; border-radius: 4px; font-size: 10px; color: var(--member-link); background: var(--member-soft); }
.benefit-link { color: var(--member-link); font-size: 11px; font-weight: 550; gap: 2px; }
.member-entry:hover .benefit-link { text-decoration: underline; text-underline-offset: 3px; }
.member-badge { gap: 4px; vertical-align: middle; font-size: 11px; }
.member-hero {
  align-self: center;
  justify-content: center;
  flex-direction: column;
  flex: none;
  width: 124px;
  padding: 6px 19px 6px 0;
  margin-right: 22px;
  border-right: 1px solid var(--member-border);
  border-radius: 0;
  gap: 5px;
  text-align: center;
  font-size: 15px;
}
.member-hero .member-line { justify-content: center; flex-wrap: wrap; gap: 3px; }
.member-hero .member-line b { max-width: 100px; }
.member-menu { display: flex; gap: 8px; font-size: 13px; }
.member-menu .member-line { flex-wrap: wrap; }
.member-menu b { font-size: 11px; color: var(--member-link); max-width: 6em; }
.member-funds, .member-catalog { border: 1px solid var(--member-border); background: var(--member-soft); }
.member-catalog { padding: 6px 10px; }
.member-funds { display: flex; padding: 12px; margin-top: 14px; gap: 10px; }
.member-funds .benefit-link { margin-left: auto; }
.benefit-note { font-size: 12px; line-height: 1.6; }
@container member-intro (max-width: 410px) {
  .member-hero { flex-direction: row; width: 100%; justify-content: flex-start; border-right: 0; border-bottom: 1px solid var(--member-border); padding: 0 0 10px; margin: 0 0 12px; gap: 8px; font-size: 13px; }
  .member-hero img { width: 30px; height: 30px; }
  .member-hero .benefit-link { margin-left: auto; }
}
@media (max-width: 600px) {
  .member-funds { gap: 6px; padding: 9px; }
  .member-funds img { width: 26px; }
  .member-funds .benefit-note { font-size: 11px; }
}
</style>
