import { apiClient } from './client'
import type { PaginatedResponse } from '@/types'

export type PayoutStatus = 'pending' | 'approved' | 'paid' | 'rejected'
export type PayoutMethod = 'alipay' | 'wechat'
export type PayoutDecision = 'approve' | 'paid' | 'reject'

export interface PayoutCounts {
  pending: number
  awaiting_me: number
}

export interface Payout {
  id: number
  user_id: number
  email?: string
  amount: string
  method: PayoutMethod
  status: PayoutStatus
  created_at: string
  rejection_reason?: string
  reviewer_id?: number
  payment_reference?: string
}

export function validAmount(value: string) {
  return /^(0|[1-9]\d{0,11})(\.\d{1,8})?$/.test(value) && /[1-9]/.test(value)
}

export function payoutKey() {
  return 'affiliate-' + (globalThis.crypto?.randomUUID?.() ?? Date.now() + '-' + Math.random().toString(36).slice(2))
}

export function displayAmount(value: string) {
  return '$' + value.replace(/(\.\d*?[1-9])0+$|\.0+$/, '$1')
}

export function payoutError(err: unknown) {
  const reason = (err as { reason?: string })?.reason
  const known = ['PAYOUT_CODE_INVALID', 'PAYOUT_INVALID', 'PAYOUT_OPEN', 'PAYOUT_STATE',
    'PAYOUT_UNAVAILABLE', 'PAYOUT_REFERENCE', 'PAYOUT_NOT_FOUND', 'AFFILIATE_QUOTA_INSUFFICIENT', 'IDEMPOTENCY_KEY_CONFLICT']
  return 'affiliate.payout.' + (reason && known.includes(reason) ? reason : 'failed')
}

const path = '/user/aff/payouts'
const admin = '/admin/affiliates/payouts'
export const payoutAPI = {
  async counts(signal: AbortSignal) {
    const { data } = await apiClient.get<PayoutCounts>(admin + '/counts', { signal })
    return data
  },
  async list(page: number, adminStatus?: PayoutStatus | '') {
    const { data } = await apiClient.get<PaginatedResponse<Payout>>(adminStatus === undefined ? path : admin, {
      params: { page, page_size: 8, status: adminStatus || undefined }
    })
    return data
  },
  async submit(amount: string, method: PayoutMethod, file: File, key: string) {
    const form = new FormData()
    form.append('amount', amount)
    form.append('method', method)
    form.append('code', file)
    await apiClient.post(path, form, {
      headers: { 'Content-Type': 'multipart/form-data', 'Idempotency-Key': key }
    })
  },
  async code(id: number) {
    const { data } = await apiClient.get<Blob>(admin + '/' + id + '/code', { responseType: 'blob' })
    if (!['image/png', 'image/jpeg'].includes(data.type)) throw new Error('Invalid image')
    return data
  },
  async review(id: number, decision: PayoutDecision, note: string) {
    await apiClient.post(admin + '/' + id + '/review', { decision, note })
  },
  async adjust(id: number, delta: string, reason: string, key: string) {
    await apiClient.post('/admin/affiliates/users/' + id + '/adjust', { delta, reason }, {
      headers: { 'Idempotency-Key': key }
    })
  }
}
