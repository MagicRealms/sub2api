import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import OpsAccountStatsCard from '../OpsAccountStatsCard.vue'
import OpsAccountBrandIcon from '../OpsAccountBrandIcon.vue'

const { getGroups, getStats, getRequests } = vi.hoisted(() => ({ getGroups: vi.fn(), getStats: vi.fn(), getRequests: vi.fn() }))
vi.mock('@/api/admin/ops', () => ({ opsAPI: { getGroupStats: getGroups, getAccountStats: getStats, getAccountRequests: getRequests } }))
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
  getRequests.mockReset().mockResolvedValue([{
    created_at: start, group_name: 'Example', model: 'gpt-6.3-astra', request_type: 'stream',
    prompt_tokens: 152969, output_tokens: 2718, cache_read_tokens: 152649,
    actual_cost: 0.023016, rate_multiplier: 0.1341, first_token_ms: 2640, duration_ms: 46000
  }])
  getStats.mockReset().mockResolvedValue({ items: rows, start_time: start, end_time: end })
})

describe('Ops account metrics', () => {
  it('shows the serving platform on each row even when names match or the dashboard has a platform filter', async () => {
    const platforms = ['openai', 'anthropic', 'kimi', 'grok', 'gemini', 'zhipu', 'unlisted']
    getStats.mockResolvedValueOnce({
      items: platforms.map((platform, i) => ({ ...row, account_id: i + 1, platform }))
    })
    const w = create()
    await flushPromises()
    const icons = w.findAllComponents(OpsAccountBrandIcon)
    expect(icons.map(icon => icon.props('platform'))).toEqual(platforms)
    expect(icons.every(icon => icon.attributes('aria-hidden') === 'true')).toBe(true)
    expect(icons[0].get('img').attributes('src')).toContain('/platform-logos/openai.svg')
    expect(icons[1].get('svg').classes()).toContain('model-icon')
    expect(icons[2].findAll('path')).toHaveLength(2)
    expect(icons[3].get('img').attributes('src')).toContain('/platform-logos/grok.svg')
    expect(icons[4].get('img').attributes('src')).toContain('/platform-logos/gemini.svg')
    expect(icons[5].get('svg path').attributes('d')).not.toBe(icons[6].get('svg path').attributes('d'))
    await icons[2].trigger('click')
    expect(w.get('[data-testid="account-stat-3"] button').attributes('aria-expanded')).toBe('true')
  })

  it('uses dashboard filters, shows measured zero separately from missing data, and expands account details', async () => {
    const w = create()
    await flushPromises()
    expect(getStats.mock.calls[0][0]).toEqual({ group_id: 9, platform: 'openai', time_range: '6h' })
    const account = w.get('[data-testid="account-stat-1"]')
    for (const metric of ['80.0%', '25.00', '101.5 ms', '139 ms', '303 ms']) expect(account.text()).toContain(metric)
    expect(w.get('[data-testid="account-stat-2"]').text()).toContain('0.0%')
    expect(w.get('[data-testid="account-stat-3"]').text()).not.toContain('0.0%')
    expect(w.get('[data-testid="account-stat-3"]').text()).toContain('—')
    expect(account.text()).toContain('2,500 / 200')
    expect(account.text()).toContain('2,000')
    expect(getRequests).not.toHaveBeenCalled()
    await account.get('button').trigger('click')
    await flushPromises()
    expect(getRequests.mock.calls[0].slice(0, 2)).toEqual([1, { group_id: 9, platform: 'openai', start_time: start, end_time: end }])
    const details = w.get('[data-testid="account-recent-requests"]').text()
    for (const text of ['Example', 'gpt-6.3-astra', 'accountStats.stream', '152,969 / 2,718', '152,649', '$0.023016', '×0.1341', '2.64s', '46s']) {
      expect(details).toContain(text)
    }
    expect(getStats).toHaveBeenCalledTimes(1)
  })

  it('cancels details on collapse and avoids loading idle accounts', async () => {
    getRequests.mockReturnValueOnce(new Promise(() => {}))
    const w = create()
    await flushPromises()
    const toggle = w.get('[data-testid="account-stat-1"] button')
    await toggle.trigger('click')
    const signal = getRequests.mock.calls[0][2].signal
    expect(signal.aborted).toBe(false)
    await toggle.trigger('click')
    expect(signal.aborted).toBe(true)
    await w.get('[data-testid="account-stat-3"] button').trigger('click')
    expect(w.text()).toContain('accountStats.noRequests')
    expect(getRequests).toHaveBeenCalledTimes(1)
  })

  it('keeps the summary available if detail access fails and does not reuse stale details', async () => {
    getRequests.mockRejectedValueOnce(new Error('forbidden'))
    const w = create()
    await flushPromises()
    await w.get('[data-testid="account-stat-1"] button').trigger('click')
    await flushPromises()
    expect(w.get('[role=alert]').text()).toContain('accountStats.detailError')
    expect(w.text()).toContain('80.0%')
    await w.get('[data-testid="account-stat-2"] button').trigger('click')
    await flushPromises()
    expect(getRequests.mock.calls[1][0]).toBe(2)
    expect(w.find('[role=alert]').exists()).toBe(false)
    expect(w.text()).toContain('gpt-6.3-astra')
    await w.setProps({ groupId: 2 })
    await flushPromises()
    expect(w.text()).not.toContain('gpt-6.3-astra')
  })

  it('sorts globally, keeps unknown rates last and searches by ID or name without additional requests', async () => {
    const w = create()
    await flushPromises()
    const ids = () => w.findAll('tbody th').map(cell => cell.text().split('#')[1].charAt(0))
    const sort = w.findAll('thead button').find(b => b.text().includes('cacheHitRate'))!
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

it('drills down by requested model in the same group snapshot without account requests', async () => {
  getGroups.mockResolvedValue({ start_time: start, end_time: end, items: [
    { ...row, group_id: 9, group_name: 'Premium', models: [
      { ...row, model: 'deepseek-v4', cache_hit_rate: 75.5 },
      { ...row, model: 'deepseek-flash', request_count: 1, avg_tokens_per_sec: null }
    ] },
    { ...row, group_id: 10, group_name: 'Idle', request_count: 0, models: [] }
  ] })
  const w = mount(OpsAccountStatsCard, {
    props: { byGroup: true, groupId: 9, platform: 'deepseek', timeRange: '6h' },
    global: { stubs: { Select: true, Icon: true } }
  })
  await flushPromises()
  expect(getGroups).toHaveBeenCalledWith({ group_id: 9, platform: 'deepseek', time_range: '6h' }, expect.anything())
  await w.get('[data-testid="group-stat-10"] button').trigger('click')
  expect(w.text()).toContain('accountStats.noRequests')
  await w.get('input').setValue('flash')
  expect(w.text()).not.toContain('Idle')
  const button = w.get('[data-testid="group-stat-9"] button')
  await button.trigger('click')
  const models = w.findAll('[data-testid="group-model-stat"]')
  expect(models).toHaveLength(2)
  expect(models[0].text()).toContain('75.5%')
  expect(models[1].text()).toContain('deepseek-flash')
  expect(models[1].text()).toContain('—')
  await button.trigger('click')
  expect(w.find('[data-testid="group-model-stat"]').exists()).toBe(false)
  expect(getGroups).toHaveBeenCalledTimes(1)
  expect(getStats).not.toHaveBeenCalled()
  expect(getRequests).not.toHaveBeenCalled()
})
