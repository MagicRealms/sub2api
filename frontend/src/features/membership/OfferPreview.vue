<template>
  <div class="member-stack">
    <article class="member-sheet">
      <div class="member-heading">
        <div class="member-title v-row">
          <h2>{{ tr('我的会员','My membership') }}</h2>
          <span class="v-pill">{{ tr('示例账户','Sample account') }}</span>
        </div>
        <button class="member-link" data-testid="deposits" @click="details=true"><Icon name="clock" size="sm" />{{ tr('会员值明细','Points history') }}</button>
        <button class="member-action" @click="emit('edit')"><Icon name="edit" size="sm" />{{ tr('调整权益','Edit benefits') }}</button>
      </div>
      <div class="member-body vip-overview">
        <div class="vip-card">
          <div class="vip-rank">
            <img src="./membership-crown.svg" width="48" height="48" alt="" />
            <div><small>{{ tr('当前等级','Current tier') }}</small><b>{{ name(tier) }}</b></div>
          </div>
          <div>
            <div class="v-row">
              <strong class="v-score">{{ current.score }}</strong>
              <span class="v-muted">{{ cycleName(rules.cycle) }}{{ tr('会员值',' points') }}</span>
            </div>
            <div class="v-track" role="progressbar" :aria-label="tr('升级进度','Tier progress')" :aria-valuenow="current.score"
              :aria-valuemin="0" :aria-valuemax="next?.points ?? current.score">
              <i :style="{ width: (next ? current.score / next.points * 100 : 100) + '%' }"></i>
            </div>
            <p v-if="next" class="v-blue">{{ tr('再得 ', 'Earn ') }}<b>{{ +(next.points-current.score).toFixed(8) }}</b>{{ tr(' 点升至 ', ' more to reach ') }}{{ next.name }}</p>
            <b v-else class="v-blue">{{ tr('已达到最高等级','Top tier reached') }}</b>
          </div>
          <div v-if="current.end" class="vip-expiry">
            <b>{{ addDays(current.end,1).split('-').join('/') }} {{ tr('到期 ', 'expires · ') }}{{ +(current.score-current.remaining).toFixed(8) }} {{ tr('点','points') }}</b>
            <span v-if="gap>0" class="v-muted">{{ tr('保留 ', 'Keep ') }}{{ name(tier) }}{{ tr(' 还差 ', ' with ') }}{{ gap }}{{ tr(' 点',' more points') }}</span>
            <span v-else class="v-muted">{{ tr('到期后剩余 ', 'Remaining ') }}{{ current.remaining }} {{ tr('点', 'points') }} · {{ name(levelFor(rules,current.remaining)) }}</span>
          </div>
          <button class="v-cycle" data-testid="compare" @click="compare=true">
            <Icon name="calendar" size="md" /><b>{{ cycleName(rules.cycle) }}</b>
            <span class="v-right">{{ tr('对比与切换','Compare') }}</span><Icon name="chevronRight" size="sm" />
          </button>
        </div>
        <div class="v-stack">
          <div class="v-scroll">
            <table class="v-table">
              <thead>
                <tr>
                  <th>{{ tr('等级','Tier') }}</th><th>{{ tr('会员值','Points') }}</th>
                  <th v-for="g in groups" :key="g.id">{{ g.name }}<small>{{ multiplier(g.rate_multiplier) }}</small></th>
                  <th>{{ tr('建议并发','Proposed slots') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(l,i) in rules.levels" :key="i" :class="{ 'is-current': tier===i+1 }">
                  <th>
                    <button class="member-link" :title="tr('用此门槛试算','Simulate this tier')" @click="tryTier(l.points)">
                      <Icon v-if="tier===i+1" name="checkCircle" size="sm" />{{ l.name }}
                    </button>
                  </th>
                  <td>≥ {{ l.points }}</td>
                  <td v-for="g in groups" :key="g.id">
                    <b>{{ multiplier(quote(g.rate_multiplier,g.offer,i+1).rate) }}</b>
                    <small>{{ tr('减免 ', 'Save ') }}{{ g.offer.discounts[i] }}%</small>
                  </td>
                  <td>{{ l.concurrency }}</td>
                </tr>
              </tbody>
            </table>
          </div>
          <div class="v-row member-note">
            {{ tr('点等级名称可按门槛试算。并发仅作对照，实际并发保持原值。','Select a tier to simulate its threshold. Live concurrency stays unchanged.') }}
            <button class="member-link v-right" @click="deposits=example(today)"><Icon name="refresh" size="xs" />{{ tr('还原示例','Reset sample') }}</button>
          </div>
        </div>
      </div>
    </article>
    <article class="member-sheet">
      <div class="member-heading">
        <span class="member-symbol"><Icon name="key" size="md" /></span>
        <div class="member-title">
          <h2>{{ tr('密钥选组预览','Key group preview') }}</h2>
          <p>{{ tr('按余额文本用量试算。专属倍率优先，订阅及独立媒体计费不参与。','Balance text usage only. Custom rates take precedence. Subscriptions and separate media charges are excluded.') }}</p>
        </div>
        <span class="v-pill">{{ name(tier) }}</span>
      </div>
      <div v-if="selected && preview" class="member-body v-stack">
        <div class="v-choices">
          <button v-for="g in groups" :key="g.id" :aria-pressed="g.id === selected.id" class="v-choice" @click="selectedId=g.id">
            <span class="v-row"><b>{{ g.name }}</b><Icon v-if="g.id===selected.id" name="checkCircle" size="sm" /></span>
            <span class="v-row">
              <del v-if="tier && !special && quote(g.rate_multiplier,g.offer,tier).saved">{{ multiplier(g.rate_multiplier) }}</del>
              <strong>{{ multiplier(quote(g.rate_multiplier,g.offer,tier,1,override).rate) }}</strong>
              <small v-if="special">{{ tr('专属价','Custom') }}</small>
              <small v-else-if="tier && quote(g.rate_multiplier,g.offer,tier).saved">{{ tr('会员价', 'Member') }}</small>
              <small v-else>{{ tr('原价','Standard') }}</small>
            </span>
          </button>
        </div>
        <div class="vip-quote">
          <label>{{ tr('标准计费额 ($)','Standard cost ($)') }}<input v-model.number="amount" type="number" min="0" step="0.01" /></label>
          <div>
            <label class="v-row"><input v-model="special" type="checkbox" />{{ tr('模拟专属倍率','Custom rate') }}</label>
            <input v-if="special" v-model.number="custom" type="number" min="0" step="0.01" :aria-label="tr('专属倍率','Custom multiplier')" />
          </div>
          <div><small>{{ tr('原应扣','Before') }}</small><b>{{ usd(baseCost*preview.normal) }}</b></div>
          <div><small>{{ tr('预计扣费','Estimated charge') }}</small><b class="v-blue" data-testid="vip-cost">{{ usd(preview.cost) }}</b></div>
          <div><small>{{ tr('节省','Saved') }}</small><b class="v-green">{{ usd(preview.saved) }}</b></div>
        </div>
        <p v-if="special || (!special && tier && preview.rate > selected.rate_multiplier*(1-selected.offer.discounts[tier-1]/100))" class="member-note">
          {{ special ? tr('已应用示例专属价，会员减免不叠加。','Custom rate applied. No additional discount.') : tr('已触发底价保护，倍率不会高于原倍率。','Floor applied. The original price will not increase.') }}
        </p>
      </div>
      <div v-else class="member-body"><button class="member-link" @click="emit('edit')">{{ tr('选择参与试算的分组','Choose eligible groups') }}<Icon name="arrowRight" size="sm" /></button></div>
    </article>

    <BaseDialog :show="compare" width="wide" :title="tr('会员值怎么算？','How do points work?')" @close="compare=false">
      <div class="market-theme vip v-stack">
        <p>{{ tr('每实充 1 美元等值本金得 1 点。赠送不计，消费不扣点。','Each $1 of qualifying principal earns 1 point. Bonuses and usage do not change points.') }}</p>
        <div class="v-comparison">
          <article v-for="item in policies" :key="item.cycle" :class="{current: item.cycle===rules.cycle}">
            <div class="v-row">
              <Icon name="calendar" size="md" /><b>{{ cycleName(item.cycle) }}</b>
              <span class="v-pill v-right">{{ item.cycle===rules.cycle ? tr('使用中','Current') : tr('切换后','Alternative') }}</span>
            </div>
            <strong>{{ item.info.score }} {{ tr('点','pt') }} · {{ name(levelFor(rules,item.info.score)) }}</strong>
            <p>{{ item.cycle==='rolling' ? tr('每笔保留 30 天，可跨月。','Each deposit counts for 30 days.') : tr('只算本月，每月 1 日清零。','Only this month counts. Resets on the 1st.') }}</p>
            <hr />
            <p>{{ tr('例如 4 月 25 日充值','For a deposit on April 25') }}</p>
            <b>{{ item.cycle==='rolling' ? tr('算到 5 月 24 日','Through May 24') : tr('算到 4 月 30 日','Through April 30') }}</b>
          </article>
        </div>
        <p class="member-note">{{ tr('两种算法使用同一组示例充值，按北京时间计算，包含充值当天。','Both use the same sample deposits. The credit date counts as day one in Beijing time.') }}</p>
        <p class="member-note">{{ tr('拟定切换间隔 ', 'Proposed interval ') }}{{ rules.cooldown_months }} {{ tr('个月。预览可随时切换，不影响余额。','months. Preview freely without affecting balances.') }}</p>
      </div>
      <template #footer>
        <button class="btn btn-secondary" @click="compare=false">{{ tr('暂不切换','Cancel') }}</button>
        <button class="btn btn-primary" data-testid="switch-cycle" @click="rules.cycle=alternate;compare=false">{{ tr('改为「','Use “') }}{{ cycleName(alternate) }}{{ tr('」','”') }}</button>
      </template>
    </BaseDialog>
    <BaseDialog :show="details" width="wide" :title="tr('会员值明细','Points history')" @close="details=false">
      <div class="market-theme vip v-stack">
        <div class="v-row">
          <span class="v-pill">{{ cycleName(rules.cycle) }}</span><b>{{ current.score }} {{ tr('点','points') }} · {{ name(tier) }}</b>
          <small>{{ today }} UTC+8</small>
        </div>
        <p class="member-note">{{ tr('可编辑示例充值。赠送金额不计分，明细仅在本次预览有效。','Edit the sample deposits. Bonuses are excluded. Samples are not saved with the draft.') }}</p>
        <div v-for="(d,i) in deposits" :key="i" class="v-deposit">
          <label>{{ tr('充值日期','Date') }}<input v-model="d.date" type="date" :max="today" min="2000-01-01" /></label>
          <label>{{ tr('本金 ($)','Principal ($)') }}<input v-model.number="d.amount" type="number" min="0" step="0.01" /></label>
          <label>{{ tr('赠送 ($)','Bonus ($)') }}<input v-model.number="d.bonus" type="number" min="0" step="0.01" /></label>
          <div><small>{{ tr('有效至','Valid through') }}</small><b>{{ lastDay(d.date,rules.cycle) || '—' }}</b>
            <small v-if="!d.date || d.date > today || !(d.amount > 0) || lastDay(d.date,rules.cycle) < today">{{ tr('未计入','Excluded') }}</small>
          </div>
          <button class="member-action" :aria-label="tr('移除','Remove') + (i+1)" @click="deposits.splice(i,1)"><Icon name="trash" size="sm" /></button>
        </div>
        <div class="v-row">
          <button class="member-link" :disabled="deposits.length>=30" @click="deposits.push({date:today,amount:10,bonus:0})"><Icon name="plus" size="sm" />{{ tr('添加充值','Add deposit') }}</button>
          <button class="member-link v-right" @click="deposits=example(today)">{{ tr('还原示例','Reset sample') }}</button>
        </div>
      </div>
      <template #footer><button class="btn btn-primary" @click="details=false">{{ tr('完成','Done') }}</button></template>
    </BaseDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { Icon } from '@/components/icons'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { addDays, balance, beijingDate, cycles, example, lastDay, levelFor, multiplier, quote, usd, type CatalogGroup, type Rules } from './rules'
import { useCopy } from './useCopy'

const rules = defineModel<Rules>({ required: true })
const props = defineProps<{ catalog: CatalogGroup[] }>()
const emit = defineEmits<{ edit: [] }>()
const { tr, cycleName } = useCopy()
const today = beijingDate()
const deposits = ref(example(today))
const compare = ref(false)
const details = ref(false)
const alternate = computed(() => rules.value.cycle === 'rolling' ? 'month' : 'rolling')
const policies = computed(() => cycles.map(cycle => ({cycle, info: balance(deposits.value,cycle,today)})))
const current = computed(() => balance(deposits.value,rules.value.cycle,today))
const tier = computed(() => levelFor(rules.value,current.value.score))
const name = (t: number) => rules.value.levels[t-1]?.name ?? tr('普通用户','Standard')
const gap = computed(() => +((rules.value.levels[tier.value-1]?.points ?? 0) - current.value.remaining).toFixed(8))
const next = computed(() => rules.value.levels[tier.value])
function tryTier(points: number) {
  deposits.value = [{date:today,amount:points,bonus:0}]
}

const selectedId = ref<number>()
const amount = ref(10)
const special = ref(false)
const custom = ref(0.1)
const override = computed(() => special.value ? Math.max(0, Number(custom.value)) : undefined)
const baseCost = computed(() => Math.max(0, Number(amount.value)))
const groups = computed(() => rules.value.groups.flatMap(offer => {
  const g = props.catalog.find(item => item.id === offer.group_id)
  return g ? [{ ...g, offer }] : []
}))
const selected = computed(() => groups.value.find(g => g.id === selectedId.value) ?? groups.value.find(g => g.name==='GPT-Pro') ?? groups.value[0])
const preview = computed(() => selected.value && quote(selected.value.rate_multiplier,selected.value.offer,tier.value,baseCost.value,override.value))
</script>
