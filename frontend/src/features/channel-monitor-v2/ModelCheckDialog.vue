<script setup lang="ts">
import { computed, onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import {
  modelChecks,
  type CheckKind,
  type CheckHistory,
  type CheckQuote,
  type CheckReport
} from '@/api/modelChecks'
import { useAuthStore } from '@/stores/auth'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { MarketRow } from './market'

const props = defineProps<{ row: MarketRow; initial: CheckKind }>()
const emit = defineEmits<{ close: []; completed: [report: CheckReport] }>()
const { t, locale } = useI18n()
const auth = useAuthStore()
const label = (key: string) => t('channelMonitorV2.checks.' + key)
const tabs: CheckKind[] = ['fingerprint', 'svg']
const tab = ref(props.initial)
const target = computed(() => ({ model: props.row.model, group_id: props.row.group_id, kind: tab.value }))
const data = ref<CheckHistory>()
const keyId = ref<number>()
const quote = ref<CheckQuote>()
const report = ref<CheckReport>()
const shared = ref(false)
const records = computed(() => (shared.value ? data.value?.shared : data.value?.mine) ?? [])
const loading = ref(false)
const quoting = ref(false)
const running = ref(false)
const error = ref('')
const playback = ref(0)
const image = computed(() =>
  report.value?.svg ? 'data:image/svg+xml;charset=utf-8,' + encodeURIComponent(report.value.svg) : ''
)
const money = (value: number) => '$' + value.toFixed(value >= 0.00001 ? 6 : 9)
function stamp(date: string) {
  return new Date(date).toLocaleString(locale.value, {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit',
    second: '2-digit',
    hour12: false
  })
}
let reader: AbortController | undefined
let closed = false
let timer: ReturnType<typeof setTimeout> | undefined
function cancelQuote() {
  quote.value = undefined
  clearTimeout(timer)
}
function close() {
  if (!running.value) emit('close')
}
async function read() {
  if (running.value || quoting.value) return
  reader?.abort()
  const active = new AbortController()
  reader = active
  loading.value = true
  cancelQuote()
  error.value = ''
  try {
    const next = await modelChecks.history(target.value, active.signal)
    if (active.signal.aborted) return
    data.value = next
    if (!next.keys.some((k) => k.id === keyId.value)) keyId.value = next.keys[0]?.id
    shared.value = tab.value === 'fingerprint' && !next.mine.length && next.shared.length > 0
    report.value = records.value[0]
  } catch {
    if (!active.signal.aborted) error.value = label('noCharge')
  } finally {
    if (!active.signal.aborted) loading.value = false
  }
}
watch(
  tab,
  () => {
    data.value = undefined
    report.value = undefined
    shared.value = false
    void read()
  },
  { immediate: true }
)
watch(keyId, cancelQuote)
onBeforeUnmount(() => {
  closed = true
  reader?.abort()
  cancelQuote()
})
async function estimate() {
  if (loading.value || quoting.value || running.value || !keyId.value || !data.value?.enabled) return
  quoting.value = true
  error.value = ''
  try {
    const next = await modelChecks.quote(target.value, keyId.value)
    if (closed) return
    quote.value = next
    timer = setTimeout(cancelQuote, 115000)
  } catch (e) {
    error.value = extractApiErrorMessage(e, label('noCharge'))
  } finally {
    quoting.value = false
  }
}
async function confirm() {
  if (!quote.value || running.value || !keyId.value || !data.value?.enabled) return
  const ticket = quote.value.id
  cancelQuote()
  running.value = true
  error.value = ''
  try {
    const result = await modelChecks.run(target.value, keyId.value, ticket)
    if (closed) return
    report.value = result
    shared.value = false
    if (!result.id) error.value = label('notSaved')
    data.value.mine = [result, ...data.value.mine].slice(0, 6)
    if (tab.value === 'fingerprint' && result.evidence) {
      data.value.shared = [result, ...data.value.shared].slice(0, 6)
      emit('completed', result)
    }
    void auth.refreshUser().catch(() => undefined)
  } catch (e) {
    const status = (e as { status?: number }).status ?? 0
    error.value =
      status >= 400 && status < 500 ? extractApiErrorMessage(e, label('timeout')) : label('timeout')
  } finally {
    running.value = false
  }
}
function history(next: boolean) {
  shared.value = next
  report.value = records.value[0]
}
</script>

<template>
  <BaseDialog
    show
    width="extra-wide"
    :title="label('title')"
    :show-close-button="!running"
    :close-on-escape="!running"
    @close="close"
  >
    <div class="market-theme checks" data-testid="model-check">
      <header class="model-bar">
        <span class="model-logo"><ModelIcon :model="row.model" size="25px" /></span>
        <div class="min-w-0">
          <strong class="block truncate">{{ row.model }}</strong>
          <span class="muted block truncate">#{{ row.group_id }} · {{ row.group_name }}</span>
        </div>
        <span class="muted note">{{ label('free') }}</span>
      </header>
      <div class="check-tabs">
        <button
          v-for="type in tabs"
          :key="type"
          type="button"
          :disabled="running || quoting"
          :aria-pressed="type === tab"
          @click="tab = type"
        >
          <Icon :name="type === 'fingerprint' ? 'shield' : 'eye'" size="sm" />{{
            label(type === 'svg' ? 'animation' : type)
          }}
        </button>
        <button
          type="button"
          class="ml-auto"
          :aria-label="t('common.refresh')"
          :disabled="loading || running || quoting"
          @click="read"
        >
          <Icon name="refresh" size="sm" :class="{ 'animate-spin': loading }" />
        </button>
      </div>
      <div class="check-columns">
        <section class="pane evidence">
          <div class="flex flex-wrap items-center gap-2">
            <b>{{ label(tab === 'fingerprint' ? 'details' : 'animation') }}</b>
            <span v-if="report" class="tag" :data-result="report.status">{{ label(report.status) }}</span>
          </div>
          <p class="muted">{{ label(tab === 'fingerprint' ? 'method' : 'artHelp') }}</p>
          <div v-if="running" class="empty-state" role="status">
            <Icon name="refresh" class="animate-spin" size="lg" />{{ label('running') }}
          </div>
          <div v-else-if="!report" class="empty-state">
            <Icon :name="tab === 'fingerprint' ? 'shield' : 'eye'" size="xl" />
            {{ loading ? t('common.loading') : label('noResult') }}
          </div>
          <template v-else>
            <div class="muted flex flex-wrap gap-2">
              {{ stamp(report.at) }} · {{ (report.duration_ms / 1000).toFixed(1) }}s
            </div>
            <div v-if="report.evidence" class="signals">
              <div v-for="(signal, i) in report.evidence" :key="signal.dimension">
                <small>{{ String(i + 1).padStart(2, '0') }}</small>
                {{ label(signal.dimension) }}
                <span class="tag ml-auto" :data-result="signal.verdict">{{ label(signal.verdict) }}</span>
              </div>
            </div>
            <template v-else-if="image">
              <img :key="playback" class="art" :src="image" :alt="label('animation')" />
              <button
                class="btn btn-secondary self-start"
                type="button"
                data-testid="check-replay"
                @click="playback++"
              >
                <Icon name="refresh" size="sm" />{{ label('replay') }}
              </button>
            </template>
            <p v-else class="caution">{{ label('checkFailed') }}</p>
          </template>
        </section>
        <div class="check-side">
          <section class="pane">
            <label v-if="data?.enabled" class="font-semibold text-xs"
              >{{ label('keyTitle') }}
              <select
                v-model.number="keyId"
                class="input mt-2 w-full"
                :disabled="running || quoting || loading"
              >
                <option v-for="item in data.keys" :key="item.id" :value="item.id">
                  {{ item.name }} · #{{ item.id }}
                </option>
              </select>
            </label>
            <div v-if="data && !data.enabled" class="muted">
              {{ label(data.reason || 'disabled') }}
              <router-link v-if="data.reason === 'key'" class="text-sky-600" to="/keys"
                >{{ t('nav.apiKeys') }} →</router-link
              >
            </div>
            <template v-if="data?.enabled">
              <div class="caution">
                {{ label('cost') }}
                <div class="mt-1">{{ label(tab === 'svg' ? 'private' : 'anonymous') }}</div>
              </div>
              <template v-if="quote">
                <div class="price" data-testid="check-quote">
                  <div>
                    {{ label('estimate') }} <b>{{ money(quote.estimate) }}</b>
                  </div>
                  <div>
                    {{ label('balance') }} <span>{{ money(quote.balance) }}</span>
                  </div>
                  <p class="muted">
                    {{
                      t('channelMonitorV2.checks.billing', {
                        input: quote.input_tokens,
                        output: quote.output_tokens
                      })
                    }}
                  </p>
                </div>
                <div class="flex flex-wrap gap-2">
                  <button type="button" class="btn btn-secondary" @click="cancelQuote">
                    {{ t('common.cancel') }}
                  </button>
                  <button
                    type="button"
                    data-testid="check-confirm"
                    class="btn btn-primary flex-1"
                    @click="confirm"
                  >
                    {{ label('confirm') }}
                  </button>
                </div>
              </template>
              <button
                v-else
                type="button"
                data-testid="check-estimate"
                class="btn btn-primary"
                :disabled="running || quoting || loading"
                @click="estimate"
              >
                <Icon name="bolt" size="sm" />{{
                  running ? label('running') : quoting ? t('common.loading') : label('quote')
                }}
              </button>
            </template>
            <p v-if="error" role="alert" class="text-red-500 text-xs">{{ error }}</p>
          </section>
          <section class="pane">
            <div class="history">
              <button type="button" :aria-pressed="!shared" :disabled="running" @click="history(false)">
                {{ label('mine') }}
              </button>
              <button
                v-if="tab === 'fingerprint'"
                type="button"
                :aria-pressed="shared"
                :disabled="running"
                @click="history(true)"
              >
                {{ label('shared') }}
              </button>
            </div>
            <div class="muted">{{ label('history') }}</div>
            <div v-if="!records.length" class="muted py-2">{{ label('noResult') }}</div>
            <div v-else class="record-list">
              <button
                v-for="rowItem in records"
                :key="rowItem.id"
                :aria-pressed="rowItem.id === report?.id"
                :disabled="running"
                type="button"
                @click="report = rowItem"
              >
                {{ stamp(rowItem.at)
                }}<span class="tag" :data-result="rowItem.status">{{ label(rowItem.status) }}</span>
              </button>
            </div>
          </section>
        </div>
      </div>
    </div>
    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="running" @click="close">
        {{ t('common.close') }}
      </button>
    </template>
  </BaseDialog>
</template>

<style scoped>
.checks {
  font-size: 14px;
  line-height: 1.6;
}
.model-bar,
.check-tabs,
.check-tabs button,
.history,
.signals > div,
.record-list button,
.price > div {
  display: flex;
  align-items: center;
  gap: 10px;
}
.model-bar {
  padding: 13px 16px;
  background: var(--wash);
  border: 1px solid var(--line);
  border-radius: 13px;
}
.model-bar strong {
  font:
    650 16px/1.6 ui-monospace,
    monospace;
}
.note {
  margin-left: auto;
  max-width: 49%;
}
.check-tabs {
  margin-block: 14px;
  gap: 5px;
}
.check-tabs button,
.history button {
  font-weight: 600;
  font-size: 13px;
  padding: 9px 12px;
  border-radius: 9px;
  color: var(--muted);
}
button[aria-pressed='true'],
.check-tabs button:hover,
.history button:hover {
  background: var(--soft);
  color: var(--blue);
}
.check-columns {
  display: grid;
  grid-template-columns: minmax(0, 1.3fr) minmax(310px, 1fr);
  gap: 16px;
}
.pane,
.check-side {
  display: flex;
  flex-direction: column;
  gap: 12px;
  min-width: 0;
}
.pane {
  border: 1px solid var(--line);
  padding: 18px;
  border-radius: 14px;
}
.empty-state {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 12px;
  flex: 1;
  min-height: 180px;
  background: var(--wash);
  border-radius: 12px;
  color: var(--muted);
}
.caution {
  padding: 10px 12px;
  background: #ed9c1b12;
  border: 1px solid #ed9c1b40;
  border-radius: 9px;
  font-size: 12px;
  color: #935611;
}
.dark .caution {
  color: #ffd393;
}
.price {
  display: grid;
  gap: 8px;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}
.price b {
  color: var(--blue);
  font-size: 18px;
}
.signals,
.record-list {
  display: grid;
  gap: 8px;
}
.signals > div,
.record-list button {
  padding: 12px;
  background: var(--wash);
  border-radius: 10px;
  border: 1px solid transparent;
  font-size: 13px;
}
.signals small {
  color: var(--muted);
  font:
    12px ui-monospace,
    monospace;
}
.tag {
  display: inline-block;
  padding: 2px 8px;
  border-radius: 8px;
  background: var(--wash);
  font-size: 12px;
  white-space: nowrap;
  color: var(--muted);
}
.tag:is([data-result='pass'], [data-result='ready'], [data-result='matched']) {
  background: #11bd861c;
  color: #047d59;
}
.dark .tag:is([data-result='pass'], [data-result='ready'], [data-result='matched']) {
  color: #59e1ba;
}
.tag:is([data-result='different'], [data-result='miss'], [data-result='failed']) {
  background: #f2972117;
  color: #ac5811;
}
.dark .tag:is([data-result='different'], [data-result='miss'], [data-result='failed']) {
  color: #ffb866;
}
.record-list button,
.price > div {
  justify-content: space-between;
}
.record-list button {
  font-size: 12px;
  padding: 7px 9px;
}
.record-list button:hover,
.record-list button[aria-pressed='true'] {
  border-color: var(--highlight);
  background: var(--soft);
}
.art {
  width: 100%;
  aspect-ratio: 16/9;
  object-fit: contain;
  background: white;
  border-radius: 10px;
}
@media (max-width: 800px) {
  .check-columns {
    grid-template-columns: minmax(0, 1fr);
  }
  .model-bar {
    flex-wrap: wrap;
  }
  .note {
    max-width: none;
    width: 100%;
  }
  .check-tabs button,
  .history button {
    padding: 7px;
    gap: 5px;
    font-size: 12px;
  }
  .pane {
    padding: 12px;
  }
  .empty-state {
    min-height: 75px;
  }
}
</style>
