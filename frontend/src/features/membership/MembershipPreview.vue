<template>
  <section class="member-stack vip" data-testid="membership-preview">
    <header class="member-sheet">
      <div class="member-heading">
        <span class="member-symbol"><Icon name="sparkles" size="lg" /></span>
        <div class="member-title">
          <div class="v-row">
            <h2>{{ tr('会员试运营', 'Membership pilot') }}</h2>
            <span class="v-pill"><Icon name="lock" size="xs" />{{ tr('仅管理员可见', 'Admins only') }}</span>
          </div>
          <p>{{ tr('草稿仅供预览和测算，保存后也不会改变用户的价格、余额或并发。', 'Drafts are for simulation only. Saving does not change prices, balances or concurrency.') }}</p>
        </div>
        <template v-if="rules">
          <span class="member-note" role="status">
            {{ draft.version ? 'v' + draft.version : tr('推荐方案','Preset') }}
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
      <RulesEditor v-if="page === 'rules'" v-model="rules" :catalog="catalog" @reset="reset" @preview="page='view'" />
      <ImpactPanel v-if="page === 'report'" :rules="rules" :catalog="catalog" :report="report" :busy="busy"
        :invalid="!!invalid" :stale="estimateKey !== snapshot" @estimate="estimate" />
    </fieldset>
  </section>
</template>

<script setup lang="ts">
import { computed, ref, onMounted, onBeforeUnmount } from 'vue'
import { onBeforeRouteLeave } from 'vue-router'
import { Icon } from '@/components/icons'
import { apiClient } from '@/api/client'
import { getAll } from '@/api/admin/groups'
import { useAppStore } from '@/stores/app'
import { eligible, preset, validate, type Draft, type CatalogGroup, type Report, type Rules } from './rules'
import { useCopy } from './useCopy'
import OfferPreview from './OfferPreview.vue'
import RulesEditor from './RulesEditor.vue'
import ImpactPanel from './ImpactPanel.vue'
import './membership.css'

const { tr, when } = useCopy()
const app = useAppStore()
const endpoint = '/admin/settings/membership-preview'
const tabs = computed(() => [
  { id: 'view', name: tr('会员预览', 'Preview'), icon: 'eye' },
  { id: 'rules', name: tr('规则调控', 'Rules'), icon: 'cog' },
  { id: 'report', name: tr('近 7 日测算', '7-day estimate'), icon: 'chartBar' }
] as const)
const page = ref<'view' | 'rules' | 'report'>('view')
const catalog = ref<CatalogGroup[]>([])
const draft = ref<Draft>({ version: 0, rules: null })
const rules = ref<Rules>()
const saved = ref('')
const snapshot = computed(() => JSON.stringify(rules.value))
const dirty = computed(() => !!rules.value && saved.value !== snapshot.value)
const loading = ref(false)
const saving = ref(false)
const estimating = ref(false)
const busy = computed(() => loading.value || saving.value || estimating.value)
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
    rules.value = data.rules ?? preset(catalog.value)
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
    saved.value = JSON.stringify(data.rules)
    app.showSuccess(tr('已保存管理员草稿，会员权益未开放', 'Draft saved for admins. Benefits remain inactive.'))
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
  const key = snapshot.value
  try {
    report.value = (await apiClient.post<Report>(endpoint + '/estimate', rules.value, { timeout: 15000 })).data
    estimateKey.value = key
  } catch {
    error.value = tr('本次测算未完成，请稍后重试。', 'This estimate did not finish. Try again later.')
  } finally { estimating.value = false }
}
</script>
