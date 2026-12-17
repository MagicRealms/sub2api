import { describe, expect, it, vi } from 'vitest'
import { apiClient } from '../client'
import { displayAmount, payoutAPI, validAmount } from '../affiliatePayout'

vi.mock('../client', () => ({ apiClient: { post: vi.fn(), get: vi.fn() } }))

describe('affiliate payout', () => {
  it('preserves the ledger scale and disallows rounded input', () => {
    expect(displayAmount('10.00000000')).toBe('$10')
    expect(displayAmount('1.00000001')).toBe('$1.00000001')
    expect(displayAmount('1.24000000')).toBe('$1.24')
    for (const bad of ['0', '0.00000000', '1e2', '0.000000001', '-1', '00.1', '1.']) expect(validAmount(bad)).toBe(false)
    expect(validAmount('0.00000001')).toBe(true)
  })
  it('uploads multipart data without assigning a user ID and reuses the operation key', async () => {
    const code = new File(['test'], 'code.png', { type: 'image/png' })
    await payoutAPI.submit('1.00000001', 'wechat', code, 'test-key')
    const [url, form, config] = vi.mocked(apiClient.post).mock.calls[0]
    expect(url).toBe('/user/aff/payouts')
    expect(form).toBeInstanceOf(FormData)
    expect((form as FormData).get('amount')).toBe('1.00000001')
    expect((form as FormData).get('user_id')).toBeNull()
    expect((form as FormData).get('code')).toBe(code)
    expect(config?.headers?.['Idempotency-Key']).toBe('test-key')
  })
})
