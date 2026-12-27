import { apiClient } from './client'

export type CheckKind = 'fingerprint' | 'svg'
export interface CheckTarget {
  group_id: number
  model: string
  kind: CheckKind
}
export interface CheckCharge {
  request_id: string
  input_tokens: number
  output_tokens: number
  cost: number
  state: 'settled' | 'waived' | 'unconfirmed'
  effort?: string
}
export interface CheckSample {
  preview_issue?: string
  valid: boolean
  reason?: string
  http?: number
  echo?: string
  family?: string
  protocol?: string
  format: boolean
  blind?: string[]
  duration_ms?: number
  charges?: CheckCharge[]
}
export interface BehaviorProfile {
  id: string
  model: string
  at: string
  active: boolean
  pairs: number
  total: number
}

export interface CheckReport extends CheckTarget {
  can_enroll?: boolean
  behavior?: {
    family?: string
    has_reference?: boolean
    samples: number
    pairs: number
    total: number
    unanimous: number
    status: string
    candidates?: { model: string; family: string; hits: number; stability: number }[]
  }
  id: string
  status: string
  at: string
  duration_ms: number
  evidence?: { dimension: string; verdict: string }[]
  svg?: string
  attempts?: number
  valid?: number
  samples?: CheckSample[]
  identity?: {
    native_samples: number
    native_agreement: number
    shape_agreement: number
    reason?: string
  }
  candidates?: { model: string; hits: number }[]
  reference?: string
  requested_effort?: string
  reason?: string
}
export interface CheckHistory {
  can_prioritize_output?: boolean
  pending?: CheckReport
  keys: { id: number; name: string }[]
  mine: CheckReport[]
  shared: CheckReport[]
  enabled: boolean
  cooldown: number
  reason?: string
}
export interface CheckQuote {
  id: string
  requests?: number
  effort?: string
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
  references?: { model: string; signature: string }[]
}
const checks = '/channel-monitor-v2/checks'
const settings = '/admin/channel-iq/checks'
export const modelChecks = {
  async history(target: CheckTarget, signal: AbortSignal) {
    return (await apiClient.get<CheckHistory>(checks, { params: target, signal })).data
  },
  async remove(target: CheckTarget, id: string, scope: 'mine' | 'shared') {
    await apiClient.delete(checks + '/' + encodeURIComponent(id), { params: { ...target, scope } })
  },
  async job(target: CheckTarget, id: string, signal: AbortSignal) {
    return (
      await apiClient.get<CheckReport>(checks, { params: { ...target, job_id: id }, signal, timeout: 12000 })
    ).data
  },
  async quote(target: CheckTarget, key: number) {
    return (await apiClient.post<CheckQuote>(checks + '/quote', { ...target, key_id: key })).data
  },
  async run(target: CheckTarget, key: number, quote: string) {
    const data = { ...target, key_id: key, quote_id: quote, confirm: true }
    return (await apiClient.post<CheckReport>(checks + '/run', data, { timeout: 30000 })).data
  },
  async settings() {
    return (await apiClient.get<{ settings: CheckSettings; defaults: CheckSettings; profiles?: BehaviorProfile[] }>(settings)).data
  },
  async enroll(report: CheckReport) {
    const { model, group_id, kind, id } = report
    await apiClient.post(settings + '/profiles', { model, group_id, kind, job_id: id, confirm: true })
  },
  async removeProfile(id: string) {
    await apiClient.delete(settings + '/profiles/' + encodeURIComponent(id))
  },
  async save(data: CheckSettings) {
    return (await apiClient.put<CheckSettings>(settings, data)).data
  }
}
