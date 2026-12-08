import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'

import AffiliateView from '../AffiliateView.vue'

const { copyToClipboard, getAffiliateDetail, transferAffiliateQuota } = vi.hoisted(() => ({
  copyToClipboard: vi.fn(),
  getAffiliateDetail: vi.fn(),
  transferAffiliateQuota: vi.fn(),
}))

vi.mock('@/api/user', () => ({
  default: {
    getAffiliateDetail,
    transferAffiliateQuota,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError: vi.fn(),
    showSuccess: vi.fn(),
  }),
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => ({
    refreshUser: vi.fn(),
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({ copyToClipboard }),
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key,
    }),
  }
})

describe('AffiliateView', () => {
  const affiliateCode = 'affiliate-code-that-is-long-enough-to-overflow-a-mobile-viewport'

  beforeEach(() => {
    vi.clearAllMocks()
    copyToClipboard.mockResolvedValue(true)
    getAffiliateDetail.mockResolvedValue({
      user_id: 1,
      aff_code: affiliateCode,
      inviter_id: null,
      aff_count: 0,
      aff_quota: 0,
      aff_frozen_quota: 0,
      aff_history_quota: 0,
      transfer_frozen: false,
      effective_rebate_rate_percent: 10,
      invitees: [],
    })
  })

  it('stacks long values and copy controls on mobile while retaining desktop rows', async () => {
    const wrapper = mount(AffiliateView, {
      global: {
        stubs: {
          AppLayout: { template: '<main><slot /></main>' },
          Icon: true,
        },
      },
    })

    await flushPromises()

    const values = wrapper.findAll('code')
    expect(values).toHaveLength(2)
    for (const value of values) {
      expect(value.classes()).toEqual(expect.arrayContaining([
        'min-w-0',
        'break-all',
        'sm:flex-1',
        'sm:truncate',
      ]))
      expect(Array.from(value.element.parentElement?.classList ?? [])).toEqual(expect.arrayContaining([
        'flex-col',
        'items-stretch',
        'sm:flex-row',
        'sm:items-center',
      ]))
    }

    const copyButtons = wrapper.findAll('button').filter((button) =>
      ['affiliate.copyCode', 'affiliate.copyLink'].includes(button.text()),
    )
    expect(copyButtons).toHaveLength(2)
    for (const button of copyButtons) {
      expect(button.classes()).toEqual(expect.arrayContaining([
        'w-full',
        'sm:w-auto',
        'sm:shrink-0',
      ]))
    }

    await copyButtons[0].trigger('click')
    await copyButtons[1].trigger('click')
    await flushPromises()

    expect(copyToClipboard).toHaveBeenNthCalledWith(1, affiliateCode, 'affiliate.codeCopied')
    expect(copyToClipboard).toHaveBeenNthCalledWith(
      2,
      `${window.location.origin}/register?aff=${encodeURIComponent(affiliateCode)}`,
      'affiliate.linkCopied',
    )
  })

  it('keeps accrued quota visible and blocks transfer when frozen', async () => {
    getAffiliateDetail.mockResolvedValueOnce({
      user_id: 1,
      aff_code: affiliateCode,
      aff_count: 0,
      aff_quota: 20,
      aff_frozen_quota: 0,
      aff_history_quota: 20,
      transfer_frozen: true,
      effective_rebate_rate_percent: 20,
      invitees: [],
    })
    const wrapper = mount(AffiliateView, {
      global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } },
    })
    await flushPromises()
    expect(wrapper.text()).toContain('20.00')
    expect(wrapper.get('[role="status"]').text()).toBe('affiliate.transfer.frozen')
    const transferButton = wrapper.findAll('button').find((button) => button.text() === 'affiliate.transfer.button')!
    expect(transferButton.attributes('disabled')).toBeDefined()
    await transferButton.trigger('click')
    expect(transferAffiliateQuota).not.toHaveBeenCalled()
    wrapper.unmount()
  })

  it('shows frozen rebates separately and places history beneath the available quota', async () => {
    getAffiliateDetail.mockResolvedValueOnce({
      user_id: 1,
      aff_code: affiliateCode,
      aff_count: 2,
      aff_quota: 25,
      aff_frozen_quota: 12,
      aff_history_quota: 37,
      transfer_frozen: true,
      consumption_unlock: true,
      qualified_principal: 500,
      effective_rebate_rate_percent: 6,
      invitees: [],
    })
    const wrapper = mount(AffiliateView, {
      global: { stubs: { AppLayout: { template: '<main><slot /></main>' }, Icon: true } },
    })
    await flushPromises()
    const cards = wrapper.findAll('.grid .card')
    const available = cards.find((card) => card.text().includes('affiliate.stats.availableQuota'))!
    const frozen = cards.find((card) => card.text().includes('affiliate.stats.frozenQuotaHint'))!
    expect(available.text()).toMatch(/25\.00.*affiliate\.stats\.totalQuota.*37\.00/)
    expect(available.get('.text-xs').text()).toContain('affiliate.stats.totalQuota')
    expect(frozen.text()).toContain('12.00')
    expect(frozen.text()).not.toContain('affiliate.stats.totalQuota')
    wrapper.unmount()
  })
})
