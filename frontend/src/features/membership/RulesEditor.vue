<template>
  <div class="member-stack">
    <article class="member-sheet">
      <div class="member-heading">
        <span class="member-symbol"><Icon name="cog" size="md" /></span>
        <div class="member-title"><h2>{{ tr('等级与周期','Levels and cycle') }}</h2>
          <p>{{ tr('共用一份管理员草稿。每 1 美元合格本金计 1 点。','One shared admin draft. Each $1 of qualifying principal earns 1 point.') }}</p>
        </div>
        <button class="member-action" @click="emit('reset')">{{ tr('恢复推荐规则','Restore preset') }}</button>
        <button class="member-action" :disabled="!!validate(rules)" @click="emit('preview')"><Icon name="eye" size="sm" />{{ tr('查看效果','Preview') }}</button>
      </div>
      <div class="member-body v-stack">
        <div class="v-settings">
          <div>
            <b>{{ tr('允许选择的周期','Available periods') }}</b>
            <div class="v-row v-period-toggles">
              <div v-for="c in cycles" :key="c" class="v-row">
                <Toggle :model-value="enabled.includes(c)" :aria-label="cycleName(c)" :data-testid="'enable-'+c"
                  :disabled="enabled.length===1 && enabled[0]===c" @update:model-value="setPeriod(c, $event)" />
                {{ cycleName(c) }}
              </div>
            </div>
          </div>
          <label>{{ tr('切换间隔（月）','Switch interval (months)') }}
            <input v-model.number="rules.cooldown_months" type="number" min="0" max="12" />
          </label>
          <label>{{ tr('7 日让利预警线 ($)','7-day savings warning ($)') }}
            <input v-model.number="rules.budget" type="number" min="0" step="0.01" />
          </label>
        </div>
        <div class="v-levels">
          <div v-for="(l,i) in rules.levels" :key="i" class="v-level">
            <b class="v-blue v-tier"><MemberEmblem :tier="i+1" :size="22" />VIP{{ i+1 }}</b>
            <label>{{ tr('显示名称','Name') }}<input v-model.trim="l.name" maxlength="16" /></label>
            <label>{{ tr('会员值下限','Min. points') }}<input v-model.number="l.points" type="number" min="1" max="100000000" :data-testid="'level-'+i" /></label>
            <label>{{ tr('档位并发','Tier slots') }}<input v-model.number="l.concurrency" type="number" min="1" max="10000" /></label>
          </div>
        </div>
        <p class="member-note">{{ enabled.length === 2
          ? tr('默认按近 30 天计算，首次切换无需等待。之后每次切换按设置的间隔生效，填 0 可随时切换。', 'The default is the last 30 days. The first switch is immediate. Set 0 to allow unlimited switches.')
          : tr('只启用一个周期时，所有客户使用该周期，保留原选择。', 'With one period enabled, it applies to all customers. Their previous choices are kept.') }}
          {{ tr('至少启用一个周期。预览只试算，正式发布后才影响新请求。', 'Keep at least one period enabled. Only live rules affect new requests.') }}</p>
      </div>
    </article>
    <article class="member-sheet">
      <div class="member-heading">
        <span class="member-symbol"><Icon name="swap" size="md" /></span>
        <div class="member-title">
          <h2>{{ tr('分组减免','Group discounts') }}</h2>
          <p>{{ tr('填 3 表示减免 3%。新增分组从零减免开始，仅含已启用的公开余额分组。','Enter 3 for 3% off. New groups start at zero. Only active public balance groups are listed.') }}</p>
        </div>
        <div class="v-row v-add">
          <Select v-model="newId" :options="available" :placeholder="tr('选择分组','Select group')" :aria-label="tr('选择分组','Select group')" :disabled="!available.length" />
          <button class="member-action" :disabled="!newId || rules.groups.length>=100" @click="add"><Icon name="plus" size="sm" />{{ tr('添加','Add') }}</button>
        </div>
      </div>
      <div class="member-body v-stack">
        <div v-if="rules.groups.length" class="v-scroll">
          <table class="v-table v-editor">
            <thead><tr>
              <th><div class="v-group-cell">
                <span class="v-order-heading">{{ tr('排序','Order') }}</span>
                {{ tr('分组 / 原倍率','Group / rate') }}
              </div></th>
              <th>{{ tr('底价倍率','Floor') }}</th>
              <th v-for="(l,i) in rules.levels" :key="i">{{ l.name }} (%)</th>
              <th>{{ tr('移除','Remove') }}</th>
            </tr></thead>
            <VueDraggable v-model="rules.groups" tag="tbody" handle=".v-order-grip" direction="vertical"
              :disabled="locked" :animation="motion === 'reduce' ? 0 : 160" ghost-class="v-order-ghost"
              :force-fallback="true" :fallback-tolerance="4" :scroll-sensitivity="52" :scroll-speed="12">
              <tr v-for="(o,index) in rules.groups" :key="o.group_id" :data-group-id="o.group_id">
                <th scope="row">
                  <div class="v-group-cell">
                    <div class="v-order">
                      <span class="v-order-grip" aria-hidden="true" :aria-disabled="locked" :title="tr('拖动排序','Drag to reorder')">
                        <svg viewBox="0 0 12 18" width="12" height="18" fill="currentColor">
                          <circle v-for="n in 6" :key="n" :cx="n % 2 ? 3 : 9" :cy="3 + 6 * Math.floor((n - 1) / 2)" r="1.5" />
                        </svg>
                      </span>
                      <button v-for="step in steps" :key="step.delta" type="button"
                        :aria-label="step.label + title(o)" :title="step.label + title(o)"
                        :disabled="locked || !rules.groups[index + step.delta]" @click="move(index, step.delta)">
                        <Icon :name="step.icon" size="sm" />
                      </button>
                    </div>
                    <div>{{ title(o) }}<small v-if="lookup(o)">{{ multiplier(rate(o)) }}</small></div>
                  </div>
                </th>
                <td><input v-model.number="o.floor" type="number" step="0.01" min="0" :aria-label="title(o)+tr(' 底价倍率',' floor')" /></td>
                <td v-for="(l,i) in rules.levels" :key="i">
                  <input v-model.number="o.discounts[i]" type="number" min="0" max="100" step="0.5" :aria-label="title(o)+' '+l.name+' %'" :data-testid="'discount-'+o.group_id+'-'+i" />
                  <small v-if="lookup(o) && Number.isFinite(o.discounts[i]) && Number.isFinite(o.floor)">
                    <span class="v-rate">{{ memberMultiplier(quote(rate(o),o,i+1).rate) }}</span>
                  </small>
                </td>
                <td><button class="member-link" :aria-label="tr('移除 ','Remove ')+title(o)" @click="rules.groups=rules.groups.filter(row=>row!==o)"><Icon name="trash" size="md" /></button></td>
              </tr>
            </VueDraggable>
          </table>
        </div>
        <p v-else class="member-note">{{ tr('尚未选择分组。可从上方添加。','No groups selected yet.') }}</p>
        <p class="sr-only" role="status">{{ announcement }}</p>
        <p v-if="rules.groups.length > 1" class="member-note">{{ tr('拖动左侧手柄或点击箭头调整顺序。保存草稿后，可分别更新预览和正式版。','Drag a handle or use the arrows to reorder. Save the draft to publish the new order to preview or live separately.') }}</p>
        <p class="member-note">{{ tr('下方数字为折后倍率。低于保护底价的原价不会上调。每笔只享受当前档位的减免。','Each field shows the resulting rate. Prices below the floor stay unchanged. Only the current tier applies.') }}</p>
      </div>
    </article>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { usePreferredReducedMotion } from '@vueuse/core'
