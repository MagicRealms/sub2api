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
      <button type="button" class="member-link" data-testid="membership-rules" @click="compare=true"><Icon name="infoCircle" size="sm" />{{ tr('会员机制','How it works') }}</button>
      <button class="member-link" @click="details=true"><Icon name="clock" size="sm" />{{ tr('会员值明细','Points history') }}</button>
    </div>
    <div class="member-body vip-overview">
      <MembershipCard :rules="view" :current="current" :tier="view.tier">
        <button type="button" class="v-cycle" data-testid="customer-period" @click="compare=true">
          <Icon name="calendar" size="md" /><b>{{ cycleName(view.cycle) }}</b>
          <span class="v-right">{{ admin || !view.alternate ? tr('查看规则','Rules') : !active ? tr('对比试算','Compare') : view.next_switch_at ? tr('查看切换时间','Next change') : tr('对比与切换','Compare & switch') }}</span>
          <Icon name="chevronRight" size="sm" />
        </button>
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
                <th scope="row"><span class="v-tier"><MemberEmblem :tier="i+1" :size="24" />{{ level.name }}</span></th>
                <td>≥ {{ level.points }}</td>
                <td v-for="g in view.groups" :key="g.id">
                  <b class="v-rate">{{ memberMultiplier(g.rates[i]) }}</b>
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
    <MemberPeriodDialog v-if="compare" :view="view" :admin="admin" :active="active" :concurrency="concurrency"
      :today="membership.today ?? ''" :busy="busy" @close="compare=false" @choose="choose" />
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
import { computed, ref, watch } from 'vue'
import { Icon } from '@/components/icons'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { apiClient } from '@/api/client'
import { useAppStore } from '@/stores/app'
import MemberPeriodDialog from './MemberPeriodDialog.vue'
import MemberEmblem from './MemberEmblem.vue'
import { periodBalance, lastDay, multiplier, memberMultiplier, type Membership, type Target, type Cycle } from './rules'
import MembershipCard from './MembershipCard.vue'
import { useCopy } from './useCopy'
import './membership.css'
const props = defineProps<{ membership: Membership; admin: boolean; concurrency: number }>()
const { tr, cycleName } = useCopy()
const mode = ref<Target>(props.membership.live ? 'live' : 'preview')
const tabs = computed(() => [{ id: 'live', name: tr('正式权益','Live benefits') }, { id: 'preview', name: tr('预览方案','Preview') }] as const)
const details = ref(false)
const emit = defineEmits<{ refresh: [] }>()
const app = useAppStore()
const active = computed(() => mode.value === 'live' && !props.admin)
const compare = ref(false)
const busy = ref(false)
const trial = ref<Cycle>()
const published = computed(() => props.membership[mode.value])
const view = computed(() => {
  const v = published.value
  if (mode.value !== 'preview' || !v?.alternate || trial.value !== v.alternate.cycle) return v
  return { ...v, ...v.alternate, alternate: { cycle: v.cycle, tier: v.tier, days: v.days } }
})
const current = computed(() => periodBalance(view.value!, props.membership.today ?? ''))
watch([mode, () => published.value?.revision, () => published.value?.choice_version, () => props.membership.today], () => {
  trial.value = undefined
  compare.value = false
  details.value = false
})

async function choose() {
  const v = view.value
  if (!v?.alternate || busy.value || props.admin) return
  if (!active.value) {
    trial.value = v.alternate.cycle
    compare.value = false
    return
  }
  if (v.next_switch_at || v.choice_version == null) return
  busy.value = true
  try {
    await apiClient.put('/user/membership/cycle', { cycle: v.alternate.cycle, revision: v.revision, choice_version: v.choice_version })
    app.showSuccess(tr('已切换至', 'Switched to ') + cycleName(v.alternate.cycle))
  } catch {
    app.showError(tr('未能确认切换，请查看刷新后的周期和可切换时间。', 'Could not confirm the switch. Check the refreshed period and next available time.'))
  } finally {
    compare.value = false
    busy.value = false
    emit('refresh')
  }
}
</script>
