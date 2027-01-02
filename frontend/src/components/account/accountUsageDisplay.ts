import type { AccountListItem, WindowStats } from '@/types'

const dollars = (places: number) => new Intl.NumberFormat('en-US', {
  style: 'currency', currency: 'USD', maximumFractionDigits: places
})
const standard = dollars(2)
const small = dollars(6)
const precise = dollars(10)

export function usageAmount(value: number | null | undefined, full = false): string {
  if (value == null || !Number.isFinite(value)) return '—'
  const abs = Math.abs(value)
  if (full) return precise.format(value)
  if (abs > 0 && abs < 0.000001) return value > 0 ? '<$0.000001' : '>-$0.000001'
  return (abs > 0 && abs < 0.1 ? small : standard).format(value)
}

// Only total the rows on screen. A partially returned batch is not a page total.
export function pageUsage(rows: Pick<AccountListItem, 'id'>[], stats: Record<string, WindowStats>) {
  if (!rows.length) return null
  let requests = 0
  let tokens = 0
  let cost = 0
  let userCost: number | null = 0
  for (const { id } of rows) {
    const entry = stats[id]
    if (!entry) return null
    requests += entry.requests
    tokens += entry.tokens
    cost += entry.cost
    userCost = userCost == null || entry.user_cost == null ? null : userCost + entry.user_cost
  }
  return { requests, tokens, cost, userCost }
}
