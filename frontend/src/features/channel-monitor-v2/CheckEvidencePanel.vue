<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { CheckReport, CheckSample } from '@/api/modelChecks'

const props = defineProps<{ report: CheckReport; admin: boolean }>()
const { t } = useI18n()
const label = (key: string) => t('channelMonitorV2.checks.' + key)
function responseLabel(sample: CheckSample) {
  if (sample.reason) return label(sample.reason)
  if (!sample.valid) return label('unknown')
  return label(sample.format ? 'valid' : 'normalized')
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
const passCount = computed(() => props.report.evidence?.filter((row) => row.verdict === 'pass').length ?? 0)
const correct = computed(() =>
  samples.value.reduce((count, s) => count + (s.blind?.filter((v) => v === 'pass').length ?? 0), 0)
)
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
      <small>{{ label('consistent') }}</small
      ><strong>{{ passCount }} / 5</strong>
    </div>
  </div>
  <div v-if="report.reason" class="notice">{{ label(report.reason) }}</div>
  <div class="signals">
    <div v-for="(signal, i) in report.evidence" :key="signal.dimension" :data-verdict="signal.verdict">
      <header>
        <small>{{ String(i + 1).padStart(2, '0') }}</small>
        <b>{{ label(signal.dimension) }}</b>
        <span :data-result="signal.verdict">{{
          label(signal.dimension === 'identity' && signal.verdict === 'unknown' ? 'unverified' : signal.verdict)
        }}</span>
      </header>
      <template v-if="samples.length">
        <template v-if="signal.dimension === 'identity'">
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
            <div v-if="report.identity.reason" class="sub">{{ label(report.identity.reason) }}</div>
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
          <div class="sub">{{ label('passed') }} {{ correct }} / 12</div>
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
.candidate progress {
  grid-column: span 2;
  width: 100%;
  height: 6px;
  accent-color: var(--blue);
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
  .signals:not(:has(.candidate, .identity-stats)) > div:nth-child(-n + 2) {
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
