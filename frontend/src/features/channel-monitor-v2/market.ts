import type { MonitorGroupCard, MonitorGroupCardsResponse } from '@/api/channelMonitorV2'
import { modelBrand } from '@/utils/modelBrand'
import { modelKind } from '@/components/modelPlaza/modelCards'

export const brands: Record<string, string> = {
  openai: 'OpenAI',
  claude: 'Anthropic',
  gemini: 'Google',
  deepseek: 'DeepSeek',
  zhipu: 'Zhipu',
  xai: 'xAI',
  moonshot: 'Moonshot',
  qwen: 'Alibaba',
  mistral: 'Mistral',
  meta: 'Meta',
  cohere: 'Cohere',
  doubao: 'Doubao',
  minimax: 'MiniMax'
}

// The monitor can contain rollup sentinels or unmapped upstream identifiers.
export function visibleModel(name: string) {
  return !!name && !['unknown', '__other__', 'other', '未识别模型'].includes(name.trim().toLowerCase()) && !!modelBrand(name)
}

export function modelInfo(name: string) {
  return { name, brand: modelBrand(name) || 'other', kind: modelKind({ name, pricing: null }) }
}

export type MarketRow = MonitorGroupCard & { group_id: number; model: string; kind: ReturnType<typeof modelKind> }
export type MarketSort = 'success' | 'ttft' | 'cache' | 'name'

export function marketRows(data: MonitorGroupCardsResponse): MarketRow[] {
  const rows = new Map<string, MarketRow>()
  for (const card of data.model_items || []) {
    if (!card.group_id || !card.model) continue
    rows.set(card.group_id + '/' + card.model, {
      ...card,
      group_id: card.group_id,
      model: card.model,
      kind: modelKind({ name: card.model, pricing: null })
    })
  }
  // Probes are scoped to a specific model. They cannot fill in another model's
  // gaps or supply its first-token and cache measurements.
  for (const group of data.items) {
    if (!group.group_id) continue
    const probes = data.probe_history_by_group?.[group.group_id] || group.probe_history || []
    for (const probe of probes) {
      if (!probe.model) continue
      const key = group.group_id + '/' + probe.model
      const row = rows.get(key)
      if (row) row.probe_history = [...(row.probe_history || []), probe]
      else
        rows.set(key, {
          group_id: group.group_id,
          group_name: group.group_name,
          platform: group.platform,
          model: probe.model,
          kind: modelKind({ name: probe.model, pricing: null }),
          buckets: [],
          probe_history: [probe],
          has_traffic: false,
          has_cache_samples: false,
          metrics: emptyMetric(),
          health: emptyHealth(),
          group_success_rate: null
        })
    }
  }
  return [...rows.values()]
}

export function emptyMetric() {
  const latency = { sample_count: 0, p50_ms: null, p95_ms: null, avg_ms: null }
  return {
    success_requests: 0,
    error_requests: 0,
    request_count: 0,
    token_count: 0,
    rpm: 0,
    tpm: 0,
    error_rate: 0,
    cache_rate: 0,
    cache_rate_numerator: 0,
    cache_rate_denominator: 0,
    ttft: { ...latency },
    duration: { ...latency }
  }
}

export function emptyHealth() {
  return {
    overall: 'unknown',
    error_rate: 'unknown',
    ttft: 'unknown',
    cache: 'unknown',
    minimum_sample: 0
  } as const
}

export function sortRows(rows: MarketRow[], sort: MarketSort) {
  const name = (a: MarketRow, b: MarketRow) => a.model.localeCompare(b.model) || a.group_id - b.group_id
  const healthRank = (row: MarketRow) => {
    if (!row.has_traffic && row.health.overall === 'unknown') return 3
    switch (row.health.overall) {
      case 'healthy':
        return 0
      case 'warning':
        return 1
      case 'critical':
        return 2
      default:
        return 3
    }
  }
  const value = (row: MarketRow) => {
    if (!row.has_traffic) return -Infinity
    if (sort === 'ttft') return -(row.metrics.ttft.p50_ms ?? Infinity)
    if (sort === 'cache') return row.has_cache_samples ? row.metrics.cache_rate : -Infinity
    return row.metrics.success_rate ?? -Infinity
  }
  return [...rows].sort((a, b) => {
    if (sort === 'name') return name(a, b)
    const health = healthRank(a) - healthRank(b)
    if (health) return health
    const order = value(b) - value(a)
    return order || Number(!!a.health.sample_limited) - Number(!!b.health.sample_limited) || name(a, b)
  })
}
