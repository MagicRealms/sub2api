import { describe, expect, it, vi } from 'vitest'
import { mount } from '@vue/test-utils'
import { ref } from 'vue'

import DateRangePicker from '../DateRangePicker.vue'

const messages: Record<string, string> = {
  'dates.thisWeek': 'This week',
  'dates.today': 'Today',
  'dates.yesterday': 'Yesterday',
  'dates.last24Hours': 'Last 24 Hours',
  'dates.last7Days': 'Last 7 Days',
  'dates.last14Days': 'Last 14 Days',
  'dates.last30Days': 'Last 30 Days',
  'dates.thisMonth': 'This Month',
  'dates.lastMonth': 'Last Month',
  'dates.startDate': 'Start Date',
  'dates.endDate': 'End Date',
  'dates.apply': 'Apply',
  'dates.selectDateRange': 'Select date range'
}

vi.mock('vue-i18n', () => ({
  useI18n: () => ({
    t: (key: string) => messages[key] ?? key,
    locale: ref('en')
  })
}))

const formatLocalDate = (date: Date): string => new Date(date.getTime() + 8 * 60 * 60 * 1000).toISOString().slice(0, 10)

describe('DateRangePicker', () => {
  it('selects the current Beijing week from Monday through today, across the UTC date boundary', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-08T17:00:00Z'))
    const wrapper = mount(DateRangePicker, { props: { startDate: '2026-11-08', endDate: '2026-11-08', timeZone: 'Asia/Shanghai' }, global: { stubs: { Teleport: true } }, attachTo: document.body })
    await wrapper.find('button').trigger('click')
    const button = Array.from(document.querySelectorAll<HTMLButtonElement>('.date-picker-preset')).find(button => button.textContent?.trim() === 'This week')!
    button.click()
    await wrapper.vm.$nextTick()
    await wrapper.get('.date-picker-apply').trigger('click')
    expect(wrapper.emitted('update:startDate')?.at(-1)).toEqual(['2026-11-09'])
    expect(wrapper.emitted('update:endDate')?.at(-1)).toEqual(['2026-11-09'])
    wrapper.unmount()
    vi.useRealTimers()
  })
  it('uses last 24 hours as the default recognized preset', () => {
    const now = new Date()
    const yesterday = new Date(now.getTime() - 24 * 60 * 60 * 1000)

    const wrapper = mount(DateRangePicker, {
      props: {
        startDate: formatLocalDate(yesterday),
        endDate: formatLocalDate(now)
      },
      global: {
        stubs: { Teleport: true,
          Icon: true
        }
      }
    })

    expect(wrapper.text()).toContain('Last 24 Hours')
  })

  it('emits range updates with last24Hours preset when applied', async () => {
    const now = new Date()
    const today = formatLocalDate(now)

    const wrapper = mount(DateRangePicker, {
      props: {
        startDate: today,
        endDate: today
      },
      global: {
        stubs: { Teleport: true,
          Icon: true
        }
      }
    })

    await wrapper.find('.date-picker-trigger').trigger('click')
    const presetButton = wrapper.findAll('.date-picker-preset').find((node) =>
      node.text().includes('Last 24 Hours')
    )
    expect(presetButton).toBeDefined()

    await presetButton!.trigger('click')
    await wrapper.find('.date-picker-apply').trigger('click')

    const nowAfterClick = new Date()
    const yesterdayAfterClick = new Date(nowAfterClick.getTime() - 24 * 60 * 60 * 1000)
    const expectedStart = formatLocalDate(yesterdayAfterClick)
    const expectedEnd = formatLocalDate(nowAfterClick)

    expect(wrapper.emitted('update:startDate')?.[0]).toEqual([expectedStart])
    expect(wrapper.emitted('update:endDate')?.[0]).toEqual([expectedEnd])
    expect(wrapper.emitted('change')?.[0]).toEqual([
      {
        startDate: expectedStart,
        endDate: expectedEnd,
        preset: 'last24Hours'
      }
    ])
  })
  it('uses Beijing calendar presets even while the browser is on a different day', async () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-08T16:30:00Z'))
    const wrapper = mount(DateRangePicker, { props: { startDate: '2026-11-09', endDate: '2026-11-09', timeZone: 'Asia/Shanghai' }, global: { stubs: { Teleport: true, Icon: true } } })
    try {
      await wrapper.find('button').trigger('click')
      const preset = wrapper.findAll('.date-picker-preset').find(button => button.text() === 'Yesterday')!
      await preset.trigger('click')
      expect(wrapper.findAll('input')[0].element.value).toBe('2026-11-08')
      expect(wrapper.findAll('input')[1].element.value).toBe('2026-11-08')
    } finally { wrapper.unmount(); vi.useRealTimers() }
  })

})

describe('minute range selection', () => {
  const open = async () => {
    const wrapper = mount(DateRangePicker, {
      props: { startDate: '2026-12-14', endDate: '2026-12-14', withTime: true },
      attachTo: document.body,
      global: { stubs: { Teleport: true } },
    })
    await wrapper.get('.date-picker-trigger').trigger('click')
    return wrapper
  }

  it('displays minutes, rejects missing or reversed times and allows a single minute', async () => {
    const wrapper = await open()
    expect(wrapper.get('.date-picker-value').text()).toBe('2026:12:14:00:00-2026:12:14:23:59')
    const inputs = () => wrapper.findAll<HTMLInputElement>('input[type="datetime-local"]')
    const submit = () => wrapper.get<HTMLButtonElement>('.date-picker-apply')
    await inputs()[0].setValue('2026-12-14T17:30')
    await inputs()[1].setValue('')
    expect(submit().element.disabled).toBe(true)
    await inputs()[1].setValue('2026-12-14T17:29')
    expect(submit().element.disabled).toBe(true)
    expect(wrapper.find('[role="alert"]').exists()).toBe(true)
    expect(wrapper.emitted('change')).toBeUndefined()
    await inputs()[1].setValue('2026-12-14T17:30')
    await submit().trigger('click')
    expect(wrapper.emitted('change')).toEqual([[{
      startDate: '2026-12-14', startClock: '17:30', endDate: '2026-12-14', endClock: '17:30', preset: null,
    }]])
    wrapper.unmount()
  })

  it('accepts a pasted range in the displayed format without applying it automatically', async () => {
    const wrapper = await open()
    await wrapper.get('input[type="datetime-local"]').trigger('paste', {
      clipboardData: { getData: () => '2026:12:13:23:59-2026:12:14:00:04' },
    })
    expect(wrapper.emitted('change')).toBeUndefined()
    await wrapper.get('.date-picker-apply').trigger('click')
    expect(wrapper.emitted('change')?.[0]).toEqual([{
      startDate: '2026-12-13', startClock: '23:59', endDate: '2026-12-14', endClock: '00:04', preset: null,
    }])
    wrapper.unmount()
  })

  it('resets the selected dates to whole days without submitting until apply', async () => {
    const wrapper = await open()
    const inputs = () => wrapper.findAll<HTMLInputElement>('input[type="datetime-local"]')
    await inputs()[0].setValue('2026-12-13T23:30')
    await inputs()[1].setValue('2026-12-14T00:30')
    await wrapper.findAll('button').find(b => b.text() === 'dates.wholeDays')!.trigger('click')
    expect(inputs()[0].element.value).toBe('2026-12-13T00:00')
    expect(inputs()[1].element.value).toBe('2026-12-14T23:59')
    expect(wrapper.emitted('change')).toBeUndefined()
    wrapper.unmount()
  })
})
