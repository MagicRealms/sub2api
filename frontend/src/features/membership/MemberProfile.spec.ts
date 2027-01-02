import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import MemberProfile from './MemberProfile.vue'
import { preset, type MemberView, type Membership } from './rules'

const { put, error } = vi.hoisted(() => ({ put: vi.fn(), error: vi.fn() }))
vi.mock('@/api/client', () => ({ apiClient: { put } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError: error }) }))

const live: MemberView = {
  cycle: 'rolling', revision: 7, choice_version: 0, cooldown_months: 3,
  tier: 2, days: [{ date: '2026-12-30', amount: '50' }],
  levels: preset([]).levels,
  groups: [{ id: 9, name: 'Sample', base: 0.2, rates: [0.19,0.18,0.17,0.16,0.15] }],
  alternate: { cycle: 'month', tier: 0, days: [] }
}
function setup(data: Membership, admin = false) {
  return mount(MemberProfile, {
    props: { membership: { today: '2027-01-03', ...data }, admin, concurrency: 10 },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh' })],
      stubs: { Icon: true, BaseDialog: { props: ['show'], template: '<div v-if="show"><slot/><slot name="footer"/></div>' } }
    }
  })
}
const open = '[data-testid="membership-rules"]'
const confirm = '[data-testid="period-confirm"]'
const current = '[data-testid="customer-period"]'

describe('member period comparison', () => {
  beforeEach(() => { vi.clearAllMocks() })
  it('simulates both periods locally and never changes a published view', async () => {
    const w = setup({ preview: live })
    expect(w.findAll('tbody .member-emblem')).toHaveLength(5)
    expect(w.findAll('.v-rate')[4].text()).toBe('0.150×')
    for (const next of ['当月', '近 30 天']) {
      await w.get(open).trigger('click')
      expect(w.get('[data-testid="period-rolling"]').text()).toContain('50 点')
      expect(w.get('[data-testid="period-month"]').text()).toContain('0 点')
      await w.get(confirm).trigger('click')
      expect(w.get(current).text()).toContain(next)
      expect(live.cycle).toBe('rolling')
    }
    expect(put).not.toHaveBeenCalled()
  })
  it('uses the default immediately and sends a single explicit change with both versions', async () => {
    const w = setup({ live })
    expect(w.get(current).text()).toContain('近 30 天')
    await w.get(open).trigger('click')
    expect(put).not.toHaveBeenCalled()
    expect(w.text()).toContain('首次切换无需等待')
    await w.get(confirm).trigger('click')
    await flushPromises()
    expect(put).toHaveBeenCalledTimes(1)
    expect(put).toHaveBeenCalledWith('/user/membership/cycle', { revision: 7, choice_version: 0, cycle: 'month' })
    expect(w.emitted('refresh')).toHaveLength(1)
  })
  it('never reports a local change on stale selection', async () => {
    put.mockRejectedValueOnce(new Error('stale'))
    const w = setup({ live })
    await w.get(open).trigger('click')
    await w.get(confirm).trigger('click')
    await flushPromises()
    expect(error).toHaveBeenCalled()
    expect(w.emitted('refresh')).toHaveLength(1)
    expect(w.get(current).text()).toContain('近 30 天')
  })
  it('prevents changes during cooldown, for administrators and for a single active option', async () => {
    for (const w of [setup({ live: { ...live, next_switch_at: '2027-04-02T16:00:00Z', choice_version: 1 } }),
      setup({ live }, true), setup({ live: { ...live, alternate: undefined } })]) {
      await w.get(current).trigger('click')
      expect(w.find(confirm).exists()).toBe(false)
    }
    expect(put).not.toHaveBeenCalled()
  })
  it('keeps preview independent while the live period is locked', async () => {
    const w = setup({ live: { ...live, next_switch_at: '2027-04-02T16:00:00Z' }, preview: live })
    await w.findAll('.member-tabs button')[1].trigger('click')
    await w.get(open).trigger('click')
    await w.get(confirm).trigger('click')
    expect(w.get(current).text()).toContain('当月')
    await w.findAll('.member-tabs button')[0].trigger('click')
    expect(w.get(current).text()).toContain('近 30 天')
    expect(put).not.toHaveBeenCalled()
  })
})
