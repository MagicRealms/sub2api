import { afterEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { reactive } from 'vue'
import MemberEntry from './MemberEntry.vue'
import { preset } from './rules'

const { get } = vi.hoisted(() => ({ get: vi.fn() }))
const auth = reactive({ user: { id: 1, role: 'user' }, isSimpleMode: false })
vi.mock('@/api/client', () => ({ apiClient: { get } }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ locale: { value: 'zh' } }) }))
const view = {
  ...preset([]), tier: 1, revision: 1,
  days: [{ date: '2027-01-01', amount: '35' }]
}
const options = { global: { stubs: { RouterLink: RouterLinkStub, Icon: true } } }

afterEach(() => {
  get.mockReset()
  auth.user = { id: 1, role: 'user' }
  auth.isSimpleMode = false
})

describe('membership discovery', () => {
  it('shares a single preview with a link and counts only deposits in the active cycle', async () => {
    get.mockResolvedValue({ data: { today: '2027-01-02', preview: view } })
    const wrapper = mount({
      components: { MemberEntry },
      template: '<MemberEntry variant="funds"/><MemberEntry variant="badge"/>'
    }, options)
    await flushPromises()
    expect(get).toHaveBeenCalledTimes(1)
    expect(wrapper.findComponent(RouterLinkStub).props('to')).toBe('/profile?tab=membership')
    expect(wrapper.text()).toContain('再得 15 点升至 VIP2')
    expect(wrapper.get('[data-testid="membership-badge"]').text()).toContain('VIP1预览')
    wrapper.unmount()
  })

  it('prefers live benefits and removes a tier immediately on sign-out', async () => {
    get.mockResolvedValue({ data: { live: { ...view, tier: 3 }, preview: view } })
    const wrapper = mount(MemberEntry, { ...options, props: { variant: 'badge' } })
    await flushPromises()
    expect(wrapper.text()).toBe('VIP3')
    auth.user.id = 0
    await flushPromises()
    expect(wrapper.text()).toBe('')
    wrapper.unmount()
  })

  it('discards late responses across accounts and clears a disabled program on refresh', async () => {
    let finish!: (resp: unknown) => void
    get.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
      .mockResolvedValueOnce({ data: { live: { ...view, tier: 0 } } })
      .mockResolvedValueOnce({ data: {} })
    const wrapper = mount(MemberEntry, { ...options, props: { variant: 'badge' } })
    auth.user.id = 2
    await flushPromises()
    finish({ data: { live: view } })
    await flushPromises()
    expect(wrapper.text()).toBe('普通会员')
    vi.useFakeTimers()
    vi.setSystemTime(Date.now() + 60000)
    window.dispatchEvent(new Event('focus'))
    vi.useRealTimers()
    await flushPromises()
    expect(wrapper.text()).toBe('')
    wrapper.unmount()
  })

  it.each([['admin', false], ['tester', false], ['user', true]] as const)('keeps role %s, simple mode %s', async (role, simple) => {
    auth.user.role = role
    auth.isSimpleMode = simple
    const wrapper = mount(MemberEntry, { ...options, props: { variant: 'badge' } })
    await flushPromises()
    expect(get).not.toHaveBeenCalled()
    expect(wrapper.text()).toBe('')
    wrapper.unmount()
  })
})
