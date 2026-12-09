import { enableAutoUnmount, flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { getDimensions, getGroupCards, getSnapshot } from '@/api/channelMonitorV2'
import type { MonitorCoverage, MonitorGroupCardsResponse } from '@/api/channelMonitorV2'
import MonitorGroupCards from '@/features/channel-monitor-v2/MonitorGroupCards.vue'
import zhChannelMonitor from '@/i18n/locales/zh/channelMonitorV2'
import zhCommon from '@/i18n/locales/zh/common'
import ChannelStatusV2View from '../ChannelStatusV2View.vue'

vi.mock('@/api/channelMonitorV2', () => ({
  getDimensions: vi.fn().mockResolvedValue({ platforms: [], groups: [], models: [] }),
  getGroupCards: vi.fn().mockResolvedValue(null),
  getSnapshot: vi.fn().mockResolvedValue(null),
}))

enableAutoUnmount(afterEach)
afterEach(() => {
  vi.clearAllMocks()
  vi.useRealTimers()
})

async function render(path: string) {
  const router = createRouter({
    history: createMemoryHistory(),
    routes: [{ path: '/monitor', component: ChannelStatusV2View }],
  })
  await router.push(path)
  const i18n = createI18n({
    legacy: false,
    locale: 'zh',
    messages: { zh: { ...zhCommon, ...zhChannelMonitor } },
  })
  return shallowMount(ChannelStatusV2View, {
    global: { plugins: [createPinia(), router, i18n], renderStubDefaultSlot: true },
  })
}

function cards(bucketSeconds: number): MonitorGroupCardsResponse {
  return { coverage: { bucket_seconds: bucketSeconds } as MonitorCoverage, items: [] }
}

it.each([
  ['/monitor', '7d'],
  ['/monitor?range=90m', '90m'],
  ['/monitor?range=24h', '24h'],
  ['/monitor?range=30d', '30d'],
])('opens %s with the %s range', async (path, range) => {
  const wrapper = await render(path)

  expect(wrapper.get('[aria-label="时间范围"] .tab-active').text()).toBe(range)
  for (const load of [getDimensions, getSnapshot, getGroupCards]) {
    expect(load).toHaveBeenCalledWith({ range, platforms: [], groupIds: [], models: [] }, false, expect.any(AbortSignal))
  }
})

it('does not render another window while switching or accept a delayed 24h response after returning to 7d', async () => {
  let finishStale: (value: MonitorGroupCardsResponse) => void = () => undefined
  const stale = new Promise<MonitorGroupCardsResponse>(resolve => { finishStale = resolve })
  vi.mocked(getGroupCards)
    .mockResolvedValueOnce(cards(43200))
    .mockResolvedValueOnce(cards(3600))
    .mockResolvedValueOnce(cards(43200))
    .mockReturnValueOnce(stale)
    .mockResolvedValueOnce(cards(43200))
  const wrapper = await render('/monitor')
  const selectRange = (range: string) => wrapper.findAll('[aria-label="时间范围"] button').find(button => button.text() === range)!.trigger('click')
  const visibleBucket = () => wrapper.getComponent(MonitorGroupCards).props('coverage').bucket_seconds
  await flushPromises()
  expect(visibleBucket()).toBe(43200)
  await selectRange('24h')
  await flushPromises()
  expect(visibleBucket()).toBe(3600)
  await selectRange('7d')
  await flushPromises()
  expect(visibleBucket()).toBe(43200)
  await selectRange('24h')
  expect(wrapper.findComponent(MonitorGroupCards).exists()).toBe(false)
  const staleSignal = vi.mocked(getGroupCards).mock.calls[3]![2]
  await selectRange('7d')
  await flushPromises()
  expect(staleSignal?.aborted).toBe(true)
  finishStale(cards(3600))
  await flushPromises()
  expect(visibleBucket()).toBe(43200)
})

it('automatically refreshes the selected range, without switching the visible data', async () => {
  vi.useFakeTimers()
  vi.mocked(getGroupCards).mockResolvedValueOnce(cards(43200)).mockResolvedValueOnce(cards(3600)).mockResolvedValueOnce(cards(3600))
  const wrapper = await render('/monitor')
  await vi.advanceTimersByTimeAsync(0)
  await wrapper.findAll('[aria-label="时间范围"] button').find(button => button.text() === '24h')!.trigger('click')
  await vi.advanceTimersByTimeAsync(0)
  await vi.advanceTimersByTimeAsync(300_000)
  expect(getGroupCards).toHaveBeenLastCalledWith({ range: '24h', platforms: [], groupIds: [], models: [] }, false, expect.any(AbortSignal))
  expect(wrapper.getComponent(MonitorGroupCards).props('coverage').bucket_seconds).toBe(3600)
})