import { VueDraggable } from 'vue-draggable-plus'
import { Icon } from '@/components/icons'
import Select from '@/components/common/Select.vue'
import MemberEmblem from './MemberEmblem.vue'
import Toggle from '@/components/common/Toggle.vue'
import { cycles, type Cycle, enabledPeriods, memberMultiplier, multiplier, quote, validate, type CatalogGroup, type Offer, type Rules } from './rules'
import { useCopy } from './useCopy'
const { tr, cycleName } = useCopy()
const props = defineProps<{ catalog: CatalogGroup[]; busy: boolean }>()
const rules = defineModel<Rules>({ required: true })
const emit = defineEmits<{ reset: []; preview: [] }>()
const enabled = computed(() => enabledPeriods(rules.value))
function setPeriod(c: Cycle, on: boolean) {
  const next = cycles.filter(period => period === c ? on : enabled.value.includes(period))
  if (!next.length) return
  rules.value.enabled_cycles = next
  rules.value.cycle = next[0]
}
const newId = ref<number>()
const available = computed(() => props.catalog.filter(g => !rules.value.groups.some(o => o.group_id === g.id))
  .map(g => ({ label: g.name + ' · ' + multiplier(g.rate_multiplier), value: g.id })))
const lookup = (o: Offer) => props.catalog.find(g => g.id === o.group_id)
const rate = (o: Offer) => lookup(o)?.rate_multiplier ?? 0
const title = (o: Offer) => lookup(o)?.name ?? tr('不可用分组 #','Unavailable group #') + o.group_id
const motion = usePreferredReducedMotion()
const locked = computed(() => props.busy || rules.value.groups.length < 2)
const steps = computed(() => [
  { delta: -1, label: tr('上移 ', 'Move up '), icon: 'chevronUp' },
  { delta: 1, label: tr('下移 ', 'Move down '), icon: 'chevronDown' }
] as const)
const announcement = ref('')
function move(index: number, delta: number) {
  const groups = rules.value.groups
  const target = index + delta
  if (locked.value || !groups[target]) return
  const [offer] = groups.splice(index, 1)
  groups.splice(target, 0, offer)
  announcement.value = tr(`${title(offer)} 已移至第 ${target + 1} 位`, `${title(offer)} moved to position ${target + 1}`)
}
function add() {
  const id = newId.value
  if (!id || !available.value.some(g => g.value === id)) return
  rules.value.groups.push({ group_id: id, floor: 0.01, discounts: rules.value.levels.map(() => 0) })
  newId.value = undefined
}
</script>
