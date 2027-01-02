import type { Group } from '@/types'

export type Cycle = 'rolling' | 'month'
export type CatalogGroup = Pick<Group, 'id' | 'name' | 'rate_multiplier' | 'status' | 'subscription_type' | 'is_exclusive'>
export type Offer = { group_id: number; discounts: number[]; floor: number }
export type Rules = {
  enabled_cycles?: Cycle[]
  cycle: Cycle
  cooldown_months: number
  budget: number
  levels: { name: string; points: number; concurrency: number }[]
  groups: Offer[]
}
export type Target = 'preview' | 'live'
export type Publication = { revision: number; published_at: string; rules: Rules }
export type Draft = { version: number; revision?: number; updated_at?: string; rules: Rules | null } & Partial<Record<Target, Publication>>
export type MemberPeriod = { cycle: Cycle; tier: number; days: { date: string; amount: string }[] }
export type MemberView = Pick<Rules, 'levels'> & MemberPeriod & {
  revision: number
  alternate?: MemberPeriod
  cooldown_months?: number
  choice_version?: number
  next_switch_at?: string
  groups: { id: number; name: string; base: number; rates: number[] }[]
}
export type Membership = { today?: string; live?: MemberView; preview?: MemberView }
export type Report = {
  as_of: string
  rows: { cycle: Cycle; group_id: number; level: number; users: number; beneficiaries: number; cost: number; savings: number }[]
}
export type Deposit = { date: string; amount: number; bonus: number }
export const cycles: Cycle[] = ['rolling', 'month']

export function eligible(group: CatalogGroup) {
  return group.status === 'active' && group.subscription_type === 'standard' && !group.is_exclusive
}

export function preset(catalog: CatalogGroup[]): Rules {
  const groups: Offer[] = []
  for (const name of ['GPT-Plus', 'GPT-Pro', 'DeepSeek-企业满血']) {
    const match = catalog.find(g => eligible(g) && g.name.trim().toLowerCase() === name.toLowerCase())
    if (match) groups.push({ group_id: match.id, floor: 0.01, discounts: name === 'GPT-Pro' ? [2, 3, 4, 5, 6] : [1, 2, 3, 4, 5] })
  }
  return {
    cycle: 'rolling', enabled_cycles: [...cycles], cooldown_months: 3, budget: 15,
    levels: [20, 50, 100, 300, 500].map((points, i) => ({
      name: 'VIP' + (i + 1), points, concurrency: [22, 24, 28, 32, 40][i]
    })),
    groups
  }
}

const integer = (n: number, min: number, max: number) => Number.isInteger(n) && n >= min && n <= max
const decimal = (n: number, max: number) => Number.isFinite(n) && n >= 0 && n <= max && Math.abs(n * 1e4 - Math.round(n * 1e4)) < 1e-6

export function enabledPeriods(r: Rules) {
  return cycles.filter(c => (r.enabled_cycles ?? cycles).includes(c))
}

export function validate(r: Rules) {
  const enabled = enabledPeriods(r)
  if (!enabled.includes(r.cycle) || (r.enabled_cycles && enabled.length !== r.enabled_cycles.length)) return 'settings'
  if (!cycles.includes(r.cycle) || !integer(r.cooldown_months, 0, 12) || !decimal(r.budget, 1e9)) return 'settings'
  if (r.levels.length !== 5 || r.levels.some((v, i, a) => !v.name.trim() || Array.from(v.name).length > 16 ||
    !integer(v.points, (a[i - 1]?.points ?? 0) + 1, 1e8) || !integer(v.concurrency, a[i - 1]?.concurrency ?? 1, 10000))) return 'levels'
  if (r.groups.length > 100 || new Set(r.groups.map(v => v.group_id)).size !== r.groups.length ||
    r.groups.some(g => !Number.isSafeInteger(g.group_id) || g.group_id < 1 || !decimal(g.floor, 1e4) || g.discounts.length !== 5 ||
      g.discounts.some((v, i, a) => !decimal(v, 100) || v < a[i - 1]))) return 'offers'
  return null
}

// Convert a Beijing date to a UTC day index. Calendar math must not depend on browser timezone or DST.
export function beijingDate(now = Date.now()) {
  return new Date(now + 8 * 3600000).toISOString().slice(0, 10)
}
export function addDays(date: string, days: number) {
  const t = Date.parse(date + 'T00:00:00Z') + days * 86400000
  return Number.isFinite(t) ? new Date(t).toISOString().slice(0, 10) : ''
}
export function lastDay(date: string, cycle: Cycle) {
  if (cycle === 'rolling') return addDays(date, 29)
  const d = new Date(date + 'T00:00:00Z')
  d.setUTCMonth(d.getUTCMonth() + 1, 0)
  return Number.isFinite(d.getTime()) ? d.toISOString().slice(0, 10) : ''
}

export function example(today: string): Deposit[] {
  return [{ date: addDays(today, -26), amount: 45, bonus: 0 }, { date: today, amount: 91, bonus: 2 }]
}
export function levelFor(r: Pick<Rules, 'levels'>, score: number) {
  return r.levels.filter(l => score >= l.points).length
}
export function balance(deposits: Deposit[], cycle: Cycle, today: string) {
  const valid = deposits.map(d => ({ ...d, end: lastDay(d.date, cycle) }))
    .filter(d => d.date && d.date <= today && d.end >= today && d.amount > 0).sort((a,b) => a.end.localeCompare(b.end))
  const end = valid[0]?.end
  const sum = (items: Deposit[]) => +items.reduce((n, d) => n + Number(d.amount), 0).toFixed(8)
  return { score: sum(valid), end, remaining: sum(valid.filter(d => d.end !== end)) }
}
export function quote(base: number, offer: Offer, tier: number, amount = 1, exclusive?: number) {
  const normal = exclusive ?? base
  const rate = tier && exclusive == null ? Math.min(base, Math.max(offer.floor, base * (1 - offer.discounts[tier - 1] / 100))) : normal
  return { normal, rate, cost: amount * rate, saved: amount * (normal - rate) }
}
export const multiplier = (v: number) => +v.toFixed(8) + '×'
export const usd = (v: number) => '$' + v.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 6 })

const rateLabel = new Intl.NumberFormat('en-US', { minimumFractionDigits: 3, maximumFractionDigits: 8, useGrouping: false })
export const memberMultiplier = (rate: number) => rateLabel.format(rate) + '×'
export function periodBalance(period: MemberPeriod, today: string) {
  return balance(period.days.map(day => ({ date: day.date, amount: Number(day.amount), bonus: 0 })), period.cycle, today)
}
