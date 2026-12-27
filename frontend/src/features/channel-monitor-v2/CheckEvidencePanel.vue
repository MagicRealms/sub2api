<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { modelChecks, type CheckReport, type CheckSample } from '@/api/modelChecks'

const props = defineProps<{ report: CheckReport; admin: boolean }>()
const { t } = useI18n()
const label = (key: string) => t('channelMonitorV2.checks.' + key)
function responseLabel(sample: CheckSample) {
  if (sample.reason) return label(sample.reason)
  if (!sample.valid) return label('unknown')
  return label(sample.format ? 'valid' : 'normalized')
}
const behavior = computed(() => props.report.behavior)
const summaryHint = computed(() => {
  if (props.report.status === 'corePassed') return 'coreHint'
  if (props.report.status === 'samplePassed') return 'sampleHint'
  if (props.report.status === 'consistencyPassed') return 'consistencyHint'
  return ''
})
const familyNames: Record<string, string> = {
  deepseek: 'DeepSeek', gemini: 'Gemini', claude: 'Claude', qwen: 'Qwen', kimi: 'Kimi',
  grok: 'Grok', mistral: 'Mistral', minimax: 'MiniMax', mimo: 'MiMo', llama: 'Llama'
}
const familyName = (id: string) => familyNames[id] ?? id.toUpperCase()
const candidates = computed(() => {
  const b = behavior.value
  if (!b?.candidates || (b.family && !b.has_reference)) return []
  return b.candidates.filter((c) => !b.family || c.family === b.family)
})
const registration = ref<'idle' | 'confirm' | 'busy' | 'done' | 'error'>('idle')
const percent = (value: number, total: number) => total > 0 ? Math.round((value * 1000) / total) / 10 + '%' : '—'
async function enroll() {
  if (!props.admin || !props.report.can_enroll || registration.value !== 'confirm') return
  registration.value = 'busy'
  try {
    await modelChecks.enroll(props.report)
    registration.value = 'done'
  } catch {
    registration.value = 'error'
  }
}
function verdictName(dimension: string, verdict: string) {
  if (dimension === 'blind') return 'referenceOnly'
  if (dimension === 'feature' && props.report.status === 'samplePassed') return 'partialResponse'
  if (dimension !== 'identity') return verdict
  if (verdict === 'pass' && !props.report.candidates?.length && behavior.value?.status === 'behaviorClosest') {
    return 'similarBehavior'
  }
  if (verdict !== 'unknown') return verdict
  if (props.report.status === 'consistencyPassed') return 'behaviorStable'
  if (summaryHint.value) return 'unverified'
  return behavior.value?.samples === 3 ? 'behaviorOnly' : 'unverified'
}
const questions = ['checksum', 'arithmetic', 'reverse', 'phrase']
const samples = computed(() => props.report.samples ?? [])
const echoSummary = computed(() => {
  const declared = props.report.model.toLowerCase()
  const total = Math.max(props.report.attempts ?? 0, samples.value.length)
  let hits = 0
  let returned = 0
  const others = new Map<string, { name: string; count: number }>()
  for (const { echo } of samples.value) {
    if (!echo) continue
    returned++
    const key = echo.toLowerCase()
    if (key === declared) {
      hits++
    } else {
      const entry = others.get(key) ?? { name: echo, count: 0 }
      entry.count++
      others.set(key, entry)
    }
  }
  return {
    hits,
    total,
    percent: total ? Math.round((hits * 1000) / total) / 10 : 0,
    missing: total - returned,
    others: [...others.values()]
  }
})
const families = computed(() => [
  ...new Set(samples.value.map((s) => s.family?.toUpperCase()).filter(Boolean))
])
const protocols = computed(() => [...new Set(samples.value.map((s) => s.protocol).filter(Boolean))])
const answers = computed(() => samples.value.flatMap(s => s.blind ?? []).filter(v => v === 'pass' || v === 'miss'))
const correct = computed(() => answers.value.filter(v => v === 'pass').length)
</script>

