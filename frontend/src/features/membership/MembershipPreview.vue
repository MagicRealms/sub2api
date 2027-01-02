<template>
  <AppLayout>
    <section class="market-theme member-page vip" data-testid="membership-preview">
    <header class="member-sheet">
      <div class="member-heading">
        <MemberEmblem :tier="2" :size="42" />
        <div class="member-title">
          <h2>{{ tr('会员管理', 'Membership management') }}</h2>
          <p>{{ tr('保存草稿后，可分别发布到预览和正式环境。', 'Save a draft, then publish each version independently.') }}</p>
        </div>
        <template v-if="rules">
          <span class="member-note" role="status">
            {{ draft.revision ? tr('草稿 v','Draft v') + draft.revision : tr('推荐方案','Preset') }}
            · {{ dirty ? tr('未保存', 'Unsaved') : draft.updated_at ? when(draft.updated_at) + ' UTC+8' : tr('尚未保存', 'Not saved') }}
          </span>
          <button class="member-action" :disabled="busy" @click="load(true)">
            <Icon name="refresh" size="sm" />{{ tr('重新加载', 'Reload') }}
          </button>
          <button class="member-action is-primary" data-testid="save-draft" :disabled="busy || !!invalid || (!dirty && !!draft.version)" @click="save">
            <Icon name="check" size="sm" />{{ saving ? tr('保存中…', 'Saving…') : tr('保存草稿', 'Save draft') }}
          </button>
        </template>
      </div>
      <div v-if="rules" class="v-publish">
        <div v-for="item in targets" :key="item.id" class="v-mode" :class="{ 'is-enabled': draft[item.id] }">
          <div class="v-row">
            <span class="member-symbol"><Icon :name="item.icon" size="md" /></span>
            <b>{{ item.name }}</b>
            <span class="v-pill">{{ draft[item.id] ? tr('已开启','On') + ' · v' + draft[item.id]?.revision : tr('已关闭','Off') }}</span>
            <Toggle class="v-right" :model-value="!!draft[item.id]" :aria-label="item.name" :data-testid="'switch-'+item.id"
              :disabled="busy || (!draft[item.id] && !publishable)" @update:model-value="ask(item.id, $event)" />
          </div>
          <p class="v-muted">{{ item.hint }}</p>
          <div v-if="draft[item.id]" class="v-row">
            <button class="member-link" @click="inspecting=item.id">{{ tr('查看已发布规则','View published rules') }}</button>
            <button v-if="draft[item.id]?.revision !== draft.revision" class="member-link v-right" :disabled="busy || !publishable"
              :data-testid="'sync-'+item.id" @click="ask(item.id,true)">{{ tr('更新至草稿 v','Publish draft v') }}{{ draft.revision }}</button>
          </div>
        </div>
      </div>
      <p v-if="rules && (!draft.version || dirty)" class="v-publish-note">{{ tr('请先保存草稿，再开启或更新。已开启的功能仍可单独关闭。','Save your draft before publishing. Active versions can be turned off at any time.') }}</p>
      <div v-if="rules" class="member-tabs vip-tabs">
        <button v-for="tab in tabs" :key="tab.id" :data-testid="'pilot-'+tab.id" :aria-pressed="page === tab.id" @click="page = tab.id">
          <Icon :name="tab.icon" size="sm" />{{ tab.name }}
        </button>
      </div>
      <div v-else-if="loading" class="member-body member-note">{{ tr('正在加载分组和会员草稿…', 'Loading groups and draft…') }}</div>
      <div v-if="error || invalid" class="v-alert v-error" role="alert">
        {{ error || invalid }}
        <button v-if="!rules" class="member-link" @click="load()">{{ tr('重试', 'Retry') }}</button>
        <button v-else-if="invalid && page !== 'rules'" class="member-link" @click="page = 'rules'">{{ tr('检查规则', 'Review rules') }}</button>
      </div>
    </header>
    <fieldset v-if="rules" class="member-stack" :disabled="busy && !estimating">
      <OfferPreview v-show="!invalid && page === 'view'" v-model="rules" :catalog="catalog" @edit="page='rules'" />
      <RulesEditor v-if="page === 'rules'" v-model="rules" :catalog="catalog" :busy="busy" @reset="reset" @preview="page='view'" />
      <ImpactPanel v-if="page === 'report'" :rules="rules" :catalog="catalog" :report="report" :busy="busy"
        :invalid="!!invalid" :stale="estimateKey !== estimateSnapshot" @estimate="estimate" />
    </fieldset>
    <BaseDialog :show="!!pending" :title="actionTitle" @close="!publishing && (pending=null)">
      <div v-if="pending" class="market-theme vip v-stack">
        <p>{{ pending.target === 'live'
          ? pending.enabled ? tr('确认后，新请求将按下方规则计算会员折扣和并发。已有余额、历史账单与预览版本保持不变。','New requests will use these discounts and concurrency limits. Balances, past charges and the preview stay unchanged.')
            : tr('关闭后，新请求恢复常规价格与原并发。预览开关不受影响。','New requests return to regular rates and original concurrency. Preview is unaffected.')
          : pending.enabled ? tr('用户可在个人资料查看试算结果，不改变实际扣费和并发。','Members can preview estimates in Profile. Charges and concurrency stay unchanged.')
            : tr('隐藏个人资料中的预览。正式权益不受影响。','Hide preview in Profile. Live benefits stay unchanged.') }}</p>
        <RuleSummary v-if="pending.enabled && draft.rules" :rules="draft.rules" :catalog="catalog" />
      </div>
      <template #footer>
        <button class="btn btn-secondary" :disabled="publishing" @click="pending=null">{{ tr('取消','Cancel') }}</button>
        <button class="btn btn-primary" data-testid="confirm-publication" :disabled="publishing" @click="publish">{{ tr('确认','Confirm') }}</button>
      </template>
    </BaseDialog>
    <BaseDialog :show="!!inspecting" :title="tr('已发布规则','Published rules')" width="wide" @close="inspecting=null">
      <div v-if="inspecting && inspected" class="market-theme vip v-stack">
        <b>{{ targetName(inspecting) }} · v{{ inspected.revision }} · {{ when(inspected.published_at) }} UTC+8</b>
        <RuleSummary :rules="inspected.rules" :catalog="catalog" />
      </div>
    </BaseDialog>
    </section>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import AppLayout from '@/components/layout/AppLayout.vue'
