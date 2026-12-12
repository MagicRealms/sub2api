import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import dashboard from '@/i18n/locales/zh/dashboard'
import common from '@/i18n/locales/zh/common'
import AffiliateView from '../AffiliateView.vue'
import { money } from '../affiliate/format'

const { copyToClipboard, getAffiliateDetail, getAffiliateHistory, transferAffiliateQuota, refreshUser, renderQR } = vi.hoisted(() => ({
  copyToClipboard: vi.fn(), getAffiliateDetail: vi.fn(), getAffiliateHistory: vi.fn(),
  transferAffiliateQuota: vi.fn(), refreshUser: vi.fn(), renderQR: vi.fn(),
}))
vi.mock('@/api/user', () => ({ default: { getAffiliateDetail, getAffiliateHistory, transferAffiliateQuota } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError: vi.fn(), showSuccess: vi.fn() }) }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ refreshUser }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard }) }))
vi.mock('qrcode', () => ({ default: { toDataURL: renderQR } }))

const code = 'VERY_LONG_CUSTOM-CODE_1234567890'
const detail = {
  aff_code: code, aff_count: 1, aff_quota: 25, aff_frozen_quota: 12, aff_history_quota: 37,
  effective_rebate_rate_percent: 5, qualified_principal: 60, base_rate: 5, consumption_unlock: true,
  unlock_percent: 60, tiers: [{ principal: 100, rate: 6 }], next_tier: { principal: 100, rate: 6 },
}
const record = {
  source: 'balance_redeem', friend: 'm***@e***.com', principal: 100, rate: 5, amount: 5,
  created_at: '2026-12-10T00:00:00Z', status: 'pending', unlock_percent: 75, progress: 40,
}
const history = { records: [record], invitees: [], has_more: false }
async function render() {
  const wrapper = mount(AffiliateView, {
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh', messages: { zh: { ...dashboard, ...common } } })],
      stubs: {
        AppLayout: { template: '<main><slot /></main>' }, Icon: true,
        BaseDialog: { props: ['show'], template: '<div v-if="show" role="dialog"><slot /></div>' },
      },
    },
  })
  await flushPromises()
  return wrapper
}

