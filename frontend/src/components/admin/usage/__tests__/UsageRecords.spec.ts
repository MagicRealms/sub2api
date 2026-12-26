import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import type { AdminUsageLog } from '@/types'
import UsageTable from '../UsageTable.vue'
import { usageColumns, compactColumnKeys } from '../usageColumns'

vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn() }) }))
vi.mock('@/utils/ipGeoLookup', () => ({ getEntry: vi.fn(), fetchBatch: vi.fn() }))
vi.mock('vue-i18n', async original => ({
  ...await original<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } })
}))

enableAutoUnmount(afterEach)
afterEach(() => vi.unstubAllGlobals())

const row = {
  id: 11, model: 'nano-banana-3', created_at: '2026-12-20T10:40:15Z',
  request_id: 'request-11', billing_mode: 'token', request_type: 'stream',
  input_tokens: 320, output_tokens: 2718, cache_read_tokens: 152649, cache_creation_tokens: 0,
  input_cost: 0.00032, output_cost: 0.005436, cache_read_cost: 0.0152649,
  actual_cost: 0.01051045, total_cost: 0.0210209, rate_multiplier: 0.5,
  duration_ms: 46000, first_token_ms: 2640, inbound_endpoint: '/v1/responses',
  account: { id: 876, name: 'internal-account' }, account_rate_multiplier: 0.1341,
  channel_id: 6638, upstream_model: 'internal-route', upstream_request_id: 'internal-id'
} as AdminUsageLog

function render(admin = true, mobile = false) {
  vi.stubGlobal('matchMedia', vi.fn(() => ({ matches: !mobile, addEventListener: vi.fn(), removeEventListener: vi.fn() })))
  const columns = usageColumns(k => k, admin).filter(c => compactColumnKeys.has(c.key))
  return mount(UsageTable, {
    props: {
      columns, compact: true, showAccountBilling: admin, showUpstreamEndpoint: admin,
      data: [row, { ...row, id: 12, request_id: 'request-12', model: 'gpt-6.3-astra' }]
    },
    global: { stubs: { FloatingPanel: true, IpGeoCell: true } }
  })
}

describe('Usage records', () => {
  it('shows totals, scope and billing components and keeps one detail attached to its own row', async () => {
    const w = render()
    const first = w.get('tr[data-row-id="11"]')
    for (const text of ['2026/12/20', '18:40:15', '152,969 / 2,718', '152,649', '×0.50', '2.64s', '46s']) {
      expect(first.text()).toContain(text)
    }
    expect(first.find('svg.model-icon').exists()).toBe(true)
    await first.get('.record-toggle').trigger('click')
    const detail = w.get('tr.row-details')
    expect(detail.get('td').attributes('colspan')).toBe(String(w.findAll('thead th').length))
    for (const text of ['request-11', 'internal-account', '#6638', '320 ×', '$1.000000', '$0.100000', '$2.000000']) {
      expect(detail.text()).toContain(text)
    }
    await w.get('tr[data-row-id="12"] .record-toggle').trigger('click')
    expect(w.findAll('tr.row-details')).toHaveLength(1)
    expect(w.get('tr.row-details').text()).toContain('request-12')
    expect(first.get('.record-toggle').attributes('aria-expanded')).toBe('false')
    await w.setProps({ data: [row] })
    expect(w.find('.row-details').exists()).toBe(false)
  })

  it.each([false, true])('keeps upstream and account fields out of the user record on mobile=%s', async mobile => {
    const w = render(false, mobile)
    await w.get('.record-toggle').trigger('click')
    const endpoint = w.get('[data-testid="usage-record-detail"] [title*="/v1/responses"]')
    expect(endpoint.text()).toBe('responses')
    expect(w.text()).not.toMatch(/internal-|6638|0\.1341/)
    await w.get('.record-toggle').trigger('click')
    expect(w.find('[data-testid="usage-record-detail"]').exists()).toBe(false)
  })

  it('uses per-image costs for image billing and separates image tokens in token billing', async () => {
    const w = render(false)
    await w.setProps({ data: [{ ...row, billing_mode: 'image', image_count: 2, total_cost: 0.2 }] })
    await w.get('.record-toggle').trigger('click')
    expect(w.text()).toContain('$0.100000 usage.record.perImage')
    expect(w.text()).not.toContain('usage.perMillionTokens')
    await w.setProps({ data: [{ ...row, image_count: 1, image_output_tokens: 2000, image_output_cost: 0.04 }] })
    await w.get('.record-toggle').trigger('click')
    const detail = w.get('[data-testid="usage-record-detail"]').text()
    expect(detail).toContain('718 ×')
    expect(detail).toContain('2,000 ×')
    expect(detail).toContain('$20.000000')
  })
})
