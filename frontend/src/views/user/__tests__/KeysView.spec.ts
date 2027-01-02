import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { DOMWrapper, flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { nextTick } from 'vue'

import type { ApiKey } from '@/types'
import { keysAPI } from '@/api'
import KeysView from '../KeysView.vue'

const {
  listKeys,
  updateKey,
  getPublicSettings,
  getDashboardApiKeysUsage,
  getAvailableGroups,
  getUserGroupRates,
  showError,
  showSuccess,
  copyToClipboard,
  isCurrentStep,
  nextStep,
} = vi.hoisted(() => ({
  listKeys: vi.fn(),
  updateKey: vi.fn(),
  getPublicSettings: vi.fn(),
  getDashboardApiKeysUsage: vi.fn(),
  getAvailableGroups: vi.fn(),
  getUserGroupRates: vi.fn(),
  showError: vi.fn(),
  showSuccess: vi.fn(),
  copyToClipboard: vi.fn(),
  isCurrentStep: vi.fn(),
  nextStep: vi.fn(),
}))

const { authState, resetUsage } = vi.hoisted(() => ({ authState: { user: { role: 'user' } }, resetUsage: vi.fn() }))
const { plaza } = vi.hoisted(() => ({ plaza: vi.fn() }))
vi.mock('@/api/modelPlaza', () => ({ getModelPlaza: plaza }))

vi.mock('@/stores/auth', () => ({ useAuthStore: () => authState }))

const messages: Record<string, string> = {
  'common.actions': 'Actions',
  'common.name': 'Name',
  'common.refresh': 'Refresh',
  'common.status': 'Status',
  'keys.apiKey': 'API Key',
  'keys.allGroups': 'All Groups',
  'keys.allStatus': 'All Status',
  'keys.columnSettings': 'Column Settings',
  'keys.createKey': 'Create API Key',
  'keys.created': 'Created',
  'keys.expiresAt': 'Expires',
  'keys.group': 'Group',
  'keys.id': 'ID',
  'keys.currentConcurrency': 'Current Concurrency',
  'keys.last30Days': 'Last 30d',
  'keys.lastUsedAt': 'Last Used',
  'keys.lastUsedIP': 'Last Used IP',
  'keys.rateLimitColumn': 'Rate Limit',
  'keys.searchPlaceholder': 'Search name or key...',
  'keys.status.active': 'Active',
  'keys.status.expired': 'Expired',
  'keys.status.inactive': 'Inactive',
  'keys.status.quota_exhausted': 'Quota exhausted',
  'keys.today': 'Today',
  'keys.total': 'Total',
  'keys.usage': 'Usage',
}

vi.mock('@/api', () => ({
  keysAPI: {
    list: listKeys,
    resetDisplayUsage: (...args: unknown[]) => resetUsage(...args),
    create: vi.fn(),
    update: updateKey,
    delete: vi.fn(),
    toggleStatus: vi.fn(),
    rotate: vi.fn(),
  },
  authAPI: {
    getPublicSettings,
  },
  usageAPI: {
    getDashboardApiKeysUsage,
  },
  userGroupsAPI: {
    getAvailable: getAvailableGroups,
    getUserGroupRates,
  },
}))

vi.mock('@/stores/app', () => ({
  useAppStore: () => ({
    showError,
    showSuccess,
  }),
}))

vi.mock('@/stores/onboarding', () => ({
  useOnboardingStore: () => ({
    isCurrentStep,
    nextStep,
  }),
}))

vi.mock('@/composables/useClipboard', () => ({
  useClipboard: () => ({
    copyToClipboard,
  }),
}))

vi.mock('vue-i18n', async () => {
  const actual = await vi.importActual<typeof import('vue-i18n')>('vue-i18n')
  return {
    ...actual,
    useI18n: () => ({
      t: (key: string) => messages[key] ?? key,
    }),
  }
})

const createApiKey = (): ApiKey => ({
  id: 1,
  user_id: 1,
  key: 'sk-test-key',
  name: 'test-key',
  group_id: null,
  status: 'active',
  ip_whitelist: [],
  ip_blacklist: [],
  last_used_at: null,
  last_used_ip: null,
  quota: 0,
  quota_used: 0,
  expires_at: null,
  created_at: '2026-06-27T00:00:00Z',
  updated_at: '2026-06-27T00:00:00Z',
  current_concurrency: 3,
  rate_limit_5h: 0,
  rate_limit_1d: 0,
  rate_limit_7d: 0,
  usage_5h: 0,
  usage_1d: 0,
  usage_7d: 0,
  window_5h_start: null,
  window_1d_start: null,
  window_7d_start: null,
  reset_5h_at: null,
  reset_1d_at: null,
  reset_7d_at: null,
})

const AppLayoutStub = {
  template: '<div><slot /></div>',
}

const TablePageLayoutStub = {
  template: `
    <div>
      <slot name="filters" />
      <slot name="actions" />
      <slot name="table" />
      <slot name="pagination" />
    </div>
  `,
}

const DataTableStub = {
  name: 'DataTable',
  props: { columns: Array, data: Array, selectedKeys: Array, selectable: Boolean, loading: Boolean },
  emits: ['sort', 'update:selectedKeys'],
  template: `
    <div>
      <div data-test="columns">{{ columns.map((col) => col.key).join(',') }}</div>
      <div data-test="columns-meta">{{ JSON.stringify(columns.map((col) => ({ key: col.key, sortable: !!col.sortable }))) }}</div>
      <button data-test="sort-current-concurrency" @click="$emit('sort', 'current_concurrency', 'asc')">
        Sort Current Concurrency
      </button>
      <div v-for="row in data" :key="row.id">
        <div
          v-if="columns.some((col) => col.key === 'id')"
          data-test="key-id"
        >
          <slot name="cell-id" :value="row.id" :row="row" />
        </div>
        <slot name="cell-name" :value="row.name" :row="row" />
        <slot name="cell-status" :row="row" :value="row.status" />
        <slot name="cell-key" :value="row.key" :row="row" />
        <div data-test="key-group"><slot name="cell-group" :row="row" /></div>
        <slot name="cell-actions" :row="row" />
        <div data-test="usage"><slot name="cell-usage" :row="row" /></div>
        <div data-test="current-concurrency">
          <slot name="cell-current_concurrency" :value="row.current_concurrency" :row="row" />
        </div>
        <div data-test="usage">
          <slot name="cell-usage" :row="row" />
        </div>
        <div
          v-if="columns.some((col) => col.key === 'last_used_ip')"
          data-test="last-used-ip"
        >
          <slot name="cell-last_used_ip" :value="row.last_used_ip" :row="row" />
        </div>
      </div>
      <slot name="empty" />
    </div>
  `,
}

const SelectStub = {
  name: 'Select',
  props: ['modelValue', 'options'],
  emits: ['update:modelValue'],
  template: '<select :value="modelValue" @change="$emit(\'update:modelValue\', $event.target.value)"></select>',
}

const SearchInputStub = {
  name: 'SearchInput',
  props: ['modelValue'],
  emits: ['update:modelValue', 'search'],
  template: '<input :value="modelValue" @input="$emit(\'update:modelValue\', $event.target.value)" />',
}

const PaginationStub = {
  name: 'Pagination',
  props: ['page', 'total', 'pageSize'],
  emits: ['update:page', 'update:pageSize'],
  template: `
    <div>
      <button data-test="page-size-50" @click="$emit('update:pageSize', 50)">50</button>
      <button data-test="page-2" @click="$emit('update:page', 2)">Page 2</button>
    </div>
  `,
}

const IconStub = {
  props: ['name'],
  template: '<span data-test="icon">{{ name }}</span>',
}

const mountedViews: VueWrapper[] = []
afterEach(() => {
  for (const view of mountedViews.splice(0)) {
    if (view.exists()) view.unmount()
  }
})

const mountView = async () => {
  const wrapper = mount(KeysView, {
    attachTo: document.body,
    global: {
      stubs: {
        AppLayout: AppLayoutStub,
        TablePageLayout: TablePageLayoutStub,
        DataTable: DataTableStub,
        Pagination: PaginationStub,
        BaseDialog: {
          props: { show: Boolean, title: String },
          emits: ['close'],
          template: '<div v-if="show" role="dialog"><button data-test="close-dialog" @click="$emit(\'close\')">Close</button><slot /><slot name="footer" /></div>',
        },
        ConfirmDialog: true,
        EmptyState: true,
        Select: SelectStub,
        SearchInput: SearchInputStub,
        Icon: IconStub,
        UseKeyModal: true,
        BulkEditKeysModal: true,
        EndpointPopover: true,
        GroupBadge: true,
        GroupOptionItem: true,
      },
    },
  })
  mountedViews.push(wrapper)
  await flushPromises()
  await nextTick()
  return wrapper
}

const visibleColumnKeys = (wrapper: VueWrapper) =>
  wrapper.get('[data-test="columns"]').text().split(',').filter(Boolean)

const visibleColumnMeta = (wrapper: VueWrapper): Array<{ key: string; sortable: boolean }> =>
  JSON.parse(wrapper.get('[data-test="columns-meta"]').text())

const floatingPanel = (selector = '[data-floating-panel]') => new DOMWrapper(document.querySelector<HTMLElement>(selector)!)

const getButtonByText = (wrapper: VueWrapper | DOMWrapper<HTMLElement>, text: string) => {
  const button = wrapper.findAll('button').find((item) => item.text().includes(text))
  if (!button) {
    throw new Error(`Button not found: ${text}`)
  }
  return button
}

describe('user KeysView column settings', () => {
  it('keeps search, both filters and create actions together without reloading an identical sort', async () => {
    const wrapper = await mountView()
    expect(wrapper.get('[data-testid="key-toolbar"]').findAll('.sw-key-filter')).toHaveLength(2)
    const requests = listKeys.mock.calls.length
    wrapper.findComponent({ name:'DataTable' }).vm.$emit('sort','created_at','desc')
    await flushPromises()
    expect(listKeys).toHaveBeenCalledTimes(requests)
    wrapper.unmount()
  })

  it('prioritizes image groups and lower effective rates in the picker, then saves the chosen route order', async () => {
    const key = { ...createApiKey(), group_id: 1, group_ids: [1, 2] } as ApiKey
    listKeys.mockResolvedValueOnce({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    updateKey.mockResolvedValue({ ...key, group_id: 3, group_ids: [3, 1, 2] })
    getAvailableGroups.mockResolvedValue([
      { id: 1, name: 'Primary', platform: 'openai', rate_multiplier: 0.3 },
      { id: 2, name: 'Backup', platform: 'anthropic', rate_multiplier: 0.5 },
      { id: 3, name: 'Images', description: 'Generation', platform: 'openai', rate_multiplier: 1, subscription_type: 'standard', allow_image_generation: true, peak_rate_enabled: true, peak_start: '12:00', peak_end: '13:00', peak_rate_multiplier: 2 },
      { id: 4, name: 'Subscription', platform: 'gemini', subscription_type: 'subscription' },
      { id: 5, name: 'Domestic', platform: 'deepseek', rate_multiplier: 0.4 },
      { id: 6, name: 'Discounted text', platform: 'openai', rate_multiplier: 1.7 },
      { id: 7, name: 'Premium media', platform: 'openai', rate_multiplier: 3, allow_image_generation: true },
      { id: 8, name: 'OpenAI subscription', platform: 'openai', rate_multiplier: 0.05, subscription_type: 'subscription' },
    ])
    getPublicSettings.mockResolvedValue({ server_utc_offset: '+08:00' })
    getUserGroupRates.mockResolvedValue({ 3: 0, 6: 0.1 })

    const wrapper = await mountView()
    await wrapper.get('[data-testid="key-name-group-trigger"]').trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    expect(dialog.get('[data-test="key-group-dialog"]').text()).toContain(key.name)
    expect(dialog.attributes('width')).toBe('wide')
    expect(dialog.attributes('body-scroll')).toBe('false')
    expect(document.querySelector('[data-floating-panel]')).toBeNull()
    const save = dialog.get('[data-test="save-group-routes"]')
    expect((save.element as HTMLButtonElement).disabled).toBe(true)
    const routeOrder = () => dialog.findAll('[data-route-id]').map(row => row.attributes('data-route-id'))
    const optionIds = () => dialog.findAll('[data-group-id]').map(row => row.attributes('data-group-id'))
    const pickCategory = (provider: string) => dialog.get(`input[name="key-group-provider"][value="${provider}"]`).setValue(true)
    expect(routeOrder()).toEqual(['1', '2'])
    expect(optionIds()).toEqual(['3', '7', '6', '1', '8'])
    expect(dialog.get('[data-group-id="7"]').text()).toContain('keys.routing.imageCapable')
    await pickCategory('anthropic')
    expect(optionIds()).toEqual(['2'])
    await pickCategory('domestic')
    expect(optionIds()).toEqual(['5'])
    await pickCategory('other')
    expect(optionIds()).toEqual(['4'])
    await pickCategory('openai')
    await dialog.get('[data-test="key-group-search"]').setValue('generation')
    expect(optionIds()).toEqual(['3'])
    await dialog.get('[data-group-id="3"] [data-test="add-key-group"]').trigger('click')
    expect(routeOrder()).toEqual(['1', '2', '3'])
    expect(dialog.get('[data-group-id="3"] [data-test="key-group-added"]').exists()).toBe(true)

    await dialog.get('[data-route-id="3"] [data-test="move-key-group-up"]').trigger('click')
    expect(routeOrder()).toEqual(['1', '3', '2'])
    await dialog.get('[data-route-id="3"] [data-test="move-key-group-down"]').trigger('click')
    expect(routeOrder()).toEqual(['1', '2', '3'])
    await dialog.get('[data-route-id="3"] [data-test="show-key-group-details"]').trigger('click')
    const details = dialog.get('[data-test="key-group-details"]')
    expect(details.text()).toContain('Generation')
    expect(details.text()).toContain('0x')
    expect(details.text()).toContain('12:00-13:00 ×2 (UTC+08:00)')
    expect(details.text()).toContain('common.enabled')
    await details.get('[data-test="make-key-group-primary"]').trigger('click')
    await details.get('[data-test="back-to-key-groups"]').trigger('click')
    expect(routeOrder()).toEqual(['3', '1', '2'])
    expect(updateKey).not.toHaveBeenCalled()
    await save.trigger('click')
    await flushPromises()
    expect(updateKey.mock.calls).toEqual([[1, { group_id: 3, group_ids: [3, 1, 2] }]])
    expect(wrapper.find('[data-test="key-group-dialog"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it.each([
    [{}, 'VIP 0.18x', true],
    [{ 1: 0.15 }, '0.15x', false],
    [{ 1: 0 }, '0x', false]
  ] as const)('marks only the effective membership rate with custom rates %o', async (rates, label, discounted) => {
    const key = { ...createApiKey(), group_id: 1, group_ids: [1] } as ApiKey
    listKeys.mockResolvedValueOnce({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    getAvailableGroups.mockResolvedValue([{ id: 1, name: 'Primary', platform: 'openai', rate_multiplier: 0.2, membership_rate: 0.18 }])
    getUserGroupRates.mockResolvedValue(rates)
    const wrapper = await mountView()
    const rate = wrapper.get('[data-testid="key-route-trigger"] .sw-route-rate')
    expect(rate.text()).toBe(label)
    expect(rate.classes('sw-vip-rate')).toBe(discounted)
    wrapper.unmount()
  })

  it('summarizes the primary group and opens group management from the masked key', async () => {
    const key = { ...createApiKey(), group_id: 1, group_ids: [1, 2, 3] } as ApiKey
    listKeys.mockResolvedValueOnce({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    getAvailableGroups.mockResolvedValue([
      { id: 1, name: 'Primary', platform: 'openai', rate_multiplier: 0.3 },
      { id: 2, name: 'Backup', platform: 'anthropic', rate_multiplier: 0.5 },
      { id: 3, name: 'Overflow', platform: 'gemini', rate_multiplier: 1 },
    ])

    const wrapper = await mountView()
    const route = wrapper.get('[data-testid="key-route-trigger"]')
    expect(route.attributes('title')).toBe('1. Primary → 2. Backup → 3. Overflow')
    expect(route.text()).toContain('Primary')
    expect(route.text()).toContain('0.3x')
    expect(route.text()).toContain('+2')
    expect(route.text()).not.toContain('Backup')
    expect(route.text()).not.toContain('Overflow')
    await wrapper.get('[data-testid="copy-key"]').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith(key.key, expect.any(String))
    expect(wrapper.find('[data-test="key-group-dialog"]').exists()).toBe(false)
    await route.trigger('click')
    expect(wrapper.get('[data-test="key-group-dialog"]').findAll('[data-route-id]')).toHaveLength(3)
    wrapper.unmount()
  })

  it('keeps the draft on save failure and restores the original groups after cancel', async () => {
    const key = { ...createApiKey(), group_id: 1, group_ids: [1, 2] } as ApiKey
    listKeys.mockResolvedValue({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    updateKey.mockRejectedValueOnce(new Error('Save failed'))
    getAvailableGroups.mockResolvedValue([
      { id: 1, name: 'Primary', platform: 'openai', rate_multiplier: 0.3 },
      { id: 2, name: 'Backup', platform: 'anthropic', rate_multiplier: 0.5 },
    ])

    const wrapper = await mountView()
    const trigger = wrapper.get('[data-testid="key-route-trigger"]')
    await trigger.trigger('click')
    const dialog = wrapper.get('[role="dialog"]')
    await dialog.get('[data-route-id="1"] [data-test="remove-key-group"]').trigger('click')
    await dialog.get('[data-test="save-group-routes"]').trigger('click')
    await flushPromises()
    expect(updateKey.mock.calls).toEqual([[1, { group_id: 2, group_ids: [2] }]])
    expect(dialog.get('[role="alert"]').text()).toBe('keys.failedToChangeGroup')
    expect(dialog.find('[data-route-id="1"]').exists()).toBe(false)
    expect(dialog.find('[data-route-id="2"]').exists()).toBe(true)

    await getButtonByText(dialog, 'common.cancel').trigger('click')
    await trigger.trigger('click')
    const reopenedDialog = wrapper.get('[role="dialog"]')
    expect(reopenedDialog.find('[role="alert"]').exists()).toBe(false)
    expect(reopenedDialog.findAll('[data-route-id]').map(row => row.attributes('data-route-id'))).toEqual(['1', '2'])
    wrapper.unmount()
  })

  beforeEach(() => {
    authState.user.role = 'user'
    resetUsage.mockReset()
    localStorage.clear()

    plaza.mockReset().mockResolvedValue({ groups: [] })
    listKeys.mockReset()
    updateKey.mockReset()
    vi.mocked(keysAPI.create).mockReset()
    vi.mocked(keysAPI.toggleStatus).mockReset()
    vi.mocked(keysAPI.rotate).mockReset()
    getPublicSettings.mockReset()
    getDashboardApiKeysUsage.mockReset()
    getAvailableGroups.mockReset()
    getUserGroupRates.mockReset()
    showError.mockReset()
    showSuccess.mockReset()
    copyToClipboard.mockReset()
    isCurrentStep.mockReset()
    nextStep.mockReset()

    listKeys.mockResolvedValue({
      items: [createApiKey()],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    getPublicSettings.mockResolvedValue({})
    getDashboardApiKeysUsage.mockResolvedValue({ stats: {} })
    getAvailableGroups.mockResolvedValue([])
    getUserGroupRates.mockResolvedValue({})
    isCurrentStep.mockReturnValue(false)
  })

  it('copies the masked credential without opening a dialog and reveals it only on demand', async () => {
    copyToClipboard.mockResolvedValue(true)
    const wrapper = await mountView()
    const panel = '[data-testid="key-popover"]'
    expect(wrapper.get('[data-testid="copy-key"]').text()).not.toContain('sk-test-key')
    await wrapper.get('[data-testid="copy-key"]').trigger('click')
    expect(copyToClipboard).toHaveBeenCalledWith('sk-test-key', expect.any(String))
    expect(document.querySelector(panel)).toBeNull()
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    await wrapper.get('[data-testid="view-key"]').trigger('click')
    await flushPromises()
    const popover = floatingPanel(panel)
    expect(popover.get('code').text()).toBe('sk-test-key')
    await popover.get('[data-testid="copy-full-key"]').trigger('click')
    await flushPromises()
    expect(copyToClipboard).toHaveBeenLastCalledWith('sk-test-key', null)
    expect(popover.get('[data-testid="copy-full-key"]').classes()).toContain('copied')
    document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await nextTick()
    expect(document.querySelector(panel)).toBeNull()
  })

  it('keeps the last confirmed switch status when enabling fails', async () => {
    vi.mocked(keysAPI.toggleStatus).mockResolvedValueOnce({ ...createApiKey(), status: 'inactive' })
      .mockRejectedValueOnce(new Error('network'))
    const wrapper = await mountView()
    const toggle = wrapper.get('button[role="switch"]')
    await toggle.trigger('click')
    await flushPromises()
    expect(keysAPI.toggleStatus).toHaveBeenCalledWith(1, 'inactive')
    expect(toggle.attributes('aria-checked')).toBe('false')
    await toggle.trigger('click')
    await flushPromises()
    expect(keysAPI.toggleStatus).toHaveBeenLastCalledWith(1, 'active')
    expect(toggle.attributes('aria-checked')).toBe('false')
    expect(showError).toHaveBeenCalledOnce()
  })

  it('rotates only after confirmation and copies the replacement from the same row', async () => {
    const next = 'sk-replacement-test'
    vi.mocked(keysAPI.rotate).mockResolvedValue({ id: 1, key: next, updated_at: '2026-12-27T00:00:00Z' })
    copyToClipboard.mockResolvedValue(true)
    const wrapper = await mountView()
    const click = (testId: string) => wrapper.get(`[data-testid="${testId}"]`).trigger('click')
    await click('rotate-key')
    await click('rotate-cancel')
    expect(keysAPI.rotate).not.toHaveBeenCalled()
    await click('rotate-key')
    await click('rotate-confirm')
    await flushPromises()
    expect(keysAPI.rotate).toHaveBeenCalledOnce()
    expect(keysAPI.rotate).toHaveBeenCalledWith(1, 'sk-test-key')
    expect(wrapper.find('[data-testid="rotate-confirm"]').exists()).toBe(false)
    await click('copy-new-key')
    expect(copyToClipboard).toHaveBeenCalledWith(next, null)
    await click('rotate-cancel')
    await click('copy-key')
    expect(copyToClipboard).toHaveBeenLastCalledWith(next, expect.any(String))
  })

  it('releases the key list before the usage aggregate request finishes', async () => {
    let finishUsage: ((value: { stats: Record<number, unknown> }) => void) | undefined
    getDashboardApiKeysUsage.mockReturnValue(new Promise((resolve) => { finishUsage = resolve }))

    const wrapper = await mountView()

    expect(getDashboardApiKeysUsage).toHaveBeenCalledOnce()
    expect(wrapper.get('button[title="Refresh"]').attributes('disabled')).toBeUndefined()

    finishUsage?.({ stats: {} })
    await flushPromises()
  })

  it('imports a multi-group key into the selected native client using only models in that group', async () => {
    const groups = [
      { id: 1, name: 'Private route', platform: 'anthropic' },
      { id: 2, name: 'Primary', platform: 'deepseek' },
      { id: 3, name: 'Backup', platform: 'kimi' }
    ]
    getAvailableGroups.mockResolvedValueOnce(groups)
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), group_id: 1, group_ids: [2, 3, 1], group: groups[0] }],
      total: 1, page: 1, page_size: 20, pages: 1
    })
    plaza.mockResolvedValueOnce({ groups: [
      { ...groups[1], models: [{ name: '*' }, { name: 'asr-test' }, { name: 'deepseek-v4-flash-vision' }, { name: 'deepseek-v4-pro' }, { name: 'deepseek-v4.1-flash-1214' }] },
      { ...groups[2], models: [{ name: 'kimi-k3' }] }
    ] })
    const wrapper = await mountView()
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    try {
      await getButtonByText(wrapper, 'keys.importToCcSwitch').trigger('click')
      await flushPromises()
      expect(wrapper.get('[role="dialog"]').text()).toContain('DeepSeek Harness')
      expect(open).not.toHaveBeenCalled()
      const route = wrapper.findAllComponents({ name: 'Select' }).find(s => s.attributes('data-testid') === 'ccs-group')!
      route.vm.$emit('update:modelValue', 3)
      await flushPromises()
      expect(wrapper.get('[data-testid="ccs-confirm"]').text()).toContain('Kimi Code')
      route.vm.$emit('update:modelValue', 2)
      await flushPromises()
      await wrapper.get('[data-testid="ccs-confirm"]').trigger('click')
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('app')).toBe('dsh')
      expect(params.get('model')).toBe('deepseek-v4.1-flash-1214')
      expect(params.get('name')).not.toContain('Private route')
      expect(plaza).toHaveBeenCalledOnce()
      expect(updateKey).not.toHaveBeenCalled()
    } finally {
      open.mockRestore()
    }
  })

  it('uses the available platforms for a composite key and never defaults it to Claude', async () => {
    const group = { id: 1, name: 'Multi', platform: 'composite' }
    listKeys.mockResolvedValueOnce({ items: [{ ...createApiKey(), group_id: 1, group }], total: 1 })
    plaza.mockResolvedValueOnce({ groups: [{ ...group, models: [
      { name: 'gpt-6-sol', platform: 'openai' }, { name: 'deepseek-v4', platform: 'deepseek' }
    ] }] })
    const wrapper = await mountView()
    const open = vi.spyOn(window, 'open').mockReturnValue(null)
    try {
      await getButtonByText(wrapper, 'keys.importToCcSwitch').trigger('click')
      await flushPromises()
      expect(wrapper.find('[data-client="claude"]').exists()).toBe(false)
      await wrapper.get('[data-client="dsh"]').trigger('click')
      await wrapper.get('[data-testid="ccs-confirm"]').trigger('click')
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('app')).toBe('dsh')
      expect(params.get('model')).toBe('deepseek-v4')
    } finally {
      open.mockRestore()
    }
  })

  it.each([
    { platform: 'openai', choice: 'codexHttp', app: 'codex', webSocket: false },
    { platform: 'openai', choice: 'codexWebSocket', app: 'codex', webSocket: true },
    { platform: 'antigravity', choice: 'geminiCli', app: 'gemini', webSocket: undefined },
  ])('imports a $platform key to CC Switch after choosing $choice', async ({ platform, choice, app, webSocket }) => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), group_id: 1, group: { id: 1, name: 'Test group', platform } }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()
    const open = vi.spyOn(window, 'open').mockReturnValue(null)

    try {
      const importButton = getButtonByText(wrapper, 'keys.importToCcSwitch')
      await importButton.trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(open).not.toHaveBeenCalled()

      await importButton.trigger('click')
      await getButtonByText(wrapper, `keys.ccsClientSelect.${choice}`).trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(open).toHaveBeenCalledTimes(1)
      expect(open).toHaveBeenCalledWith(expect.stringMatching(/^ccswitch:\/\/v1\/import\?/), '_self')
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('app')).toBe(app)

      if (webSocket === undefined) {
        expect(params.get('endpoint')).toBe(`${window.location.origin}/antigravity`)
        expect(params.has('config')).toBe(false)
      } else {
        const { config } = JSON.parse(atob(params.get('config') || '')) as { config: string }
        expect(params.get('name')).toBe('OpenAI')
        const [, provider] = config.split('[model_providers.openai_relay]\n')
        expect(provider).toContain('name = "OpenAI"')
        expect(provider).toContain(`\nsupports_websockets = ${webSocket}\n`)
        expect(provider).toContain(`base_url = "${window.location.origin}"`)
        expect(provider).toContain('experimental_bearer_token = "sk-test-key"')
      }
    } finally {
      open.mockRestore()
      wrapper.unmount()
    }
  })

  it.each([
    { choice: 'claudeCode', app: 'claude' },
    { choice: 'codexHttp', app: 'codex' },
    { choice: 'geminiCli', app: 'gemini' },
  ])('imports a composite key to CC Switch as $app after choosing $choice', async ({ choice, app }) => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), group_id: 1, group: { id: 1, name: 'Composite group', platform: 'composite' } }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()
    const open = vi.spyOn(window, 'open').mockReturnValue(null)

    try {
      await getButtonByText(wrapper, 'keys.importToCcSwitch').trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
      expect(open).not.toHaveBeenCalled()
      await flushPromises()
      const dialogText = wrapper.get('[role="dialog"]').text()
      expect(dialogText).toContain('keys.ccsClientSelect.claudeCode')
      expect(dialogText).toContain('keys.ccsClientSelect.codexHttp')
      expect(dialogText).toContain('keys.ccsClientSelect.geminiCli')
      expect(dialogText).not.toContain('keys.ccsClientSelect.codexWebSocket')

      await getButtonByText(wrapper, `keys.ccsClientSelect.${choice}`).trigger('click')
      expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
      expect(open).toHaveBeenCalledTimes(1)
      const params = new URL(open.mock.calls[0][0] as string).searchParams
      expect(params.get('app')).toBe(app)

      if (app === 'claude' || app === 'gemini') {
        expect(params.get('endpoint')).toBe(window.location.origin)
        expect(params.has('config')).toBe(false)
      } else {
        const { config } = JSON.parse(atob(params.get('config') || '')) as { config: string }
        const [, provider] = config.split('[model_providers.openai_relay]\n')
        expect(provider).toContain('\nsupports_websockets = false\n')
        expect(provider).toContain(`base_url = "${window.location.origin}"`)
      }
    } finally {
      open.mockRestore()
      wrapper.unmount()
    }
  })

  it.each([
    { initialStatus: 'quota_exhausted', status: 'active', formStatus: 'active' },
    { initialStatus: 'inactive', status: 'inactive', formStatus: 'inactive' },
    { initialStatus: 'active', status: 'active', formStatus: 'inactive' },
  ] as const)('syncs quota reset from $initialStatus to $status with form status $formStatus', async ({ initialStatus, status, formStatus }) => {
    const key: ApiKey = {
      ...createApiKey(), group_id: 1, quota: 10, quota_used: 10,
      status: initialStatus,
    }
    listKeys.mockResolvedValueOnce({ items: [key], total: 1, page: 1, page_size: 20, pages: 1 })
    updateKey.mockResolvedValue({ ...key, status, quota_used: 0 })
    const wrapper = await mountView()
    await getButtonByText(wrapper, 'common.edit').trigger('click')
    await wrapper.get('[data-tour="key-form-name"]').setValue('Unsaved name')
    const statusSelect = wrapper.findAllComponents({ name: 'Select' })
      .find((select) => select.props('options').length === 2 &&
        select.props('options')[0].value === 'active')!
    statusSelect.vm.$emit('update:modelValue', 'inactive')
    await wrapper.get('button[title="keys.resetQuotaUsed"]').trigger('click')
    const confirmation = wrapper.findAllComponents({ name: 'ConfirmDialog' })
      .find((dialog) => dialog.props('title') === 'keys.resetQuotaTitle')!
    confirmation.vm.$emit('confirm')
    await flushPromises()

    expect(updateKey).toHaveBeenNthCalledWith(1, key.id, { reset_quota: true })
    expect(wrapper.findComponent({ name: 'DataTable' }).props('data')[0])
      .toMatchObject({ status, quota_used: 0 })
    expect(statusSelect.props('modelValue')).toBe(formStatus)
    expect((wrapper.get('[data-tour="key-form-name"]').element as HTMLInputElement).value)
      .toBe('Unsaved name')

    await wrapper.get('#key-form').trigger('submit')
    await flushPromises()
    expect(updateKey).toHaveBeenNthCalledWith(2, key.id, expect.objectContaining({ name: 'Unsaved name', status: formStatus }))
    wrapper.unmount()
  })

  it('uses the default API key columns with low-frequency columns hidden', async () => {
    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'status',
      'key',
      'group',
      'current_concurrency',
      'usage',
      'expires_at',
      'created_at',
      'actions',
    ])
    expect(visibleColumnKeys(wrapper)).not.toContain('rate_limit')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_at')
    expect(visibleColumnKeys(wrapper)).not.toContain('last_used_ip')
    expect(visibleColumnKeys(wrapper)).not.toContain('id')
  })

  it('opens bulk editing with only selected visible keys', async () => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    expect(table.props('selectable')).toBe(true)
    table.vm.$emit('update:selectedKeys', [1, 99])
    await nextTick()
    await wrapper.get('[data-test="bulk-edit-keys"]').trigger('click')
    const modal = wrapper.findComponent({ name: 'BulkEditKeysModal' })
    expect(modal.props('show')).toBe(true)
    expect(modal.props('selectedKeys').map((key: ApiKey) => key.id)).toEqual([1])
    wrapper.unmount()
  })

  it.each(['filter', 'page size', 'sort'])('clears selection on %s changes', async (change) => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    if (change === 'filter') {
      wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('search')
    } else if (change === 'page size') {
      await wrapper.get('[data-test="page-size-50"]').trigger('click')
    } else {
      table.vm.$emit('sort', 'created_at', 'asc')
    }
    await flushPromises()
    expect(table.props('selectedKeys')).toEqual([])
    expect(wrapper.find('[data-test="bulk-edit-keys"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('removes successful keys from the selection and refreshes the table', async () => {
    listKeys.mockResolvedValue({
      items: [createApiKey(), { ...createApiKey(), id: 2, name: 'Second' }],
      total: 2, pages: 1
    })
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1, 2])
    await nextTick()
    await wrapper.get('[data-test="bulk-edit-keys"]').trigger('click')
    wrapper.findComponent({ name: 'BulkEditKeysModal' }).vm.$emit('updated', [1])
    await flushPromises()
    expect(listKeys).toHaveBeenCalledTimes(2)
    expect(table.props('selectedKeys')).toEqual([2])
    wrapper.unmount()
  })

  it('drops keys that are no longer visible after a refresh', async () => {
    const wrapper = await mountView()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    listKeys.mockResolvedValue({ items: [], total: 0, pages: 0 })
    await wrapper.get('button[title="Refresh"]').trigger('click')
    await flushPromises()
    expect(table.props('selectedKeys')).toEqual([])
    wrapper.unmount()
  })

  it('shows a hidden column when toggled and persists the preference', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(floatingPanel(), 'Rate Limit').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('rate_limit')
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['id', 'last_used_at', 'last_used_ip'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('shows the API key ID column when toggled', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(floatingPanel(), 'ID').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('id')
    expect(wrapper.get('[data-test="key-id"]').text()).toBe('#1')
    expect(visibleColumnMeta(wrapper).find((column) => column.key === 'id')?.sortable).toBe(true)
  })

  it('shows the last used IP column when toggled', async () => {
    listKeys.mockResolvedValueOnce({
      items: [{ ...createApiKey(), last_used_ip: '203.0.113.10' }],
      total: 1,
      page: 1,
      page_size: 20,
      pages: 1,
    })
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await getButtonByText(floatingPanel(), 'Last Used IP').trigger('click')
    await nextTick()

    expect(visibleColumnKeys(wrapper)).toContain('last_used_ip')
    expect(wrapper.get('[data-test="last-used-ip"]').text()).toBe('203.0.113.10')
  })

  it('restores column preferences from localStorage on mount', async () => {
    localStorage.setItem('api-key-hidden-columns', JSON.stringify(['group', 'created_at']))
    localStorage.setItem('api-key-column-settings-version', '1')

    const wrapper = await mountView()

    expect(visibleColumnKeys(wrapper)).toEqual([
      'name',
      'status',
      'key',
      'current_concurrency',
      'usage',
      'rate_limit',
      'expires_at',
      'last_used_at',
      'actions',
    ])
    expect(localStorage.getItem('api-key-hidden-columns')).toBe(
      JSON.stringify(['group', 'created_at', 'last_used_ip', 'id'])
    )
    expect(localStorage.getItem('api-key-column-settings-version')).toBe('3')
  })

  it('does not include always-visible columns in the toggleable menu', async () => {
    const wrapper = await mountView()

    await wrapper.get('button[title="Column Settings"]').trigger('click')
    await nextTick()

    const columnMenuText = floatingPanel().text()
    expect(columnMenuText).toContain('API Key')
    expect(columnMenuText).toContain('ID')
    expect(columnMenuText).toContain('Current Concurrency')
    expect(columnMenuText).toContain('Rate Limit')
    expect(columnMenuText).toContain('Last Used IP')
    expect(columnMenuText).not.toContain('Name')
    expect(columnMenuText).not.toContain('Actions')
  })

  it('renders the current concurrency value', async () => {
    const wrapper = await mountView()

    expect(wrapper.get('[data-test="current-concurrency"]').text()).toBe('3')
  })

  it('marks current concurrency as sortable', async () => {
    const wrapper = await mountView()

    const currentConcurrencyColumn = visibleColumnMeta(wrapper).find(
      (column) => column.key === 'current_concurrency'
    )
    expect(currentConcurrencyColumn?.sortable).toBe(true)
  })

  it.each([
    { key: 'current_concurrency', order: 'asc' },
    { key: 'group', order: 'asc' },
    { key: 'group', order: 'desc' },
  ] as const)('keeps filters and resets pagination and selection when sorting $key $order', async ({ key, order }) => {
    getAvailableGroups.mockResolvedValue([{ id: 42, name: 'OpenAI' }])
    const wrapper = await mountView()

    await wrapper.get('[data-test="page-size-50"]').trigger('click')
    await flushPromises()

    await wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('update:modelValue', 'target')
    await wrapper.findComponent({ name: 'SearchInput' }).vm.$emit('search')
    await flushPromises()

    const selects = wrapper.findAllComponents({ name: 'Select' })
    await selects[0].vm.$emit('update:modelValue', 42)
    await flushPromises()
    await selects[1].vm.$emit('update:modelValue', 'active')
    await flushPromises()

    await wrapper.get('[data-test="page-2"]').trigger('click')
    await flushPromises()
    const table = wrapper.findComponent({ name: 'DataTable' })
    table.vm.$emit('update:selectedKeys', [1])
    await nextTick()
    expect(table.props('selectedKeys')).toEqual([1])
    expect(visibleColumnMeta(wrapper).find((column) => column.key === key)?.sortable).toBe(true)
    listKeys.mockClear()

    table.vm.$emit('sort', key, order)
    await flushPromises()

    expect(table.props('selectedKeys')).toEqual([])
    expect(listKeys).toHaveBeenLastCalledWith(
      1,
      50,
      {
        search: 'target',
        status: 'active',
        group_id: 42,
        sort_by: key,
        sort_order: order,
      },
      expect.objectContaining({ signal: expect.any(AbortSignal) })
    )
  })

  describe('create provider selection', () => {
    const platforms = ['anthropic', 'openai', 'kimi', 'zhipu', 'deepseek', 'minimax', 'gemini', 'grok', 'antigravity', 'composite', 'opencode_go', 'typesafe']
    const availableGroups = platforms.map((platform, index) => ({
      id: index + 1,
      // Deliberately ambiguous names: classification must follow the platform.
      name: `Shared group ${index + 1}`,
      platform,
      rate_multiplier: 1,
      subscription_type: 'standard',
    }))
    const groupSelect = (wrapper: VueWrapper) => wrapper.findComponent('[data-tour="key-form-group"]')
    const optionIds = (wrapper: VueWrapper) => groupSelect(wrapper).props('options').map((option: { value: number }) => option.value)
    const chooseProvider = (wrapper: VueWrapper, value: string) => wrapper.get(`input[name="key-provider"][value="${value}"]`).setValue()
    const openCreate = async () => {
      const wrapper = await mountView()
      await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
      return wrapper
    }

    beforeEach(() => {
      getAvailableGroups.mockResolvedValue(availableGroups)
    })

    it('classifies all configured platforms and retains the complete table filter', async () => {
      const wrapper = await openCreate()
      expect(wrapper.findAll('input[name="key-provider"]')).toHaveLength(4)
      expect(optionIds(wrapper)).toEqual([1])
      await chooseProvider(wrapper, 'openai')
      expect(optionIds(wrapper)).toEqual([2])
      await chooseProvider(wrapper, 'domestic')
      expect(optionIds(wrapper)).toEqual([3, 4, 5, 6])
      await chooseProvider(wrapper, 'other')
      expect(optionIds(wrapper)).toEqual([7, 8, 9, 10, 11, 12])
      expect(wrapper.findAllComponents({ name: 'Select' })[0].props('options')).toHaveLength(14)
    })

    it('retains cross-provider routes in selection order and submits their priority', async () => {
      const wrapper = await openCreate()
      await wrapper.get('[data-tour="key-form-name"]').setValue('My key')
      await groupSelect(wrapper).vm.$emit('update:modelValue', [1])
      await chooseProvider(wrapper, 'openai')
      expect(groupSelect(wrapper).props('modelValue')).toEqual([1])
      await groupSelect(wrapper).vm.$emit('update:modelValue', [1, 2])
      vi.mocked(keysAPI.create).mockResolvedValue({ ...createApiKey(), group_id: 1, group_ids: [1, 2] })
      await wrapper.get('#key-form').trigger('submit')
      await flushPromises()
      expect(keysAPI.create).toHaveBeenCalledOnce()
      expect(vi.mocked(keysAPI.create).mock.calls[0].slice(0, 2)).toEqual(['My key', 1])
      expect(vi.mocked(keysAPI.create).mock.calls[0][8]).toEqual([1, 2])
    })

    it('defaults to a provider with available groups and disables empty categories', async () => {
      getAvailableGroups.mockResolvedValue([availableGroups[5]])
      const wrapper = await openCreate()
      expect(wrapper.get<HTMLInputElement>('input[value="domestic"]').element.checked).toBe(true)
      expect(wrapper.get<HTMLInputElement>('input[value="anthropic"]').element.disabled).toBe(true)
      expect(optionIds(wrapper)).toEqual([6])
    })

    it('shows the empty state when no groups are available', async () => {
      getAvailableGroups.mockResolvedValue([])
      const wrapper = await openCreate()
      expect(wrapper.get('[data-tour="key-form-provider"]').text()).toContain('common.noGroupsAvailable')
      expect(optionIds(wrapper)).toEqual([])
      expect(wrapper.findAll<HTMLInputElement>('input[name="key-provider"]').every((input) => input.element.disabled)).toBe(true)
    })

    it('selects an available provider when groups arrive after opening', async () => {
      let resolveGroups!: (value: typeof availableGroups) => void
      getAvailableGroups.mockReturnValue(new Promise((resolve) => { resolveGroups = resolve }))
      const wrapper = await openCreate()
      resolveGroups([availableGroups[1]])
      await flushPromises()
      expect(wrapper.get<HTMLInputElement>('input[value="openai"]').element.checked).toBe(true)
      expect(optionIds(wrapper)).toEqual([2])
    })

    it('resets provider and group when reopening create, and preserves edit options', async () => {
      const wrapper = await openCreate()
      await chooseProvider(wrapper, 'domestic')
      await groupSelect(wrapper).vm.$emit('update:modelValue', [5])
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      await wrapper.get('[data-tour="keys-create-btn"]').trigger('click')
      expect(optionIds(wrapper)).toEqual([1])
      expect(groupSelect(wrapper).props('modelValue')).toEqual([])
      await wrapper.get('[data-test="close-dialog"]').trigger('click')
      await getButtonByText(wrapper, 'common.edit').trigger('click')
      expect(wrapper.find('[data-tour="key-form-provider"]').exists()).toBe(false)
      expect(optionIds(wrapper)).toHaveLength(12)
    })
  })

  describe('usage stats loading', () => {
    it('renders the key list without waiting for slow usage stats', async () => {
      let resolveUsage!: (value: { stats: Record<string, unknown> }) => void
      getDashboardApiKeysUsage.mockReturnValue(new Promise((resolve) => { resolveUsage = resolve }))
      const wrapper = await mountView()

      const table = wrapper.findComponent({ name: 'DataTable' })
      expect(table.props('loading')).toBe(false)
      expect(table.props('data')).toHaveLength(1)
      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(true)

      resolveUsage({
        stats: { 1: { api_key_id: 1, today_actual_cost: 0.5, last_30_days_actual_cost: 6.75, total_actual_cost: 12.25 } },
      })
      await flushPromises()
      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
      const usage = wrapper.get('[data-test="usage"]').text()
      expect(usage).toMatch(/Today:\s*\$0\.5000/)
      expect(usage).toMatch(/Last 30d:\s*\$6\.7500/)
      expect(usage).toMatch(/Total:\s*\$12\.2500/)
    })

    it('stops showing usage placeholders when the usage request fails', async () => {
      const consoleError = vi.spyOn(console, 'error').mockImplementation(() => {})
      getDashboardApiKeysUsage.mockRejectedValue(new Error('timeout'))
      const wrapper = await mountView()

      expect(wrapper.find('[data-test="usage-pending"]').exists()).toBe(false)
      const usage = () => wrapper.get('[data-test="usage"]').text()
      expect(usage()).not.toContain('$')
      expect(usage()).toContain('—')

      getDashboardApiKeysUsage.mockResolvedValueOnce({
        stats: { 1: { api_key_id: 1, today_actual_cost: 0, last_30_days_actual_cost: 0, total_actual_cost: 12 } },
      })
      await wrapper.get('button[title="Refresh"]').trigger('click')
      await flushPromises()
      expect(usage()).toMatch(/Today:\s*\$0\.0000/)
      expect(usage()).toMatch(/Last 30d:\s*\$0\.0000/)
      expect(usage()).toMatch(/Total:\s*\$12\.0000/)

      await wrapper.get('button[title="Refresh"]').trigger('click')
      await flushPromises()
      expect(usage()).not.toContain('$')
      consoleError.mockRestore()
    })
  })
})