describe('AffiliateView', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    getAffiliateDetail.mockResolvedValue(detail)
    getAffiliateHistory.mockResolvedValue(history)
    refreshUser.mockResolvedValue(undefined)
    copyToClipboard.mockResolvedValue(true)
    renderQR.mockResolvedValue('data:image/png;base64,example')
  })

  it('copies the complete code and shares the same short link via clipboard and QR', async () => {
    const wrapper = await render()
    const url = window.location.origin + '/i/' + code
    expect(wrapper.text()).not.toContain(url)
    expect(wrapper.get('code').classes()).toContain('break-all')
    await wrapper.get('[data-testid="copy-code"]').trigger('click')
    await wrapper.get('[data-testid="copy-link"]').trigger('click')
    expect(copyToClipboard).toHaveBeenNthCalledWith(1, code, '邀请码已复制')
    expect(copyToClipboard).toHaveBeenNthCalledWith(2, url, '邀请链接已复制')
    await wrapper.get('[data-testid="show-qr"]').trigger('click')
    await flushPromises()
    expect(renderQR).toHaveBeenCalledWith(url, expect.any(Object))
    expect(wrapper.get('img').attributes('src')).toMatch(/^data:image/)
  })

  it('distinguishes paused transfers from pending rebates and retains history under unlocked funds', async () => {
    getAffiliateDetail.mockResolvedValue({ ...detail, transfer_frozen: true })
    const wrapper = await render()
    expect(wrapper.get('[data-testid="available"]').text()).toMatch(/已解锁.*25\.00.*累计返利.*37\.00/)
    expect(wrapper.get('[data-testid="pending"]').text()).toMatch(/待解锁.*12\.00.*60%/)
    expect(wrapper.get('[role="status"]').text()).toContain('暂时无法转入')
    expect(wrapper.find('[data-testid="transfer"]').exists()).toBe(false)
    expect(transferAffiliateQuota).not.toHaveBeenCalled()
  })

  it('uses the requested column order, original threshold and net refund amounts', async () => {
    getAffiliateHistory.mockResolvedValue({ ...history, records: [
      { ...record, principal: 50, amount: 2.5, original_principal: 100, original_amount: 5, refunded_at: record.created_at },
      { ...record, source: 'legacy', principal: null, rate: null, amount: 0.00003 },
    ] })
    const wrapper = await render()
    expect(wrapper.findAll('th').map(cell => cell.text())).toEqual(['来源', '充值额度', '返利比例', '返利金额', '当前状态'])
    const cells = wrapper.findAll('tbody')[0].findAll('td').map(cell => cell.text())
    expect(cells[0]).toContain('余额兑换')
    expect(cells.slice(1, 4)).toEqual(['$50.00', '5%', '$2.50'])
    expect(cells[4]).toContain('部分退款')
    expect(wrapper.findAll('tbody')[1].text()).toContain('——$0.00003')
    await wrapper.get('tbody button').trigger('click')
    expect(wrapper.get('.expanded').text()).toMatch(/75%.*解锁进度 40%.*100\.00.*5\.00/)
    expect(money(0)).toBe('$0.00')
  })

  it('uses configured progress, tiers and rule examples, including zero percent', async () => {
    const wrapper = await render()
    expect(wrapper.get('[role="progressbar"]').attributes('aria-valuenow')).toBe('60')
    expect(wrapper.text()).toContain('升至 6% 还差 $40.00')
    await wrapper.findAll('button').find(button => button.text().includes('返利规则'))!.trigger('click')
    expect(wrapper.get('details').text()).toMatch(/100\.00.*5\.00.*60\.00.*100\.00/)
    getAffiliateDetail.mockResolvedValue({ ...detail, next_tier: null, unlock_percent: 0, qualified_principal: 100, effective_rebate_rate_percent: 6 })
    const highest = await render()
    expect(highest.text()).toContain('已达到最高返利等级')
    expect(highest.text()).toContain('直接解锁')
  })

  it('keeps special rates and legacy timed holds separate from tier progression', async () => {
    getAffiliateDetail.mockResolvedValue({ ...detail, custom_rate: true, unlock_percent: null, freeze_hours: 12 })
    const wrapper = await render()
    expect(wrapper.text()).toContain('专属返利比例')
    expect(wrapper.text()).toContain('12 小时后解锁')
    expect(wrapper.find('[role="progressbar"]').exists()).toBe(false)
    expect(wrapper.text()).not.toContain('查看全部档位')
  })

  it('refreshes the wallet and ledger after a transfer, rejecting duplicate clicks', async () => {
    transferAffiliateQuota.mockResolvedValue({ transferred_quota: 25 })
    getAffiliateDetail.mockResolvedValueOnce(detail).mockResolvedValue({ ...detail, aff_quota: 0 })
    const wrapper = await render()
    const transfer = wrapper.get('[data-testid="transfer"]')
    await Promise.all([transfer.trigger('click'), transfer.trigger('click')])
    await flushPromises()
    expect(transferAffiliateQuota).toHaveBeenCalledTimes(1)
    expect(refreshUser).toHaveBeenCalledOnce()
    expect(getAffiliateHistory).toHaveBeenCalledTimes(2)
    expect(transfer.attributes('disabled')).toBeDefined()
  })

  it('ignores a delayed result after changing tabs and restarts pagination', async () => {
    let finish!: (data: typeof history) => void
    getAffiliateHistory.mockResolvedValueOnce({ ...history, has_more: true })
      .mockReturnValueOnce(new Promise(resolve => { finish = resolve }))
      .mockResolvedValueOnce({ ...history, records: [{ ...record, action: 'transfer', status: 'completed' }] })
    const wrapper = await render()
    await wrapper.findAll('button').find(button => button.text() === '下一页')!.trigger('click')
    await wrapper.findAll('nav button')[2].trigger('click')
    finish(history)
    await flushPromises()
    expect(getAffiliateHistory).toHaveBeenLastCalledWith('transfers', 1, expect.any(AbortSignal))
    expect(wrapper.get('tbody').text()).toContain('转入账户余额')
    expect(wrapper.text()).not.toContain('余额兑换')
  })
})