import Toggle from '@/components/common/Toggle.vue'
import MemberEmblem from './MemberEmblem.vue'
import BaseDialog from '@/components/common/BaseDialog.vue'
import RuleSummary from './RuleSummary.vue'
import '@/styles/member-pages.css'
import { Icon } from '@/components/icons'
import { apiClient } from '@/api/client'
import { getAll } from '@/api/admin/groups'
import { useAppStore } from '@/stores/app'
import { eligible, preset, validate, type Draft, type Target, type CatalogGroup, type Report, type Rules } from './rules'
import { useCopy } from './useCopy'
import OfferPreview from './OfferPreview.vue'
import RulesEditor from './RulesEditor.vue'
import ImpactPanel from './ImpactPanel.vue'
import './membership.css'

const { tr, when } = useCopy()
const app = useAppStore()
const endpoint = '/admin/settings/membership-preview'
const tabs = computed(() => [
  { id: 'rules', name: tr('规则调控', 'Rules'), icon: 'cog' },
  { id: 'view', name: tr('效果预览', 'Preview'), icon: 'eye' },
  { id: 'report', name: tr('近 7 日测算', '7-day estimate'), icon: 'chartBar' }
] as const)
const page = ref<'view' | 'rules' | 'report'>('rules')
const catalog = ref<CatalogGroup[]>([])
const draft = ref<Draft>({ version: 0, rules: null })
const rules = ref<Rules>()
const saved = ref('')
const snapshot = computed(() => JSON.stringify(rules.value))
// Reordering is a draft change, but estimates are keyed by group ID, independent of display order.
const estimateSnapshot = computed(() => rules.value ? JSON.stringify({
  ...rules.value, groups: [...rules.value.groups].sort((a, b) => a.group_id - b.group_id)
}) : '')
const dirty = computed(() => !!rules.value && saved.value !== snapshot.value)
const loading = ref(false)
const saving = ref(false)
const estimating = ref(false)
const publishing = ref(false)
const pending = ref<{ target: Target; enabled: boolean } | null>(null)
const inspecting = ref<Target | null>(null)
const inspected = computed(() => inspecting.value && draft.value[inspecting.value])
const targets = computed(() => [
  { id: 'preview', icon: 'eye', name: tr('预览查看','Preview access'), hint: tr('在个人资料展示试算等级和优惠，实际扣费和并发不变。','Show estimated tiers and prices in Profile. No changes to billing or concurrency.') },
  { id: 'live', icon: 'checkCircle', name: tr('正式生效','Live benefits'), hint: tr('对普通用户启用余额文本折扣和并发提升。专属价、订阅、媒体及管理员不参与。','Apply text discounts and higher concurrency to users. Custom prices, subscriptions, media and admins are excluded.') }
] as const)
const targetName = (id: Target) => targets.value.find(t => t.id === id)?.name
const actionTitle = computed(() => {
  const action = pending.value
  if (!action) return ''
  const verb = !action.enabled ? tr('关闭','Disable ') : draft.value[action.target] ? tr('更新','Update ') : tr('开启','Enable ')
  return verb + targetName(action.target) + (action.enabled ? ' · v' + draft.value.revision : '')
})
const busy = computed(() => publishing.value || loading.value || saving.value || estimating.value)
const report = ref<Report>()
const estimateKey = ref('')
const error = ref('')
const invalid = computed(() => {
  if (!rules.value) return ''
  switch (validate(rules.value)) {
    case 'settings': return tr('切换间隔为 0–12 个整月，预算为 0–10 亿美元，最多 4 位小数。', 'Enter 0–12 full months and a budget of $0–1B, up to four decimal places.')
    case 'levels': return tr('档位名称不能为空，门槛须为递增正整数。并发为 1–10000 的整数且不能逐档降低。', 'Use names, increasing positive integer thresholds and nondecreasing concurrency of 1–10,000.')
    case 'offers': return tr('减免为 0–100%，逐档不降低。底价倍率为 0–10000，最多 4 位小数。', 'Use nondecreasing discounts of 0–100% and a floor of 0–10,000 with up to four decimal places.')
  }
  if (rules.value.groups.some(g => !catalog.value.some(c => c.id === g.group_id))) return tr('有分组已停用或不再符合条件，请先移除。', 'Remove unavailable groups first.')
  return ''
})