<template>
  <div v-if="samples.length" class="summary">
    <div>
      <small>{{ label('declared') }}</small
      ><strong>{{ report.model }}</strong>
    </div>
    <div>
      <small>{{ label('validSamples') }}</small
      ><strong>{{ report.valid ?? 0 }} / 3</strong>
    </div>
    <div>
      <small>{{ label('modelShare') }}</small>
      <strong :class="{ 'passed-count': echoSummary.total && echoSummary.hits === echoSummary.total }">
        {{ echoSummary.total ? echoSummary.percent + '%' : '—' }}
      </strong>
    </div>
  </div>
  <div v-if="report.reason" class="notice">{{ label(report.reason) }}</div>
  <div class="signals">
    <div v-for="(signal, i) in report.evidence" :key="signal.dimension" :data-verdict="signal.dimension === 'blind' ? 'reference' : signal.verdict">
      <header>
        <small>{{ String(i + 1).padStart(2, '0') }}</small>
        <b>{{ label(signal.dimension) }}</b>
        <span :data-result="signal.dimension === 'blind' ? 'reference' : signal.verdict">{{
          label(verdictName(signal.dimension, signal.verdict))
        }}</span>
      </header>
      <template v-if="samples.length">
        <template v-if="signal.dimension === 'identity'">
          <div v-if="behavior" class="behavior">
            <div class="profile-stats">
              <span>{{ label('behaviorAnswers') }} <b>{{ behavior.samples }} / 3</b></span>
              <template v-if="behavior.samples === 3">
                <span>{{ label('unanimous') }} <b>{{ behavior.unanimous }} / 12</b></span>
                <span class="pair-score">
                  {{ label('repeatability') }}
                  <b>{{ behavior.pairs }} / {{ behavior.total }}</b>
                  <span>({{ percent(behavior.pairs, behavior.total) }})</span>
                </span>
              </template>
            </div>
            <p v-if="summaryHint" class="run-summary">{{ label(summaryHint) }}</p>
            <p v-if="behavior.family" class="sub scope">
              {{ label('comparisonFamily') }} <b>{{ familyName(behavior.family) }}</b>
              <span v-if="behavior.status === 'behaviorCollected' || (behavior.status === 'behaviorUnstable' && !behavior.has_reference)">
                · {{ label('behaviorCollected') }}
              </span>
            </p>
            <p v-if="(!behavior.family || behavior.status !== 'behaviorCollected') && !['corePassed', 'samplePassed'].includes(report.status)" class="sub">
              {{ label(behavior.status) }}
            </p>
            <template v-if="candidates.length">
              <div v-for="(item, rank) in candidates" :key="item.model" class="match-row"
                :class="{ leading: rank === 0 && behavior.status === 'behaviorClosest' }">
                <div class="match-name">
                  <small>#{{ rank + 1 }}</small>
                  <b>{{ item.model }}</b>
                  <small v-if="item.model.toLowerCase() === report.model.toLowerCase()" class="declared">
                    {{ label('declared') }}
                  </small>
                </div>
                <div class="match-score">{{ label('similarity') }} <b>{{ percent(item.hits, behavior.total) }}</b></div>
                <progress :aria-label="item.model" :max="behavior.total" :value="item.hits"></progress>
              </div>
            </template>
            <details class="sub score-details">
              <summary>{{ label('behaviorMethod') }}</summary>
              <p>{{ label('behaviorExplanation') }}</p>
              <p>{{ label('consistencyRule') }}</p>
              <div v-for="item in candidates" :key="item.model">
                {{ item.model }} · {{ item.hits }} / {{ behavior.total }} · {{ label('referenceStability') }}
                {{ percent(item.stability, behavior.total) }}
              </div>
            </details>
            <div v-if="admin && report.can_enroll" class="enroll">
              <button v-if="registration === 'idle'" class="btn btn-secondary btn-sm" type="button"
                @click="registration = 'confirm'">{{ label('saveProfile') }}</button>
              <template v-else-if="registration === 'confirm'">
                <p>{{ t('channelMonitorV2.checks.confirmProfile', { model: report.model }) }}</p>
                <div class="flex flex-wrap gap-2 mt-2">
                  <button type="button" class="btn btn-primary btn-sm" @click="enroll">{{ label('confirmSave') }}</button>
                  <button type="button" class="btn btn-secondary btn-sm" @click="registration = 'idle'">{{ t('common.cancel') }}</button>
                </div>
              </template>
              <span v-else role="status">{{ registration === 'busy' ? t('common.loading') : label(registration === 'done' ? 'profileSaved' : 'profileError') }}</span>
            </div>
          </div>
          <template v-if="report.identity">
            <div class="identity-stats">
              <span>{{ label('nativeSamples') }} <b>{{ report.identity.native_samples }} / {{ report.valid }}</b></span>
              <span v-if="report.identity.native_samples > 1">
                {{ label('nativeAgreement') }}
                <b>{{ report.identity.native_agreement }} / {{ report.identity.native_samples }}</b>
              </span>
              <span v-if="report.valid">
                {{ label('shapeAgreement') }} <b>{{ report.identity.shape_agreement }} / {{ report.valid }}</b>
              </span>
            </div>
            <div v-if="report.identity.reason && (!behavior || report.identity.native_samples)" class="sub">
              {{ label(report.identity.reason) }}
            </div>
          </template>
          <div v-else-if="!report.candidates?.length" class="sub">{{ label('uncalibrated') }}</div>
          <div v-for="(candidate, n) in report.candidates" :key="candidate.model" class="candidate">
            <span>#{{ n + 1 }} {{ candidate.model }}</span>
            <span>{{ label('hits') }} {{ candidate.hits }} / 3</span>
            <progress max="3" :value="candidate.hits"></progress>
          </div>
          <details v-if="admin && report.reference" class="sub">
            <summary>{{ label('referenceCode') }}</summary>
            <code class="select-all">{{ report.reference }}</code>
          </details>
        </template>
        <div v-else-if="signal.dimension === 'family'" class="sub">
          {{ label('observed') }} <strong>{{ families.join(' / ') || '—' }}</strong>
        </div>
        <template v-else-if="signal.dimension === 'blind'">
          <div class="sub">
            {{ label('passed') }} {{ answers.length ? correct + ' / ' + answers.length : '—' }}
            <span v-if="answers.length < 12"> · {{ t('channelMonitorV2.checks.unanswered', { count: 12 - answers.length }) }}</span>
          </div>
          <div class="questions">
            <div v-for="(question, q) in questions" :key="question">
              <b>{{ label(question) }}</b>
              <div>
                <span
                  v-for="n in 3"
                  :key="n"
                  :data-result="samples[n - 1]?.blind?.[q] || 'unknown'"
                  :title="'#' + n + ' · ' + label(samples[n - 1]?.blind?.[q] || 'unknown')"
                  :aria-label="'#' + n + ' · ' + label(samples[n - 1]?.blind?.[q] || 'unknown')"
                >
                  {{
                    samples[n - 1]?.blind?.[q] === 'pass'
                      ? '✓'
                      : samples[n - 1]?.blind?.[q] === 'miss'
                        ? '×'
                        : '–'
                  }}
                </span>
              </div>
            </div>
          </div>
        </template>
        <template v-else-if="signal.dimension === 'echo'">
          <div class="echo">
            <code>{{ report.model }}</code>
            <span>{{ label('modelShare') }} {{ echoSummary.hits }} / {{ echoSummary.total }}</span>
            <strong>{{ echoSummary.percent }}%</strong>
          </div>
          <div v-if="echoSummary.others.length || echoSummary.missing" class="sub other-echoes">
            <span v-for="other in echoSummary.others" :key="other.name">{{ other.name }} × {{ other.count }}</span>
            <span v-if="echoSummary.missing">{{ label('missingEcho') }} × {{ echoSummary.missing }}</span>
          </div>
        </template>
        <template v-else-if="signal.dimension === 'feature'">
          <div class="sub">
            {{ protocols.join(' / ') || '—' }} · {{ label('format') }}
            {{ samples.filter((s) => s.format).length }} / 3
          </div>
          <div class="response-lines">
            <div v-for="(sample, n) in samples" :key="n" class="line">
              <small>#{{ n + 1 }}</small>
              <span :class="{ notice: sample.reason }"
                >{{ responseLabel(sample) }}
                <template v-if="sample.http"> · HTTP {{ sample.http }}</template>
              </span>
              <small v-if="sample.duration_ms != null">{{ (sample.duration_ms / 1000).toFixed(1) }}s</small>
            </div>
          </div>
        </template>
      </template>
    </div>
  </div>
  <small v-if="!samples.length">{{ label('oldReport') }}</small>
