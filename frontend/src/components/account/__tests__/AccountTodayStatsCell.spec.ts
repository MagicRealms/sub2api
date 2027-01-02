import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import AccountTodayStatsCell from '../AccountTodayStatsCell.vue'
import type { WindowStats } from '@/types'

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

const baseStats: WindowStats = {
  requests: 10,
  tokens: 1000,
  cost: 1,
  standard_cost: 1,
  user_cost: 1
}

const mountCell = (stats: WindowStats) => mount(AccountTodayStatsCell, { props: { stats, detailed: true } })

describe('AccountTodayStatsCell upstream errors', () => {
  it('highlights a non-zero upstream error count', () => {
    const row = mountCell({ ...baseStats, upstream_errors: 12 }).get('[data-testid="today-upstream-errors"]')
    expect(row.text()).toContain('admin.accounts.stats.upstreamErrors')
    expect(row.text()).toContain('12')
    expect(row.find('.text-red-600').exists()).toBe(true)
  })

  it('shows zero without highlighting', () => {
    const row = mountCell({ ...baseStats, upstream_errors: 0 }).get('[data-testid="today-upstream-errors"]')
    expect(row.text()).toContain('0')
    expect(row.find('.text-red-600').exists()).toBe(false)
  })

  it('hides the row when the backend omits the count', () => {
    expect(mountCell(baseStats).find('[data-testid="today-upstream-errors"]').exists()).toBe(false)
    expect(
      mountCell({ ...baseStats, upstream_errors: null }).find('[data-testid="today-upstream-errors"]').exists()
    ).toBe(false)
  })
})

describe('account usage display', () => {
  it('distinguishes a missing deduction from zero and preserves small charges', async () => {
    const cell = mount(AccountTodayStatsCell, {
      props: { stats: { ...baseStats, cost: 0.00342, user_cost: undefined, upstream_errors: 0 } }
    })
    expect(cell.text()).toContain('$0.00342')
    expect(cell.text()).toContain('—')
    expect(cell.find('[data-testid="today-upstream-errors"]').exists()).toBe(false)
    await cell.setProps({ stats: { ...baseStats, user_cost: 0, upstream_errors: 3 } })
    expect(cell.text()).toContain('$0.00')
    expect(cell.get('[data-testid="today-upstream-errors"]').text()).toContain('3')
  })

  it('shows full counts in details', () => {
    expect(mountCell({ ...baseStats, tokens: 197532 }).text()).toContain('197,532')
  })

  it('offers retry instead of stale or zero data on failure', async () => {
    const cell = mountCell(baseStats)
    await cell.setProps({ error: 'failed' })
    expect(cell.text()).not.toContain('$')
    await cell.get('button').trigger('click')
    expect(cell.emitted('retry')).toHaveLength(1)
  })
})
