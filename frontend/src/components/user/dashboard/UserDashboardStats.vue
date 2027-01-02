<template>
  <div class="sw-dashboard-stats space-y-3">
    <div class="sw-metric-grid" :class="{ 'sw-simple-metrics': isSimple }">
      <MetricCard v-if="!isSimple" :label="t('dashboard.balance')" :value="`$${formatBalance(balance)}`" :detail="t('common.available')" icon="wallet" tone="mint" />
      <MetricCard :label="t('dashboard.todayRequests')" :value="number(stats.today_requests)" icon="pulse" tone="sky">
        {{ t('common.total') }} <b>{{ number(stats.total_requests) }}</b>
      </MetricCard>
      <MetricCard :label="t('dashboard.todayTokens')" :value="tokens(stats.today_tokens)" icon="models" tone="violet">
        {{ t('dashboard.totalTokens') }} <b>{{ tokens(stats.total_tokens) }}</b>
      </MetricCard>
      <MetricCard :label="t('dashboard.todayCost')" :value="`$${cost(stats.today_actual_cost)}`" icon="wallet" tone="sun">
        <template v-if="savings" #value>
          <span class="today-cost">
            ${{ cost(stats.today_actual_cost) }}
            <span class="membership-saved" data-testid="membership-saved">
              {{ tr('会员已省', 'Member savings') }} {{ savings }}
            </span>
          </span>
        </template>
        {{ t('common.total') }} <b>${{ cost(stats.total_actual_cost) }}</b>
      </MetricCard>
    </div>
    <div class="sw-secondary-metrics">
      <div><span>{{ t('dashboard.apiKeys') }}</span><b>{{ stats.active_api_keys }} / {{ stats.total_api_keys }}</b></div>
      <div><span>{{ t('dashboard.cacheToday') }}</span><b data-test="dashboard-today-cache">{{ tokens(todayCache.tokens) }}</b></div>
      <div :title="t('usage.cacheHitRateBasis')"><span>{{ t('usage.cacheHitRate') }}</span><b data-test="dashboard-cache-hit-rate">{{ todayCache.hitRate.toFixed(1) }}%</b></div>
      <div :title="t('usage.unitCostPerMillion')"><span>{{ t('usage.unitCost') }}</span><b data-test="dashboard-unit-cost">${{ todayCache.unitCost.toFixed(2) }}/M</b></div>
      <div><span>{{ t('dashboard.avgResponse') }}</span><b>{{ duration(stats.average_duration_ms) }}</b></div>
      <div><span>RPM</span><b>{{ Number(stats.rpm || 0).toFixed(1) }}</b></div>
      <div><span>TPM</span><b>{{ number(Math.round(stats.tpm || 0)) }}</b></div>
    </div>
  </div>
</template>
<script setup lang="ts">
import { useCopy } from '@/features/membership/useCopy'
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import MetricCard from '@/components/workspace/MetricCard.vue'
import type { UserDashboardStats } from '@/api/usage'
import type { PlatformQuotaItem } from '@/types'
import { cacheHitPercent, costPerMillionTokens, formatTokenMillions as tokens } from '@/utils/workspace'
const props = defineProps<{ stats: UserDashboardStats; balance: number; isSimple: boolean; membershipActive?: boolean; platformQuotas?: PlatformQuotaItem[] | null }>()
const { t } = useI18n()
const { tr } = useCopy()
const savings = computed(() => {
  const amount = props.stats.today_membership_saved
  if (props.isSimple || !props.membershipActive || amount == null || !Number.isFinite(amount) || amount < 0) return ''
  return amount > 0 && amount < 0.01 ? '<$0.01' : '$' + amount.toFixed(2)
})
const todayCache = computed(() => {
  const stats = props.stats
  const reads = Number(stats.today_cache_read_tokens || 0)
  const cacheTokens = reads + Number(stats.today_cache_creation_tokens || 0)
  return {
    tokens: cacheTokens,
    hitRate: cacheHitPercent(reads, Number(stats.today_input_tokens || 0) + cacheTokens),
    unitCost: costPerMillionTokens(Number(stats.today_actual_cost || 0), Number(stats.today_tokens || 0)),
  }
})
const number = (value: number) => Number(value || 0).toLocaleString()
const cost = (value: number) => Number(value || 0).toFixed(2)
const formatBalance = (value: number) => Number(value || 0).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const duration = (value: number) => value >= 1000 ? `${(value / 1000).toFixed(1)} s` : `${Math.round(value || 0)} ms`
</script>
<style scoped>
.today-cost { display: flex; align-items: center; flex-wrap: wrap; gap: 5px 10px; }
.membership-saved { display: inline-block; padding: 3px 7px; border-radius: 7px; font-size: 11px; font-weight: 600; letter-spacing: 0; background: #10b98114; color: #08775a; }
.dark .membership-saved { color: #64e9c1; }
</style>
