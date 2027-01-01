import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import AccountOrderEditor from '../AccountOrderEditor.vue'

const { getDisplayOrder, saveDisplayOrder, showError, showSuccess } = vi.hoisted(() => ({
  getDisplayOrder: vi.fn(),
  saveDisplayOrder: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn()
}))
vi.mock('@/api/admin', () => ({ adminAPI: { accounts: { getDisplayOrder, saveDisplayOrder } } }))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showError, showSuccess }) }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('vue-router', () => ({ onBeforeRouteLeave: vi.fn() }))

const items = [2, 1, 3].map(id => ({
  id, name: 'item-' + id, platform: 'openai', status: 'active', schedulable: true,
  groups: [], name_position: id
}))
let wrapper: VueWrapper
const names = () => wrapper.findAll('[data-account]').map(row => row.attributes('data-account'))
const click = (test: string) => wrapper.get('[data-test="' + test + '"]').trigger('click')

beforeEach(async () => {
  vi.resetAllMocks()
  getDisplayOrder.mockResolvedValue({ items, version: 7, custom: true })
  wrapper = mount(AccountOrderEditor, {
    global: {
      stubs: {
        Icon: true, PlatformIcon: true, LoadingSpinner: true,
        VueDraggable: { template: '<div><slot /></div>' }
      }
    }
  })
  await flushPromises()
})
afterEach(() => wrapper.unmount())

describe('AccountOrderEditor', () => {
  it('keeps moves local, supports undo and cancels without changes', async () => {
    await wrapper.get('[data-move="bottom"]').trigger('click')
    expect(names()).toEqual(['1', '3', '2'])
    await click('undo')
    expect(names()).toEqual(['2', '1', '3'])
    await click('reset')
    expect(names()).toEqual(['1', '2', '3'])
    await click('cancel')
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(saveDisplayOrder).not.toHaveBeenCalled()
  })

  it('sends all ids only once and keeps the draft on a failed save', async () => {
    saveDisplayOrder.mockRejectedValueOnce(new Error('offline'))
    await wrapper.get('[data-move="down"]').trigger('click')
    await click('save')
    await flushPromises()
    expect(saveDisplayOrder).toHaveBeenCalledWith(7, [1, 2, 3], false)
    expect(saveDisplayOrder).toHaveBeenCalledTimes(1)
    expect(showError).toHaveBeenCalled()
    expect(names()).toEqual(['1', '2', '3'])
    expect(wrapper.emitted('saved')).toBeUndefined()
    await click('save')
    await flushPromises()
    expect(wrapper.emitted('saved')).toHaveLength(1)
  })

  it('resets explicitly and requires reloading after a stale version', async () => {
    saveDisplayOrder.mockRejectedValueOnce({ status: 409 })
    await click('reset')
    await click('save')
    await flushPromises()
    expect(saveDisplayOrder).toHaveBeenCalledWith(7, [], true)
    expect(wrapper.get('[data-test="save"]').attributes('disabled')).toBeDefined()
    getDisplayOrder.mockResolvedValueOnce({ items: [...items].reverse(), version: 8, custom: true })
    await wrapper.get('[role="alert"] button').trigger('click')
    await flushPromises()
    expect(names()).toEqual(['3', '1', '2'])
    expect(wrapper.find('[role="alert"]').exists()).toBe(false)
    await click('reset')
    await click('save')
    expect(saveDisplayOrder).toHaveBeenLastCalledWith(8, [], true)
  })
})
