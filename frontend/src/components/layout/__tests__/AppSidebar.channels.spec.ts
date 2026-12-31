import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount, RouterLinkStub } from '@vue/test-utils'
import { nextTick, reactive } from 'vue'
import AppSidebar from '../AppSidebar.vue'

const subscriptions = reactive({ hasActiveSubscriptions: false })
const auth = reactive({ isAdmin: true, isSimpleMode: true, user: { id: 12 } })
const fetchCounts = vi.hoisted(() => vi.fn())
vi.mock('@/api/affiliatePayout', () => ({ payoutAPI: { counts: fetchCounts } }))
const app = reactive({
  sidebarScrollTop: 0,
  publicSettingsLoaded: true,
  cachedPublicSettings: {
    custom_menu_items: [{ id: 'pay', page_slug: 'balance-recharge', label: '充值', visibility: 'user', sort_order: 0 }],
    available_channels_enabled: true,
    affiliate_enabled: false,
    channel_monitor_enabled: true
  }
})

vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/stores', () => ({
  useAppStore: () => app,
  useAuthStore: () => auth,
  useSubscriptionStore: () => subscriptions,
  useOnboardingStore: () => ({}),
  useAdminSettingsStore: () => ({ customMenuItems: [], fetch: vi.fn() })
}))
vi.mock('vue-router', () => ({
  useRoute: () => ({ path: '/admin/channels/monitor' }),
  useRouter: () => ({})
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))
vi.mock('@/composables/useBatchImageAccess', () => ({
  useBatchImageAccess: () => ({ canUseBatchImage: { value: false }, refreshBatchImageAccess: vi.fn() })
}))
vi.mock('@/components/common/VersionBadge.vue', () => ({ default: { template: '<span />' } }))

enableAutoUnmount(afterEach)

function renderLinks() {
  const wrapper = mount(AppSidebar, { global: { stubs: { RouterLink: RouterLinkStub } } })
  return () => wrapper.findAllComponents(RouterLinkStub).map((link) => {
    const target = link.props('to')
    return typeof target === 'string' ? target : target.path
  })
}

describe('channel navigation', () => {
  beforeEach(() => {
    subscriptions.hasActiveSubscriptions = false
    auth.isAdmin = true
    auth.isSimpleMode = true
    app.cachedPublicSettings = { ...app.cachedPublicSettings, available_channels_enabled: true, channel_monitor_enabled: true, affiliate_enabled: false }
    vi.stubGlobal('matchMedia', () => ({ matches: false, addEventListener: vi.fn(), removeEventListener: vi.fn() }))
  })

  it('shows pending counts on both admin entries only when affiliate management is enabled', async () => {
    fetchCounts.mockResolvedValue({ pending: 105, awaiting_me: 1 })
    auth.isAdmin = false
    const wrapper = mount(AppSidebar, { global: { stubs: { RouterLink: RouterLinkStub } } })
    app.cachedPublicSettings.affiliate_enabled = true
    await nextTick()
    auth.isAdmin = true
    await nextTick()
    app.cachedPublicSettings.affiliate_enabled = false
    auth.isSimpleMode = false
    await nextTick()
    expect(fetchCounts).not.toHaveBeenCalled()
    app.cachedPublicSettings.affiliate_enabled = true
    await flushPromises()
    const badge = '[data-test="payout-badge"]'
    expect(wrapper.findAll(badge)).toHaveLength(1)
    expect(wrapper.get(badge).text()).toBe('99+')
    await wrapper.get(badge).trigger('click')
    expect(wrapper.findAll(badge)).toHaveLength(2)
    expect(fetchCounts).toHaveBeenCalledTimes(1)
    auth.isAdmin = false
    await nextTick()
    expect(wrapper.findAll(badge)).toHaveLength(0)
  })

  it('orders personal links and follows active subscriptions without duplicate usage links', async () => {
    auth.isAdmin = false
    auth.isSimpleMode = false
    const links = renderLinks()
    const main = ['/dashboard', '/keys', '/monitor', '/guide', '/test-center', '/usage', '/custom/pay', '/redeem', '/profile']
    // The logo also links to the dashboard.
    expect(links().slice(links().lastIndexOf('/dashboard')).filter((path) => main.includes(path))).toEqual(main)
    expect(links()).not.toContain('/subscriptions')
    subscriptions.hasActiveSubscriptions = true
    await nextTick()
    expect(links().indexOf('/subscriptions')).toBe(links().indexOf('/usage') + 1)
    subscriptions.hasActiveSubscriptions = false
    await nextTick()
    expect(links()).not.toContain('/subscriptions')
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  it.each([true, false])('honors both public switches independently in simple mode (admin=%s)', async (isAdmin) => {
    auth.isAdmin = isAdmin
    const links = renderLinks()
    expect(links()).toContain('/available-channels')
    expect(links()).toContain('/monitor')
    expect(links().includes('/admin/channels/monitor')).toBe(isAdmin)
    expect(links()).not.toContain('/admin/channels/pricing')
    expect(links()).not.toContain('/subscriptions')

    app.cachedPublicSettings.channel_monitor_enabled = false
    await nextTick()
    expect(links()).toContain('/available-channels')
    expect(links()).not.toContain('/monitor')
    expect(links()).not.toContain('/admin/channels/monitor')

    app.cachedPublicSettings = { ...app.cachedPublicSettings, available_channels_enabled: false, channel_monitor_enabled: true }
    await nextTick()
    expect(links()).not.toContain('/available-channels')
    expect(links()).toContain('/monitor')
    expect(links().includes('/admin/channels/monitor')).toBe(isAdmin)
  })

  it('keeps one copy of each link in the full admin sidebar', () => {
    auth.isSimpleMode = false
    const links = renderLinks()
    for (const path of ['/available-channels', '/monitor', '/admin/channels/monitor', '/admin/channels/pricing']) {
      expect(links().filter((link) => link === path)).toHaveLength(1)
    }
  })
})
