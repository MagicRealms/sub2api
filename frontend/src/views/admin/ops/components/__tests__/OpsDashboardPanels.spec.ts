import { afterEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, mount } from '@vue/test-utils'
import { nextTick } from 'vue'
import OpsDashboardPanels from '../OpsDashboardPanels.vue'

vi.mock('vue-i18n', async (original) => ({
  ...await original<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

enableAutoUnmount(afterEach)

function mountPanels(showAlertEvents = true, showTokenStats = true) {
  return mount(OpsDashboardPanels, {
    props: { showAlertEvents, showTokenStats, platform: 'openai', groupId: 17, refreshToken: 3, timeRange: '6h' },
    global: {
      stubs: {
        teleport: true,
        OpsAlertEventsCard: true,
        OpsSystemLogTable: true,
        OpsAccountStatsCard: true,
        OpsOpenAITokenStatsCard: true
      }
    }
  })
}

describe('Ops dashboard dialog shortcuts', () => {
  it('keeps the log button and respects both optional dashboard settings', async () => {
    const wrapper = mountPanels(false, false)
    const titles = () => wrapper.findAll('button').map(button => button.text())
    expect(titles()).toEqual(['admin.ops.systemLogs.title'])
    await wrapper.setProps({ showAlertEvents: true, showTokenStats: true })
    expect(titles()).toEqual([
      'admin.ops.alertEvents.title',
      'admin.ops.systemLogs.title',
      'admin.ops.openaiTokenStats.title',
      'admin.ops.accountStats.title',
      'admin.ops.groupStats.title'
    ])
  })

  it.each([
    ['alerts', 'alertEvents', 'OpsAlertEventsCard', { groupId: 17 }],
    ['logs', 'systemLogs', 'OpsSystemLogTable', { groupId: 17, platformFilter: 'openai', refreshToken: 3 }],
    ['accounts', 'accountStats', 'OpsAccountStatsCard', { groupId: 17, platform: 'openai', timeRange: '6h' }],
    ['groups', 'groupStats', 'OpsAccountStatsCard', { byGroup: true, groupId: 17, platform: 'openai', timeRange: '6h' }],
    ['tokens', 'openaiTokenStats', 'OpsOpenAITokenStatsCard', { groupIdFilter: 17, platformFilter: 'openai' }]
  ] as const)('mounts only the selected %s panel with dashboard filters until Escape', async (id, label, name, props) => {
    const wrapper = mountPanels()
    const panel = () => wrapper.findComponent({ name })
    expect(panel().exists()).toBe(false)
    await wrapper.get(`[data-testid="ops-open-${id}"]`).trigger('click')
    const dialog = wrapper.get('[role="dialog"]').element
    expect(dialog.querySelector('h3')?.textContent).toBe(`admin.ops.${label}.title`)
    expect(dialog.querySelector('.modal-body')?.childElementCount).toBe(1)
    expect(panel().props()).toMatchObject(props)
    if (id === 'logs') {
      await wrapper.setProps({ refreshToken: 4 })
      expect(panel().props('refreshToken')).toBe(4)
    }
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(panel().exists()).toBe(false)
    expect(document.body.classList.contains('modal-open')).toBe(false)
  })
})
