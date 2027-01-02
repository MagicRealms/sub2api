import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { nextTick, reactive } from 'vue'
import { VueDraggable } from 'vue-draggable-plus'
import RulesEditor from './RulesEditor.vue'
import { preset, type CatalogGroup } from './rules'

function setup() {
  const catalog: CatalogGroup[] = ['GPT-Plus', 'GPT-Pro', 'DeepSeek-企业满血'].map((name, i) => ({
    id: i + 1, name, rate_multiplier: 0.2 + i, status: 'active', subscription_type: 'standard', is_exclusive: false
  }))
  const rules = reactive(preset(catalog))
  const wrapper = mount(RulesEditor, {
    props: { modelValue: rules, catalog, busy: false },
    global: { plugins: [createI18n({ legacy: false, locale: 'zh' })], stubs: { Select: true, Icon: true } }
  })
  const control = (label: string) => wrapper.get('button[aria-label="' + label + '"]')
  const order = () => wrapper.findAll('tbody tr').map(row => Number(row.attributes('data-group-id')))
  return { wrapper, rules, control, order }
}

describe('Membership discount order', () => {
  it('moves a whole offer with unsaved prices and respects the first and last positions', async () => {
    const { wrapper, rules, control, order } = setup()
    await wrapper.get('input[aria-label="GPT-Pro 底价倍率"]').setValue('0.04')
    await wrapper.get('[data-testid="discount-2-4"]').setValue('18')
    const offer = rules.groups[1]
    await control('上移 GPT-Pro').trigger('click')
    expect(order()).toEqual([2, 1, 3])
    expect(control('上移 GPT-Pro').attributes('disabled')).toBeDefined()
    expect(rules.groups[0]).toBe(offer)
    expect(offer).toEqual({ group_id: 2, floor: 0.04, discounts: [2, 3, 4, 5, 18] })
    await control('下移 GPT-Pro').trigger('click')
    await control('下移 GPT-Pro').trigger('click')
    expect(order()).toEqual([1, 3, 2])
    expect(control('下移 GPT-Pro').attributes('disabled')).toBeDefined()
    expect(rules.groups[2]).toBe(offer)
  })

  it('uses the drag order in the draft and still removes the correct group', async () => {
    const { wrapper, rules, control, order } = setup()
    const drag = wrapper.getComponent(VueDraggable)
    expect(drag.props('handle')).toBe('.v-order-grip')
    drag.vm.$emit('update:modelValue', [...rules.groups].reverse())
    await nextTick()
    expect(order()).toEqual([3, 2, 1])
    await control('移除 GPT-Plus').trigger('click')
    expect(rules.groups.map(o => o.group_id)).toEqual([3, 2])
    expect(order()).toEqual([3, 2])
  })

  it('disables sorting during a save and when there is only one group', async () => {
    const { wrapper, rules, control, order } = setup()
    await wrapper.setProps({ busy: true })
    expect(wrapper.getComponent(VueDraggable).props('disabled')).toBe(true)
    await control('下移 GPT-Plus').trigger('click')
    expect(order()).toEqual([1, 2, 3])
    await wrapper.setProps({ busy: false })
    expect(wrapper.getComponent(VueDraggable).props('disabled')).toBe(false)
    rules.groups.splice(1)
    await nextTick()
    expect(wrapper.getComponent(VueDraggable).props('disabled')).toBe(true)
    expect(control('上移 GPT-Plus').attributes('disabled')).toBeDefined()
    expect(control('下移 GPT-Plus').attributes('disabled')).toBeDefined()
  })
})

it('keeps one period enabled and restores the rolling default with both enabled', async () => {
  const { wrapper, rules } = setup()
  await wrapper.get('[data-testid="enable-rolling"]').trigger('click')
  expect(rules.enabled_cycles).toEqual(['month'])
  expect(rules.cycle).toBe('month')
  expect(wrapper.get('[data-testid="enable-month"]').attributes('disabled')).toBeDefined()
  await wrapper.get('[data-testid="enable-rolling"]').trigger('click')
  expect(rules.enabled_cycles).toEqual(['rolling','month'])
  expect(rules.cycle).toBe('rolling')
})
