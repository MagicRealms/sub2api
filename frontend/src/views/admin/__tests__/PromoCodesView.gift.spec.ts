import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PromoCodesView from '../PromoCodesView.vue'

const { create, showError } = vi.hoisted(() => ({ create: vi.fn(), showError: vi.fn() }))
vi.mock('@/api/admin', () => ({
  adminAPI: {
    promo: {
      create,
      list: async () => ({
        items: [{ id: 1, is_gift: true, used_count: 1 }, { id: 2, is_gift: false, used_count: 0 }],
        total: 2
      })
    }
  }
}))
vi.mock('@/stores/app', () => ({ useAppStore: () => ({ showSuccess: vi.fn(), showError }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copyToClipboard: vi.fn() }) }))
vi.mock('vue-i18n', async (original) => ({
  ...await original<typeof import('vue-i18n')>(),
  useI18n: () => ({ t: (key: string) => key })
}))

function render() {
  return mount(PromoCodesView, {
    global: {
      stubs: {
        AppLayout: { template: '<div><slot /></div>' },
        TablePageLayout: { template: '<div><slot name="filters"/><slot name="table"/></div>' },
        DataTable: {
          props: ['data'],
          template: '<div v-for="row in data" :key="row.id" :id="\'row-\'+row.id"><slot name="cell-actions" :row="row"/></div>'
        },
        BaseDialog: { props: ['show'], template: '<div v-if="show"><slot/><slot name="footer"/></div>' },
        ConfirmDialog: true,
        Pagination: true,
        Icon: true,
        Select: true
      }
    }
  })
}

describe('Custom balance gifts', () => {
  beforeEach(() => { vi.clearAllMocks() })

  it('creates a shared named code and resets the registration form', async () => {
    const wrapper = render()
    const button = (key: string) => wrapper.findAll('button').find(b => b.text() === 'admin.promo.' + key)!
    await button('createGift').trigger('click')
    expect(wrapper.text()).toContain('admin.promo.giftHint')
    await wrapper.get('#new-promo-code').setValue(' 圣诞节快乐 ')
    const [amount, limit] = wrapper.findAll('input[type=number]')
    await amount.setValue(2.5)
    await limit.setValue(30)
    expect(wrapper.text()).toContain('admin.promo.giftBudget')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(create).toHaveBeenCalledWith(expect.objectContaining({
      is_gift: true, code: '圣诞节快乐', bonus_amount: 2.5, max_uses: 30
    }))
    await button('createCode').trigger('click')
    expect(wrapper.text()).not.toContain('admin.promo.giftHint')
    await wrapper.get('form').trigger('submit')
    expect(create).toHaveBeenLastCalledWith(expect.objectContaining({ is_gift: false, code: undefined }))
  })

  it('keeps registration links and delete actions off claimed gift rows', async () => {
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('#row-1').find('[title="admin.promo.copyRegisterLink"]').exists()).toBe(false)
    expect(wrapper.get('#row-1').find('[title="common.delete"]').exists()).toBe(false)
    expect(wrapper.get('#row-2').find('[title="admin.promo.copyRegisterLink"]').exists()).toBe(true)
    expect(wrapper.get('#row-1').find('[title="admin.promo.viewUsages"]').exists()).toBe(true)
  })

  it('rejects a blank gift and explains a duplicate code without closing the form', async () => {
    const wrapper = render()
    await wrapper.findAll('button').find(b => b.text() === 'admin.promo.createGift')!.trigger('click')
    await wrapper.get('#new-promo-code').setValue('   ')
    await wrapper.get('form').trigger('submit')
    expect(create).not.toHaveBeenCalled()
    expect(showError).toHaveBeenCalledWith('admin.promo.invalidGift')
    create.mockRejectedValueOnce({ reason: 'PROMO_CODE_EXISTS' })
    await wrapper.get('#new-promo-code').setValue('平安夜')
    await wrapper.get('form').trigger('submit')
    await flushPromises()
    expect(showError).toHaveBeenCalledWith('admin.promo.codeExists')
    expect(wrapper.find('form').exists()).toBe(true)
  })
})
