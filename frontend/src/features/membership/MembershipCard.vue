<template>
  <div class="vip-card">
    <div class="vip-rank">
      <MemberEmblem :tier="tier" />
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
    <slot />
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { addDays, levelFor, type Rules, type balance } from './rules'
import { useCopy } from './useCopy'
import MemberEmblem from './MemberEmblem.vue'

const props = defineProps<{ rules: Pick<Rules, 'cycle' | 'levels'>; current: ReturnType<typeof balance>; tier: number }>()
const { tr, cycleName } = useCopy()
const name = (t: number) => props.rules.levels[t-1]?.name ?? tr('普通会员','Standard')
const gap = computed(() => +((props.rules.levels[props.tier-1]?.points ?? 0) - props.current.remaining).toFixed(8))
const next = computed(() => props.rules.levels[props.tier])
</script>
