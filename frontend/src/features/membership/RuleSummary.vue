<template>
  <p>{{ enabledPeriods(rules).map(cycleName).join(' / ') }} · {{ tr('切换间隔 ', 'Switch interval ') }}{{ rules.cooldown_months }} {{ tr('个月','months') }} · {{ tr('每 1 美元合格本金计 1 点，并发取原值与档位中的较高值。', 'One point per eligible dollar. Existing higher concurrency is retained.') }}</p>
  <div class="v-scroll">
    <table class="v-table">
      <thead><tr><th>{{ tr('等级','Tier') }}</th><th>{{ tr('会员值','Points') }}</th><th>{{ tr('并发','Slots') }}</th>
        <th v-for="g in rules.groups" :key="g.group_id">
          {{ catalog.find(c => c.id === g.group_id)?.name ?? '#' + g.group_id }}
          <small>{{ tr('底价','Floor') }} {{ multiplier(g.floor) }}</small>
        </th>
      </tr></thead>
      <tbody>
        <tr v-for="(l,i) in rules.levels" :key="i">
          <th><span class="v-tier"><MemberEmblem :tier="i+1" :size="22" />{{ l.name }}</span></th><td>≥ {{ l.points }}</td><td>{{ l.concurrency }}</td>
          <td v-for="g in rules.groups" :key="g.group_id">−{{ g.discounts[i] }}%</td>
        </tr>
      </tbody>
    </table>
  </div>
</template>

<script setup lang="ts">
import MemberEmblem from './MemberEmblem.vue'
import { enabledPeriods, multiplier, type CatalogGroup, type Rules } from './rules'
import { useCopy } from './useCopy'
defineProps<{ rules: Rules; catalog: CatalogGroup[] }>()
const { tr, cycleName } = useCopy()
</script>