</template>

<style scoped>
.summary,
.questions,
.signals {
  display: grid;
  gap: 8px;
  min-width: 0;
}
.summary {
  grid-template-columns: minmax(0, 1fr) auto auto;
  gap: 16px;
  padding: 12px;
  background: var(--soft);
  border-radius: 10px;
}
.summary strong {
  display: block;
  font-size: 14px;
  overflow-wrap: anywhere;
  font-variant-numeric: tabular-nums;
}
.signals > div {
  min-width: 0;
  padding: 12px 14px;
  border: 1px solid var(--line);
  border-left: 3px solid var(--line);
  border-radius: 10px;
  font-size: 13px;
  overflow-wrap: anywhere;
}
.signals [data-verdict='pass'] {
  border-left-color: #10b981;
}
.signals [data-verdict='miss'] {
  border-left-color: #f59e0b;
}
header,
.line,
.echo,
.questions > div > div {
  display: flex;
  align-items: center;
  gap: 8px;
}
.line {
  font-size: 12px;
  margin-top: 5px;
}
.line small:last-child,
header span {
  margin-left: auto;
}
small,
.sub,
.echo {
  font-size: 12px;
  color: var(--muted);
}
.sub,
.echo,
.questions,
.candidate {
  margin-top: 7px;
}
.identity-stats,
.other-echoes,
.echo {
  display: flex;
  flex-wrap: wrap;
  gap: 4px 12px;
  font-variant-numeric: tabular-nums;
}
.identity-stats {
  margin-top: 6px;
  font-size: 12px;
}
.identity-stats b {
  white-space: nowrap;
}
.echo code {
  margin-right: auto;
}
.echo strong {
  color: var(--blue);
  font-size: 14px;
}
code {
  font-size: 12px;
  overflow-wrap: anywhere;
}
summary {
  cursor: pointer;
}
[data-result],
.echo code {
  background: var(--wash);
  padding: 2px 8px;
  border-radius: 7px;
  font-size: 12px;
  color: var(--muted);
}
[data-result='pass'] {
  background: #11bd861c;
  color: #047d59;
}
[data-result='miss'],
.notice {
  color: #ad5705;
}
[data-result='miss'] {
  background: #f2972117;
}
.dark [data-result='pass'] {
  color: #59e1ba;
}
.dark [data-result='miss'],
.dark .notice {
  color: #ffb866;
}
.questions {
  grid-template-columns: repeat(4, minmax(0, 1fr));
  font-size: 12px;
}
.questions > div {
  padding: 8px;
  border: 1px solid var(--line);
  border-radius: 8px;
  min-width: 0;
}
.questions > div > div {
  margin-top: 5px;
  gap: 3px;
}
.questions span {
  text-align: center;
  flex: 1;
  padding: 2px 0;
  font-weight: 700;
}
.candidate {
  display: grid;
  grid-template-columns: 1fr auto;
  gap: 4px;
  font-size: 12px;
}
.match-row progress,
.candidate progress {
  grid-column: span 2;
  width: 100%;
  height: 5px;
  appearance: none;
  border: 0;
  border-radius: 999px;
  background: var(--line);
  overflow: hidden;
}
.signals progress::-webkit-progress-bar {
  background: var(--line);
}
.signals progress::-webkit-progress-value {
  background: var(--blue);
  border-radius: inherit;
}
.signals progress::-moz-progress-bar {
  background: var(--blue);
  border-radius: inherit;
}
.behavior {
  font-size: 12px;
  font-variant-numeric: tabular-nums;
  margin-top: 9px;
  padding-bottom: 8px;
  border-bottom: 1px solid var(--line);
}
.profile-stats, .match-name, .match-score {
  display: flex;
  align-items: center;
  gap: 5px;
  flex-wrap: wrap;
}
.profile-stats {
  gap: 6px 16px;
}
.pair-score {
  display: inline-flex;
  align-items: baseline;
  flex-wrap: wrap;
  gap: 4px;
}
.pair-score > span {
  color: var(--muted);
}
.run-summary {
  margin-top: 8px;
  line-height: 1.55;
}
.passed-count {
  color: #047d59;
}
.dark .passed-count {
  color: #59e1ba;
}
.profile-stats b, .match-score b {
  color: var(--blue);
  white-space: nowrap;
}
.match-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto;
  gap: 6px 10px;
  margin-top: 6px;
  padding: 8px 10px;
  border-radius: 9px;
  background: var(--wash);
  border: 1px solid var(--line);
}
.match-row.leading {
  border-color: var(--blue);
  background: var(--soft);
}
.declared {
  border-radius: 6px;
  background-color: var(--wash);
  color: var(--blue);
  padding: 1px 5px;
}
.score-details p, .enroll {
  margin-top: 7px;
  line-height: 1.65;
}
.enroll {
  color: var(--blue);
}
@media (max-width: 520px) {
  .match-row {
    grid-template-columns: minmax(0, 1fr);
  }
  .match-row progress {
    grid-column: 1;
  }
}
@media (max-width: 1100px) {
  .questions {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
}
@media (max-width: 520px) {
  .summary {
    grid-template-columns: 1fr 1fr;
    gap: 6px;
  }
  .summary > div:first-child {
    grid-column: span 2;
  }
  .signals > div {
    padding: 10px;
  }
}
@media (min-width: 970px) {
  .signals {
    grid-template-columns: repeat(2, minmax(0, 1fr));
  }
  .signals > div {
    grid-column: 1 / -1;
    padding: 9px 12px;
  }
  .signals:not(:has(.candidate, .identity-stats, .behavior)) > div:nth-child(-n + 2) {
    grid-column: span 1;
  }
  .response-lines {
    display: flex;
    flex-wrap: wrap;
    gap: 4px 16px;
  }
  .summary {
    padding: 9px 12px;
  }
}
</style>
