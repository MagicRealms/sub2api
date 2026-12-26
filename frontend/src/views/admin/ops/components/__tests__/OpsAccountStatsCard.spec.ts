import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import OpsAccountStatsCard from '../OpsAccountStatsCard.vue'

const getStats = vi.hoisted(() => vi.fn())
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getAccountStats: getStats } }))
vi.mock('vue-i18n', async original => ({
  ...await original<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key, locale: { value: 'en' } })
}))
vi.mock('@/utils/format', () => ({ formatDateTime: (v: string) => v }))

const start = '2026-01-01T02:00:00Z'
const end = '2026-01-01T03:10:00Z'
const row = {
  account_id: 1, account_name: 'Alpha', request_count: 4, platform: 'openai', deleted: false,
  total_prompt_tokens: 2500, total_cache_read_tokens: 2000, cache_hit_rate: 80,
  total_output_tokens: 200, avg_tokens_per_sec: 25, avg_duration_ms: 2000,
  median_first_token_ms: 101.5, avg_first_token_ms: 139, p95_first_token_ms: 303,
  requests_with_first_token: 3, last_request_at: start
}
const rows = [
  row,
  { ...row, account_id: 2, account_name: 'Beta', request_count: 2, cache_hit_rate: 0 },
  { ...row, account_id: 3, account_name: 'Idle', request_count: 0, cache_hit_rate: null, avg_tokens_per_sec: null,
    median_first_token_ms: null, avg_first_token_ms: null, p95_first_token_ms: null, requests_with_first_token: 0 }
]
function create(custom = false) {
  return mount(OpsAccountStatsCard, {
    props: {
      groupId: 9, platform: 'openai', timeRange: custom ? 'custom' : '6h',
      ...(custom ? { customStartTime: start, customEndTime: end } : {})
    },
    global: { stubs: { Select: true, Icon: true } }
  })
}

enableAutoUnmount(afterEach)
beforeEach(() => {
  getStats.mockReset().mockResolvedValue({ items: rows, start_time: start, end_time: end })
})

describe('Ops account metrics', () => {
  it('uses dashboard filters, shows measured zero separately from missing data, and expands account details', async () => {
    const w = create()
    await flushPromises()
    expect(getStats.mock.calls[0][0]).toEqual({ group_id: 9, platform: 'openai', time_range: '6h' })
    const account = w.get('[data-testid="account-stat-1"]')
    for (const metric of ['80.0%', '25.00', '101.5 ms', '139 ms', '303 ms']) expect(account.text()).toContain(metric)
    expect(w.get('[data-testid="account-stat-2"]').text()).toContain('0.0%')
    expect(w.get('[data-testid="account-stat-3"]').text()).not.toContain('0.0%')
    expect(w.get('[data-testid="account-stat-3"]').text()).toContain('—')
    await account.get('button').trigger('click')
    expect(w.get('dl').text()).toContain('2,500')
    expect(w.get('dl').text()).toContain('2,000')
    expect(getStats).toHaveBeenCalledTimes(1)
  })

  it('sorts globally, keeps unknown rates last and searches by ID or name without additional requests', async () => {
    const w = create()
    await flushPromises()
    const ids = () => w.findAll('tbody th').map(cell => cell.text().split('#')[1].charAt(0))
    const sort = w.findAll('thead button')[1]
    await sort.trigger('click')
    await sort.trigger('click')
    expect(ids()).toEqual(['2', '1', '3'])
    const search = w.get('input[type=search]')
    await search.setValue('#3')
    expect(ids()).toEqual(['3'])
    await search.setValue('aLpH')
    expect(ids()).toEqual(['1'])
    await search.setValue('none')
    expect(w.text()).toContain('accountStats.empty')
    expect(getStats).toHaveBeenCalledTimes(1)
  })

  it('preserves exact custom times and cancels stale and unmounted requests', async () => {
    let finish!: (value: unknown) => void
    getStats.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const w = create(true)
    expect(getStats.mock.calls[0][0]).toEqual({ group_id: 9, platform: 'openai', start_time: start, end_time: end })
    await w.setProps({ groupId: 3, timeRange: '30m' })
    await flushPromises()
    expect(getStats.mock.calls[0][1].signal.aborted).toBe(true)
    expect(getStats.mock.calls.at(-1)?.[0]).toEqual({ group_id: 3, platform: 'openai', time_range: '30m' })
    finish({ items: [] })
    await flushPromises()
    expect(w.text()).toContain('Alpha')
    w.unmount()
    expect(getStats.mock.calls.at(-1)?.[1].signal.aborted).toBe(true)
  })

  it('resets pagination for search and can recover from a refresh error', async () => {
    getStats.mockResolvedValueOnce({ items: Array.from({ length: 21 }, (_, i) => ({ ...row, account_id: i + 1 })) })
    const w = create()
    await flushPromises()
    const next = w.findAll('button').find(b => b.text().includes('nextPage'))
    await next!.trigger('click')
    expect(w.find('[data-testid="account-stat-21"]').exists()).toBe(true)
    await w.get('input').setValue('#1')
    expect(w.find('[data-testid="account-stat-1"]').exists()).toBe(true)
    getStats.mockRejectedValueOnce(new Error('failure'))
    await w.get('button').trigger('click')
    await flushPromises()
    expect(w.get('[role=alert]').text()).toContain('accountStats.error')
    expect(w.find('table').exists()).toBe(false)
    await w.get('button').trigger('click')
    await flushPromises()
    expect(w.text()).toContain('Alpha')
  })
})
