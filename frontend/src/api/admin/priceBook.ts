import { apiClient } from '../client'

export type Rates = { input: number; output: number; read: number; write: number; hour: number }
export type Card = {
  model: string
  aliases: string[] | null
  currency: string
  dates: boolean
  rates: Rates
  peak: string
  factor: number
  free: boolean
}
export type Purchase = { account: number; model: string; currency: string; factor: number; rates?: Rates }
export type BookConfig = { cards: Card[]; costs: Purchase[] | null; protected: string[] }
export type BookLine = {
  account: number; account_name: string; group: number; group_name: string; model: string; upstream: string
  rates?: Rates; rate: number; issue: string; card: string; source: string; currency: string
}
export type Version = { id: number; at: string; actor: number; reason: string }
export type Summary = {
  account: number; model: string; currency: string; type: number; amount: number
  covered: number; purchase: number; count: number; known: number; issues: number
}
export type Overview = {
  current: Version & { config: BookConfig }
  lines: BookLine[]
  risks: string[]
  references: { provider: string; url: string; fetched?: string; failed?: string; rates: Record<string, Rates> }[]
  history: Version[]
  stats: Summary[]
  recent: { id: number; user: number; account: number; group: number; at: string; amount: number
    quote: { currency: string; model: string; version: number; card?: string; rate: number; source: string; peak: number; purchase?: number; issue?: string }
  }[]
}
const path = '/admin/price-book'
export const priceBook = {
  load: async () => (await apiClient.get<Overview>(path)).data,
  preview: async (models: string[], groups: number[]) =>
    (await apiClient.post<BookLine[]>(path + '/preview', { models, groups })).data,
  save: (version: number, config: BookConfig, reason: string, confirmed: boolean) =>
    apiClient.put(path, { version, config, reason, confirmed }),
  restore: (version: number, restore: number) => apiClient.put(path, { version, restore, confirmed: true }),
  sync: () => apiClient.post(path + '/sync', {}, { timeout: 35000 })
}
export function price(n: number | undefined, currency: string) {
  if (n === undefined || n === null || !Number.isFinite(n)) return '—'
  return (currency === 'CNY' ? '¥' : '$') + Number(n.toFixed(8))
}
export const sources: Record<string, string> = {
  series: '系列继承', exact: '独立价卡', group: '分组定价', channel: '渠道定价',
  catalog: '模型目录', litellm: '模型目录', media: '媒体专价', wildcard: '按请求匹配', fallback: '备用价'
}
