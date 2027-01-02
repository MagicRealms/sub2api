import { beforeEach, describe, expect, it, vi } from 'vitest'
import { mount, RouterLinkStub } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import common from '@/i18n/locales/zh/common'
import dashboard from '@/i18n/locales/zh/dashboard'
import guide from '@/i18n/locales/zh/usageGuide'
import UsageGuideView from '../UsageGuideView.vue'

const { auth, app, copy } = vi.hoisted(() => ({
  auth: { isAuthenticated: true, isSimpleMode: false },
  app: {
    siteName: 'Test',
    siteLogo: '',
    apiBaseUrl: 'https://gateway.example/base/v1/?token=omitted#ignore',
    cachedPublicSettings: { hide_ccs_import_button: false, model_plaza_enabled: true }
  },
  copy: vi.fn()
}))

vi.mock('@/stores/app', () => ({ useAppStore: () => app }))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => auth }))
vi.mock('@/components/layout/AppLayout.vue', () => ({ default: { template: '<div><slot /></div>' } }))
vi.mock('@/components/common/LocaleSwitcher.vue', () => ({ default: { template: '<div />' } }))
vi.mock('@/composables/useClipboard', async () => {
  const { ref } = await import('vue')
  return { useClipboard: () => ({ copied: ref(false), copyToClipboard: copy }) }
})

function render() {
  const i18n = createI18n({
    legacy: false, locale: 'zh', messages: { zh: { ...common, ...dashboard, ...guide } }
  })
  return mount(UsageGuideView, {
    global: {
      plugins: [i18n],
      stubs: { RouterLink: RouterLinkStub, ModelIcon: true, Icon: true }
    }
  })
}

beforeEach(() => {
  auth.isAuthenticated = true
  auth.isSimpleMode = false
  app.cachedPublicSettings = { hide_ccs_import_button: false, model_plaza_enabled: true }
  copy.mockReset()
})

describe('UsageGuideView', () => {
  it('matches key management and offers the official installer and OS-specific suffixes', async () => {
    const page = render()
    expect(page.get('a.primary').attributes('href')).toBe('https://ccswitch.io/zh/')
    expect(page.get('a.backup').attributes('href')).toBe('https://github.com/farion1231/cc-switch/releases/latest')
    expect(page.get('.download-links').text()).toContain('GitHub 备用下载')
    for (const link of page.findAll('.download-links a')) {
      expect(link.attributes('target')).toBe('_blank')
      expect(link.attributes('rel')).toContain('noreferrer')
    }
    expect(page.get('.steps').text()).toContain('Codex CLI (HTTP)')
    expect(page.get('.steps').text()).toContain(dashboard.keys.importToCcSwitch)
    expect(page.findAllComponents(RouterLinkStub).map(link => link.props('to'))).toContain('/keys')
    for (const [i, suffix] of ['.msi', '.dmg', '.AppImage'].entries()) {
      await page.findAll('.systems button')[i].trigger('click')
      expect(page.get('.package').text()).toContain(suffix)
    }
  })

  it.each([
    ['codex', 'OpenAI', '/v1'],
    ['claude', 'Anthropic', ''],
    ['gemini', 'Gemini', ''],
    ['grok', 'Grok', '/v1'],
    ['deepseek', 'DeepSeek', '/v1'],
    ['kimi', 'Kimi', '/v1'],
    ['minimax', 'MiniMax', '/v1'],
    ['zhipu', 'Zhipu GLM', '/v1'],
    ['mimo', 'MiMo', '/v1'],
    ['chat', 'OpenAI 兼容分组', '/v1']
  ])('switches the instructions and copies only the manual endpoint for %s', async (id, group, suffix) => {
    const page = render()
    await page.get('[data-client="' + id + '"]').trigger('click')
    expect(page.get('.clients [aria-pressed="true"]').attributes('data-client')).toBe(id)
    expect(page.get('.settings dd').text()).toBe(group)
    expect(page.find('.cc-action').exists()).toBe(id !== 'chat')
    const address = 'https://gateway.example/base' + suffix
    expect(page.get('[data-test="base-url"]').text()).toBe(address)
    expect(copy).not.toHaveBeenCalled()
    await page.get('.manual button').trigger('click')
    expect(copy).toHaveBeenCalledWith(address, null)
    await page.get('.sample').trigger('click')
    expect(copy).toHaveBeenLastCalledWith(guide.usageGuide.cc.message, null)
  })

  it('keeps the guide public, routing guests through login for protected actions', () => {
    auth.isAuthenticated = false
    const page = render()
    const links = page.findAllComponents(RouterLinkStub).map(link => link.props('to'))
    expect(links).toContainEqual({ path: '/login', query: { redirect: '/keys' } })
    expect(links).toContainEqual({ path: '/login', query: { redirect: '/guide' } })
    expect(links).not.toContain('/usage')
    expect(page.findAll('details')).toHaveLength(4)
  })

  it('respects hidden import, simplified mode and disabled model plaza', () => {
    auth.isSimpleMode = true
    app.cachedPublicSettings = { hide_ccs_import_button: true, model_plaza_enabled: false }
    const page = render()
    expect(page.text()).not.toContain('CC Switch')
    expect(page.text()).toContain(dashboard.keys.useKey)
    expect(page.findAllComponents(RouterLinkStub).map(link => link.props('to'))).toEqual(['/keys'])
  })
})
