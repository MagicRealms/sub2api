<template>
  <BaseDialog :show="true" width="wide" :title="tr('会员机制','How membership works')" @close="!busy && emit('close')">
    <div class="market-theme vip v-stack period-dialog">
      <p>{{ tr('每 1 美元有效充值本金计 1 点。消费不扣点，切换周期不会改变余额或历史账单。', 'Each eligible dollar of principal earns one point. Spending does not reduce points. Switching leaves your balance and past bills intact.') }}</p>
      <div class="period-grid">
        <article v-for="item in comparison" :key="item.cycle" :class="{ current: item.cycle === view.cycle }"
          :data-testid="'period-'+item.cycle">
          <div class="v-row">
            <Icon name="calendar" size="md" /><b>{{ cycleName(item.cycle) }}</b>
            <span v-if="item.cycle === view.cycle" class="v-pill v-right">{{ active ? tr('使用中','Current') : tr('当前试算','Selected') }}</span>
          </div>
          <div class="v-tier">
            <MemberEmblem :tier="item.tier" :size="34" />
            <strong>{{ view.levels[item.tier-1]?.name ?? tr('普通会员','Standard') }}</strong>
          </div>
          <div class="v-row">
            <b>{{ item.score }} {{ tr('点','points') }}</b>
            <span v-if="!admin && concurrency>0" class="v-muted">· {{ tr('并发 ', 'Slots ') }}{{ Math.max(concurrency,view.levels[item.tier-1]?.concurrency ?? 0) }}</span>
          </div>
          <p>{{ item.cycle === 'rolling'
            ? tr('每笔从充值当天起保留 30 天，可跨月。','Each deposit counts for 30 days including the deposit date, even across months.')
            : tr('只算本月充值，每月 1 日零点重新统计。','Only this month’s deposits count. Resets at midnight on the first.') }}</p>
          <small>{{ item.cycle === 'rolling' ? tr('4 月 25 日充值，算到 5 月 24 日。','April 25 counts through May 24.') : tr('4 月 25 日充值，算到 4 月 30 日。','April 25 counts through April 30.') }}</small>
        </article>
      </div>
      <div class="period-rules">
        <p><b>{{ tr('计入范围','Eligible funds') }}</b>{{ tr('按北京时间统计有效余额兑换码和已完成的在线充值本金。赠送、退款订单、订阅和手动调额不计入。','We count eligible balance codes and completed online top-ups in Beijing time. Bonuses, refunded orders, subscriptions and manual adjustments are excluded.') }}</p>
        <p><b>{{ tr('等级权益','Benefits') }}</b>{{ tr('只享受当前等级的减免，按表中分组的折后倍率结算余额文本用量。专属价优先，媒体和订阅单独计费。原并发更高时保留原值。','Only the current tier applies to token usage paid from balance in listed groups. Custom rates take priority. Media and subscriptions are separate. Higher existing concurrency is preserved.') }}</p>
      </div>
      <div class="period-notice" role="status">
        <p v-if="admin">{{ tr('管理员只查看规则，价格和并发保持原值。','Administrators can view rules only. Rates and concurrency stay unchanged.') }}</p>
        <p v-else-if="!active">{{ tr('仅试算，不保存选择，也不占用正式切换机会。','Preview only. This does not save a preference or start a cooldown.') }}</p>
        <p v-else-if="locked">{{ tr('下次可切换时间为 ', 'Next change available ') }}<b>{{ when(view.next_switch_at!) }}</b> {{ tr('（北京时间）','(UTC+8)') }}</p>
        <p v-else-if="view.alternate">{{ tr('确认后立即重算会员等级，新的折扣和并发从下一次请求起生效。','Your tier updates immediately. New rates and slots apply from the next request.') }}</p>
        <p v-if="!view.alternate">{{ tr('当前仅开放一个周期。','Only one period is available.') }}</p>
        <p v-else-if="!locked">{{ interval }}</p>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="busy" @click="emit('close')">{{ tr('关闭','Close') }}</button>
      <button v-if="!admin && view.alternate && !locked" type="button" class="btn btn-primary"
        data-testid="period-confirm" :disabled="busy" @click="emit('choose')">
        {{ active ? tr('确认改为', 'Switch to ') : tr('试算', 'Preview ') }}{{ cycleName(view.alternate.cycle) }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { Icon } from '@/components/icons'
import MemberEmblem from './MemberEmblem.vue'
import { periodBalance, type MemberView } from './rules'
import { useCopy } from './useCopy'

const props = defineProps<{ view: MemberView; active: boolean; admin: boolean; concurrency: number; busy: boolean; today: string }>()
const emit = defineEmits<{ close: []; choose: [] }>()
const { tr, cycleName, when } = useCopy()
const comparison = computed(() => {
  const v = props.view
  return (v.alternate ? [v, v.alternate] : [v]).map(item => ({
    cycle: item.cycle, tier: item.tier, score: periodBalance(item, props.today).score
  }))
})
const locked = computed(() => props.active && !!props.view.alternate && !!props.view.next_switch_at)
const interval = computed(() => {
  const n = props.view.cooldown_months ?? 0
  if (!n) return tr('正式启用后可随时切换。', 'Live periods can be switched at any time.')
  return tr('首次切换无需等待，之后每次切换需间隔 ' + n + ' 个月。', 'Your first switch is immediate. After that, wait ' + n + (n === 1 ? ' month.' : ' months.'))
})
</script>

<style scoped>
.period-grid { display: grid; grid-template-columns: repeat(auto-fit,minmax(min(250px,100%),1fr)); gap: 12px; }
.period-grid article { display: grid; align-content: start; gap: 7px; padding: 16px; background: var(--wash); border: 1px solid var(--line); border-radius: 14px; }
.period-grid article.current { border-color: var(--brand-line); background: var(--soft); }
.period-grid .v-pill { background: var(--surface); }
.period-grid svg, .period-grid strong { color: var(--blue); }
.period-grid strong { font-size: 19px; overflow-wrap: anywhere; }
.period-grid p, .period-rules { font-size: 13px; color: var(--muted); }
.period-rules { display: grid; gap: 8px; }
.period-rules b { color: var(--ink); margin-right: .7em; }
.period-notice { background: var(--wash); border-radius: 12px; padding: 12px 15px; font-size: 13px; color: var(--blue); }
</style>
