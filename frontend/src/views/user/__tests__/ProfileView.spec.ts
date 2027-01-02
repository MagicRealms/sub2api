import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import ProfileView from '@/views/user/ProfileView.vue'

import { createMemoryHistory, createRouter } from 'vue-router'

const router = createRouter({
  history: createMemoryHistory(),
  routes: [{ path: '/profile', component: ProfileView }]
})

const getMembership = vi.hoisted(() => vi.fn())
vi.mock('@/api/client', () => ({ apiClient: { get: getMembership } }))

const {
  fetchPublicSettingsMock,
  refreshUserMock,
  authState
} = vi.hoisted(() => ({
  fetchPublicSettingsMock: vi.fn(),
  refreshUserMock: vi.fn(),
  authState: {
    user: null as Record<string, unknown> | null,
    refreshUser: vi.fn()
  }
}))

vi.mock('@/stores/auth', () => ({
  useAuthStore: () => authState
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    fetchPublicSettings: fetchPublicSettingsMock
  })
}))

vi.mock('@/utils/format', () => ({
  formatDate: () => 'April 2026'
}))

vi.mock('vue-i18n', async (importOriginal) => {
  const actual = await importOriginal<typeof import('vue-i18n')>()
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => key
    })
  }
})

describe('ProfileView', () => {
  beforeEach(async () => {
    await router.replace('/profile')
    getMembership.mockResolvedValue({ data: {} })
    refreshUserMock.mockReset()
    fetchPublicSettingsMock.mockReset()
    refreshUserMock.mockResolvedValue(undefined)
    authState.refreshUser = refreshUserMock
    authState.user = {
      id: 1,
      username: 'alice',
      email: 'alice@example.com',
      role: 'user',
      balance: 10,
      concurrency: 2,
      status: 'active',
      allowed_groups: null,
      balance_notify_enabled: true,
      balance_notify_threshold: null,
      balance_notify_extra_emails: [],
      created_at: '2026-04-20T00:00:00Z',
      updated_at: '2026-04-20T00:00:00Z'
    }
    fetchPublicSettingsMock.mockResolvedValue({
      contact_info: '',
      balance_low_notify_enabled: false,
      balance_low_notify_threshold: 0,
      linuxdo_oauth_enabled: true,
      wechat_oauth_enabled: true,
      wechat_oauth_open_enabled: true,
      wechat_oauth_mp_enabled: false,
      oidc_oauth_enabled: true,
      oidc_oauth_provider_name: 'OIDC'
    })
  })

  it('switches from account information to security and hides disabled notification settings', async () => {
    const wrapper = mount(ProfileView, {
      attachTo: document.body,
      global: {
        plugins: [router],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          StatCard: { template: '<div class="stat-card" />' },
          ProfileInfoCard: { template: '<div data-testid="profile-info-card"><slot name="navigation" /></div>' },
          ProfileBalanceNotifyCard: { template: '<div data-testid="profile-balance-notify-card" />' },
          ProfilePasswordForm: { template: '<div data-testid="profile-password-form" />' },
          ProfileTotpCard: { template: '<div data-testid="profile-totp-card" />' },
          Icon: true
        }
      }
    })

    await flushPromises()

    const tabs = wrapper.findAll('nav button')
    expect(tabs).toHaveLength(2)
    expect(tabs[0].attributes('aria-pressed')).toBe('true')
    const password = wrapper.get('[data-testid="profile-password-form"]')
    expect(password.isVisible()).toBe(false)
    await tabs[1].trigger('click')
    await flushPromises()
    expect(tabs[1].attributes('aria-pressed')).toBe('true')
    expect(password.isVisible()).toBe(true)
    await tabs[0].trigger('click')
    await flushPromises()
    expect(password.isVisible()).toBe(false)
    expect(wrapper.get('[data-testid="profile-shell"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="profile-shell"]').html()).toContain('profile-info-card')
    expect(wrapper.get('[data-testid="profile-shell"]').html()).toContain('profile-password-form')
    expect(wrapper.get('[data-testid="profile-shell"]').html()).toContain('profile-totp-card')
    wrapper.unmount()
  })

  it.each([
    ['admin', false, 'membership'], ['user', false, 'membership'],
    ['admin', true, 'membership'], ['user', true, 'membership'],
    ['user', true, ''], ['user', true, 'account'], ['user', true, 'security']
  ] as const)('only shows read-only membership for %s when published=%s tab=%s', async (role, published, section) => {
    getMembership.mockResolvedValue({ data: published ? { preview: { revision: 1 } } : {} })
    authState.user = { ...authState.user, role }
    await router.replace({ path: '/profile', query: { tab: section || undefined } })
    const wrapper = mount(ProfileView, {
      global: {
        plugins: [router],
        stubs: {
          AppLayout: { template: '<div><slot /></div>' },
          ProfileInfoCard: { template: '<nav><slot name="navigation" /></nav>' },
          ProfileBalanceNotifyCard: true, ProfilePasswordForm: true, ProfileTotpCard: true,
          MemberProfile: true, MembershipPreview: true, ProfilePasskeyCard: true, Icon: true
        }
      }
    })
    await flushPromises()
    const tab = wrapper.find('[data-testid="membership-tab"]')
    expect(tab.exists()).toBe(published)
    const selected = published && (!section || section === 'membership')
    expect(wrapper.find('member-profile-stub').exists()).toBe(selected)
    expect(wrapper.find('membership-preview-stub').exists()).toBe(false)
    expect(getMembership).toHaveBeenCalledWith('/user/membership', expect.anything())
    if (published) {
      expect(wrapper.get('nav button').attributes('data-testid')).toBe('membership-tab')
      expect(tab.attributes('aria-pressed')).toBe(String(selected))
    }
    wrapper.unmount()
  })
})
