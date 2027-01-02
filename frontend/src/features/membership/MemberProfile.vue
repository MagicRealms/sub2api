<template>
  <article v-if="view" class="member-sheet vip" data-testid="member-profile">
    <div class="member-heading">
      <div class="member-title v-row">
        <h2>{{ tr('我的会员', 'My membership') }}</h2>
        <span class="v-pill" :class="{ 'v-green': active }">
          {{ active ? tr('已生效', 'Active') : tr('仅预览', 'Preview only') }} · v{{ view.revision }}
        </span>
      </div>
      <div v-if="membership.live && membership.preview" class="member-tabs">
        <button v-for="tab in tabs" :key="tab.id" :aria-pressed="mode === tab.id" @click="mode=tab.id">
          {{ tab.name }}
        </button>
      </div>
      <button class="member-link" @click="details=true"><Icon name="clock" size="sm" />{{ tr('会员值明细','Points history') }}</button>
    </div>
    <div class="member-body vip-overview">
      <MembershipCard :rules="view" :current="current" :tier="view.tier">
        <div class="v-row v-muted"><Icon name="calendar" size="sm" />{{ cycleName(view.cycle) }} · {{ tr('北京时间','UTC+8') }}</div>
      </MembershipCard>
      <div class="v-stack">
        <p class="v-alert" :class="active ? 'v-green' : 'v-blue'">
          {{ admin ? tr('管理员仅查看规则，价格和并发保持原值。','Administrators retain their current rates and concurrency.')
            : active ? tr('下方倍率适用于余额支付的文本请求。专属价优先，订阅和媒体单独计费。','Rates apply to balance-funded text requests. Custom rates take precedence. Subscriptions and media are billed separately.')
              : tr('以下为试算结果，不影响当前扣费和并发。','These estimates do not affect current charges or concurrency.') }}
        </p>
        <div class="v-scroll">
          <table class="v-table">
            <thead><tr>
              <th>{{ tr('等级','Tier') }}</th><th>{{ tr('会员值','Points') }}</th>
              <th v-for="g in view.groups" :key="g.id">{{ g.name }}<small>{{ multiplier(g.base) }}</small></th>
              <th>{{ tr('并发','Slots') }}</th>
            </tr></thead>
            <tbody>
              <tr v-for="(level,i) in view.levels" :key="i" :class="{ 'is-current': view.tier===i+1 }">
                <th><Icon v-if="view.tier===i+1" name="checkCircle" size="sm" class="mr-1 inline" />{{ level.name }}</th>
                <td>≥ {{ level.points }}</td>
                <td v-for="g in view.groups" :key="g.id">
                  <b>{{ multiplier(g.rates[i]) }}</b>
                  <small v-if="g.rates[i]<g.base">{{ tr('减免 ','Save ') }}{{ +((1-g.rates[i]/g.base)*100).toFixed(2) }}%</small>
                </td>
                <td>{{ level.concurrency }}</td>
              </tr>
            </tbody>
          </table>
        </div>
        <p class="member-note">{{ tr('每 1 美元有效充值本金计 1 点，赠送不计分，消费不扣分。原并发更高时保留原值。','Each eligible dollar added earns one point. Bonuses and spending do not count. Higher existing concurrency is retained.') }}
          <b v-if="active && concurrency>0">{{ tr('当前并发 ', 'Current slots ') }}{{ Math.max(concurrency, view.levels[view.tier-1]?.concurrency ?? 0) }}</b>
        </p>
      </div>
    </div>
    <BaseDialog :show="details" :title="tr('会员值明细','Points history')" @close="details=false">
      <div class="market-theme vip v-stack">
        <p>{{ cycleName(view.cycle) }} · {{ tr('按北京时间汇总','Daily totals in UTC+8') }}</p>
        <table v-if="view.days.length" class="v-table">
          <thead><tr><th>{{ tr('充值日期','Date') }}</th><th>{{ tr('会员值','Points') }}</th><th>{{ tr('有效至','Valid through') }}</th></tr></thead>
          <tbody><tr v-for="day in view.days" :key="day.date"><th>{{ day.date }}</th><td>+{{ day.amount }}</td><td>{{ lastDay(day.date,view.cycle) }}</td></tr></tbody>
        </table>
        <p v-else class="v-muted">{{ tr('本周期暂无有效充值。','No qualifying deposits this period.') }}</p>
      </div>
    </BaseDialog>
  </article>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Icon } from '@/components/icons'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { balance, lastDay, multiplier, type Membership, type Target } from './rules'
import MembershipCard from './MembershipCard.vue'
import { useCopy } from './useCopy'
import './membership.css'
const props = defineProps<{ membership: Membership; admin: boolean; concurrency: number }>()
const { tr, cycleName } = useCopy()
const mode = ref<Target>(props.membership.live ? 'live' : 'preview')
const tabs = computed(() => [{ id: 'live', name: tr('正式权益','Live benefits') }, { id: 'preview', name: tr('预览方案','Preview') }] as const)
const details = ref(false)
const view = computed(() => props.membership[mode.value])
const active = computed(() => mode.value === 'live' && !props.admin)
const current = computed(() => balance((view.value?.days ?? []).map(d => ({ date: d.date, amount: Number(d.amount), bonus: 0 })),
  view.value?.cycle ?? 'rolling', props.membership.today ?? ''))
</script>