const publishable = computed(() => !!draft.value.rules && !dirty.value && !invalid.value)
function ask(target: Target, enabled: boolean) {
  if (busy.value || (enabled && !publishable.value)) return
  pending.value = { target, enabled }
}
async function publish() {
  const action = pending.value
  if (!action || busy.value || (action.enabled && !publishable.value)) return
  publishing.value = true
  error.value = ''
  try {
    const { data } = await apiClient.put<Draft>(endpoint + '/publication', { version: draft.value.version, ...action })
    draft.value = data
    app.showSuccess(targetName(action.target) + (action.enabled ? tr('已发布',' published') : tr('已关闭',' disabled')))
  } catch (e) {
    error.value = (e as { status?: number }).status === 409
      ? tr('其他管理员已修改配置，请重新加载后再确认。','Settings have changed. Reload before confirming.')
      : tr('未确认开关状态，请重新加载并检查分组。','Could not confirm status. Reload and check eligible groups.')
  } finally {
    publishing.value = false
    pending.value = null
  }
}

function discard() {
  return !dirty.value || window.confirm(tr('有未保存的会员规则，放弃这些修改？', 'Discard unsaved changes to membership rules?'))
}
function beforeUnload(e: BeforeUnloadEvent) {
  if (dirty.value) { e.preventDefault(); e.returnValue = '' }
}
onBeforeRouteLeave(discard)
onMounted(() => {
  window.addEventListener('beforeunload', beforeUnload)
  void load()
})
onBeforeUnmount(() => window.removeEventListener('beforeunload', beforeUnload))

async function load(ask = false) {
  if (busy.value || (ask && !discard())) return
  loading.value = true
  error.value = ''
  try {
    const [{ data }, groups] = await Promise.all([apiClient.get<Draft>(endpoint), getAll()])
    catalog.value = groups.filter(eligible)
    draft.value = data
    rules.value = data.rules ? structuredClone(data.rules) : preset(catalog.value)
    saved.value = snapshot.value
    report.value = undefined
    if (invalid.value) page.value = 'rules'
  } catch {
    error.value = tr('未能加载最新草稿，请重新加载。','Could not load the latest draft. Please reload.')
  } finally { loading.value = false }
}
function reset() {
  if (!window.confirm(tr('恢复推荐规则？保存草稿后才会覆盖已保存的版本。','Restore the preset? Save to replace the stored draft.'))) return
  rules.value = preset(catalog.value)
}
async function save() {
  if (!rules.value || busy.value || invalid.value) return
  saving.value = true
  error.value = ''
  try {
    const { data } = await apiClient.put<Draft>(endpoint, { version: draft.value.version, rules: rules.value })
    draft.value = data
    rules.value = data.rules ? structuredClone(data.rules) : rules.value
    saved.value = snapshot.value
    app.showSuccess(tr('已保存草稿，已发布的版本保持不变', 'Draft saved. Published versions remain unchanged.'))
  } catch (e) {
    error.value = (e as { status?: number }).status === 409
      ? tr('其他管理员已更新草稿。当前修改已保留在页面，请核对后重新加载。','Another admin updated the draft. Your edits are still here. Review them before reloading.')
      : tr('草稿未保存，请重试。','Unable to save. Please retry.')
  } finally { saving.value = false }
}
async function estimate() {
  if (!rules.value || busy.value || invalid.value) return
  estimating.value = true
  error.value = ''
  const key = estimateSnapshot.value
  try {
    report.value = (await apiClient.post<Report>(endpoint + '/estimate', rules.value, { timeout: 15000 })).data
    estimateKey.value = key
  } catch {
    error.value = tr('本次测算未完成，请稍后重试。', 'This estimate did not finish. Try again later.')
  } finally { estimating.value = false }
}
</script>
