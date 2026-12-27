import { apiClient } from './client'

export type CheckKind = 'fingerprint' | 'svg'
export interface CheckTarget {
  group_id: number
  model: string
  kind: CheckKind
}
export interface CheckReport extends CheckTarget {
  id: string
  status: string
  at: string
  duration_ms: number
  evidence?: { dimension: string; verdict: string }[]
  svg?: string
}
export interface CheckHistory {
  keys: { id: number; name: string }[]
  mine: CheckReport[]
  shared: CheckReport[]
  enabled: boolean
  cooldown: number
  reason?: string
}
export interface CheckQuote {
  id: string
  estimate: number
  balance: number
  input_tokens: number
  output_tokens: number
  expires_at: string
}
export interface CheckSettings {
  enabled: boolean
  fingerprint_enabled: boolean
  svg_enabled: boolean
  fingerprint_prompt: string
  svg_prompt: string
  fingerprint_tokens: number
  svg_tokens: number
  cooldown: number
  reasoning_effort?: string
}
const checks = '/channel-monitor-v2/checks'
const settings = '/admin/channel-iq/checks'
export const modelChecks = {
  async history(target: CheckTarget, signal: AbortSignal) {
    return (await apiClient.get<CheckHistory>(checks, { params: target, signal })).data
  },
  async quote(target: CheckTarget, key: number) {
    return (await apiClient.post<CheckQuote>(checks + '/quote', { ...target, key_id: key })).data
  },
  async run(target: CheckTarget, key: number, quote: string) {
    const data = { ...target, key_id: key, quote_id: quote, confirm: true }
    return (await apiClient.post<CheckReport>(checks + '/run', data, { timeout: 310000 })).data
  },
  async settings() {
    return (await apiClient.get<{ settings: CheckSettings; defaults: CheckSettings }>(settings)).data
  },
  async save(data: CheckSettings) {
    return (await apiClient.put<CheckSettings>(settings, data)).data
  }
}
