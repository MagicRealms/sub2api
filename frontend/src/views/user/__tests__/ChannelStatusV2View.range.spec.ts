import { enableAutoUnmount, flushPromises, shallowMount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { afterEach, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createMemoryHistory, createRouter } from 'vue-router'
import { getDimensions, getGroupCards, getSnapshot } from '@/api/channelMonitorV2'
import type { MonitorCoverage, MonitorGroupCard, MonitorGroupCardsResponse } from '@/api/channelMonitorV2'
import MarketList from '@/features/channel-monitor-v2/MarketList.vue'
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
    global: { stubs: { MarketPicker: false }, plugins: [createPinia(), router, i18n], renderStubDefaultSlot: true },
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
  const visibleBucket = () => wrapper.getComponent(MarketList).props('coverage').bucket_seconds
  await flushPromises()
  expect(visibleBucket()).toBe(43200)
  await selectRange('24h')
  await flushPromises()
  expect(visibleBucket()).toBe(3600)
  await selectRange('7d')
  await flushPromises()
  expect(visibleBucket()).toBe(43200)
  await selectRange('24h')
  expect(wrapper.findComponent(MarketList).exists()).toBe(false)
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
  expect(wrapper.getComponent(MarketList).props('coverage').bucket_seconds).toBe(3600)
})

it('filters recognised models locally without refetching the overview or remounting the list', async () => {
  const models = ['gpt-6.3-astra', 'gpt-6-luna', 'claude-opus-5-5', 'unknown', 'unlisted-maker']
  vi.mocked(getDimensions).mockResolvedValueOnce({
    platforms: [], groups: [],
    models: models.map(value => ({ value, label: value, request_count: 0 })),
  })
  vi.mocked(getGroupCards).mockResolvedValueOnce({
    ...cards(43200),
    model_items: models.map(model => ({ group_id: 17, model } as MonitorGroupCard)),
  })
  const wrapper = await render('/monitor')
  await flushPromises()
  const list = wrapper.getComponent(MarketList)
  expect(list.props('rows')).toHaveLength(3)
  expect(wrapper.find('[data-brand="other"]').exists()).toBe(false)
  expect(wrapper.find('button.chip[title="unknown"]').exists()).toBe(false)
  await wrapper.get('[data-brand="openai"]').trigger('click')
  await flushPromises()
  expect(list.props('rows')).toHaveLength(2)
  await wrapper.get('button.chip[title="gpt-6.3-astra"]').trigger('click')
  await flushPromises()
  expect(wrapper.getComponent(MarketList).vm).toBe(list.vm)
  expect(list.props('rows').map(row => row.model)).toEqual(['gpt-6.3-astra'])
  for (const load of [getDimensions, getSnapshot, getGroupCards]) expect(load).toHaveBeenCalledTimes(1)
})
