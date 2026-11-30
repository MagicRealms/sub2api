import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent, h } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import GatewayErrorMessageEditor from '../GatewayErrorMessageEditor.vue'

const { getMessages, updateMessage } = vi.hoisted(() => ({ getMessages: vi.fn(), updateMessage: vi.fn() }))
vi.mock('@/api/admin/settings', () => ({
  settingsAPI: { getGatewayErrorMessages: getMessages, updateGatewayErrorMessage: updateMessage },
}))
vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

function render() {
  return mount(GatewayErrorMessageEditor, { global: { stubs: {
    BaseDialog: { props: ['show'], template: '<div v-if="show"><slot /><slot name="footer" /></div>' },
    Select: defineComponent({
      props: ['modelValue', 'options', 'disabled'], emits: ['update:modelValue'],
      setup: (props, { emit }) => () => h('select', {
        value: props.modelValue, disabled: props.disabled,
        onChange: (event: Event) => emit('update:modelValue', (event.target as HTMLSelectElement).value),
      }, props.options.map((item: { value: string; label: string }) => h('option', { value: item.value }, item.label))),
    }),
  } } })
}

beforeEach(() => {
  vi.resetAllMocks()
  getMessages.mockResolvedValue({
    max_length: 240,
    items: [
      { reason: 'INSUFFICIENT_BALANCE', default_message: '默认余额不足提示', message: '' },
      { reason: 'service_busy', default_message: '默认服务繁忙提示', message: '自定义繁忙提示' },
    ],
  })
  updateMessage.mockImplementation(async (reason: string, message: string) => ({ reason, message }))
})

describe('client error message settings', () => {
  it('loads on open and saves or restores one reason at a time', async () => {
    const wrapper = render()
    expect(getMessages).not.toHaveBeenCalled()
    await wrapper.get('button').trigger('click')
    await flushPromises()
    const message = wrapper.get('textarea')
    const button = (key: string) => wrapper.findAll('button').find(button => button.text() === key)!
    expect(message.attributes('placeholder')).toBe('默认余额不足提示')
    await message.setValue('请先充值。')
    await wrapper.get('select').setValue('service_busy')
    expect((message.element as HTMLTextAreaElement).value).toBe('自定义繁忙提示')
    await button('admin.settings.gatewayErrors.restoreDefault').trigger('click')
    await button('common.save').trigger('click')
    await flushPromises()
    expect(updateMessage).toHaveBeenLastCalledWith('service_busy', '')
    await wrapper.get('select').setValue('INSUFFICIENT_BALANCE')
    expect((message.element as HTMLTextAreaElement).value).toBe('请先充值。')
    await button('common.save').trigger('click')
    await flushPromises()
    expect(updateMessage).toHaveBeenLastCalledWith('INSUFFICIENT_BALANCE', '请先充值。')
    expect(wrapper.get('[role="status"]').text()).toBe('admin.settings.gatewayErrors.saved')
    wrapper.unmount()
  })
})