describe('administrator usage display reset', () => {
  it('does not show reset actions to ordinary users', async () => {
    authState.user.role = 'user'
    listKeys.mockResolvedValue({ items: [createApiKey()], total: 1, pages: 1, page: 1, page_size: 10 })
    const wrapper = await mountView()
    expect(wrapper.find('[data-testid="reset-today-usage-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="reset-total-usage-1"]').exists()).toBe(false)
    wrapper.unmount()
  })
  it('requires confirmation and posts only the chosen statistic', async () => {
    authState.user.role = 'admin'
    listKeys.mockResolvedValue({ items: [createApiKey()], total: 1, pages: 1, page: 1, page_size: 10 })
    resetUsage.mockResolvedValue(undefined)
    const wrapper = await mountView()
    await wrapper.get('[data-testid="reset-total-usage-1"]').trigger('click')
    expect(resetUsage).not.toHaveBeenCalled()
    const dialog = wrapper.findAllComponents({ name: 'ConfirmDialog' }).find(d => d.props('show') && String(d.props('title')).includes('resetTotalUsage'))!
    expect(dialog).toBeTruthy()
    dialog.vm.$emit('confirm')
    await flushPromises()
    expect(resetUsage).toHaveBeenCalledWith(1, 'total')
    expect(updateKey).not.toHaveBeenCalledWith(1, { reset_quota: true })
    wrapper.unmount()
  })
})
