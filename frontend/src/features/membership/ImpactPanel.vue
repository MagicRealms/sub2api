<template>
  <article class="member-sheet">
    <div class="member-heading">
      <span class="member-symbol"><Icon name="chartBar" size="md" /></span>
      <div class="member-title">
        <h2>{{ tr('按历史用量测算','Historical estimate') }}</h2>
        <p>{{ tr('近 7 天 · 按每笔请求发生时的会员值和实扣倍率试算，分别模拟所有用户选择同一周期的情况。', 'Last 7 days · Both policies use points and actual rates at the time of each request.') }}</p>
      </div>
      <button class="member-action is-primary" :disabled="busy || invalid" data-testid="estimate" @click="emit('estimate')">
        <Icon name="calculator" size="sm" />{{ busy ? tr('请稍候…','Please wait…') : report ? tr('重新测算','Recalculate') : tr('开始测算','Calculate') }}
      </button>
    </div>
    <div class="member-body v-stack">
      <template v-if="report && !stale">
        <p class="member-note">{{ tr('数据截至 ','As of ') }}{{ when(report.as_of) }} UTC+8</p>
        <div class="v-comparison" data-testid="impact-result">
          <article v-for="item in totals" :key="item.cycle" :class="{current:item.cycle===rules.cycle}">
            <div class="v-row"><Icon name="calendar" size="md" /><b>{{ cycleName(item.cycle) }}</b>
              <span v-if="item.cycle===rules.cycle" class="v-pill">{{ tr('默认周期','Default') }}</span>
            </div>
            <div><small>{{ tr('预计少扣','Estimated savings') }}</small>
              <strong :title="usd(item.savings)">{{ summary(item.savings) }}</strong>
              <span :class="item.savings>rules.budget?'v-warn':'v-green'">
                {{ item.savings>rules.budget ? tr('超出预警线 ','Over budget by ')+usd(item.savings-rules.budget) : tr('预警线 ','Budget ')+usd(rules.budget) }}
              </span>
            </div>
            <div class="v-facts">
              <div><small>{{ tr('当前达标','Eligible now') }}</small><b>{{ item.members }}</b></div>
              <div><small>{{ tr('7 日受惠','Benefited') }}</small><b>{{ item.beneficiaries }}</b></div>
              <div><small>{{ tr('样本实扣','Sample charges') }}</small><b :title="usd(item.cost)">{{ summary(item.cost) }}</b></div>
              <div><small>{{ tr('让利占比','Saved') }}</small><b>{{ item.cost ? (item.savings/item.cost*100).toFixed(2)+'%' : '—' }}</b></div>
            </div>
            <div class="v-row"><span v-for="(count,idx) in item.counts" :key="idx" class="v-pill">{{ rules.levels[idx].name }} · {{ count }}</span></div>
          </article>
        </div>
        <div v-if="rules.groups.length" class="v-scroll">
          <table class="v-table">
            <thead><tr>
              <th>{{ tr('分组','Group') }}</th><th>{{ tr('样本实扣','Actual cost') }}</th>
              <th v-for="cycle in cycles" :key="cycle">{{ cycleName(cycle) }} · {{ tr('少扣 / 受惠人数','Saved / users') }}</th>
            </tr></thead>
            <tbody>
              <tr v-for="g in breakdown" :key="g.id">
                <th>{{ g.name }}</th><td :title="usd(g.cost)">{{ summary(g.cost) }}</td>
                <td v-for="(v,i) in g.values" :key="i" :title="usd(v?.savings ?? 0)">{{ summary(v?.savings ?? 0) }} / {{ v?.beneficiaries ?? 0 }}</td>
              </tr>
            </tbody>
          </table>
        </div>
      </template>
      <div v-else class="v-alert">{{ report ? tr('规则已修改，请重新测算。','Rules changed. Recalculate to refresh.') : tr('点击开始测算，查看当前达标人数、各档人数和分组让利。无需先保存草稿。','Calculate to see eligible users, tier counts and savings by group. No need to save first.') }}</div>
      <div class="v-stack v-muted">
        <b>{{ tr('测算范围','Scope') }}</b>
        <p>{{ tr('仅统计当前启用的普通用户。按可查的非赠送余额码和已完成在线充值本金估算，排除已退款订单和人工调额，订单关联的兑换记录不重复计入。','Active non-admin users only. Uses recorded non-gift balance codes and completed online principal. Refunded orders, manual credits and duplicate redemptions are excluded.') }}</p>
        <p>{{ tr('按当前分组资格和专属价配置筛选余额文本请求，不含订阅、媒体和监测。受惠用户跨组去重。历史配置变化可能造成偏差，少扣金额未扣除成本和返利。','Uses current group eligibility and custom-rate exclusions. Balance text requests only, excluding subscriptions, media and probes. Users are deduplicated across groups. Past settings may differ. Costs and rebates are excluded.') }}</p>
      </div>
    </div>
  </article>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { Icon } from '@/components/icons'
import { cycles, usd, type CatalogGroup, type Report, type Rules } from './rules'
import { useCopy } from './useCopy'

const props = defineProps<{ rules: Rules; catalog: CatalogGroup[]; report?: Report; busy: boolean; stale: boolean; invalid: boolean }>()
const emit = defineEmits<{ estimate: [] }>()
const { tr, cycleName, when } = useCopy()
const summary = (amount: number) => amount > 0 && amount < 0.01 ? '<$0.01' : usd(+amount.toFixed(2))
const totals = computed(() => cycles.map(cycle => {
  const rows = props.report?.rows.filter(row => row.cycle === cycle) ?? []
  const total = rows.find(row => row.group_id === -1)
  const counts = props.rules.levels.map((_,i) => rows.find(row => row.group_id===0 && row.level===i+1)?.users ?? 0)
  return { cycle, counts, members: counts.reduce((s,n)=>s+n,0), savings:total?.savings ?? 0, cost:total?.cost ?? 0, beneficiaries:total?.beneficiaries ?? 0 }
}))
const breakdown = computed(() => props.rules.groups.map(({group_id:id}) => {
  const values = cycles.map(c => props.report?.rows.find(row => row.cycle===c && row.group_id===id))
  return { id, name:props.catalog.find(g=>g.id===id)?.name, values, cost:values[0]?.cost ?? 0 }
}))
</script>
