import { describe, expect, it, vi } from 'vitest'
import { mount, type DOMWrapper } from '@vue/test-utils'
import { modelRate } from '../modelCards'
import ModelPlazaContent from '../ModelPlazaContent.vue'
import PlazaGroupSection from '../PlazaGroupSection.vue'
import type { ModelPlazaGroup, ModelPlazaResponse, PlazaModel } from '@/api/modelPlaza'
import type { UserSupportedModelPricing } from '@/api/channels'

vi.mock('vue-i18n', async () => ({
  ...await vi.importActual<typeof import('vue-i18n')>('vue-i18n'),
  useI18n: () => ({ t: (key: string) => key })
}))
vi.mock('@/stores/auth', () => ({ useAuthStore: () => ({ isAuthenticated: true }) }))
vi.mock('@/composables/useClipboard', () => ({ useClipboard: () => ({ copied: false, copyToClipboard: vi.fn() }) }))

function model(name: string, pricing: Partial<UserSupportedModelPricing> = {}): PlazaModel {
  return {
    name, platform: 'openai', official_pricing: null,
    pricing: { billing_mode: 'token', input_price: 0.000002, output_price: 0.000008, cache_write_price: null, cache_read_price: 0.0000002, image_input_price: null, image_output_price: null, per_request_price: null, intervals: [], ...pricing }
  }
}

function group(id: number, overrides: Partial<ModelPlazaGroup> = {}): ModelPlazaGroup {
  return {
    id, name: `Group ${id}`, description: '', platform: 'openai', subscription_type: 'standard',
    rate_multiplier: 0.3, peak_rate_enabled: false, peak_start: '', peak_end: '', peak_rate_multiplier: 1,
    is_exclusive: false, image_rate_independent: false, image_rate_multiplier: 1,
    video_rate_independent: false, video_rate_multiplier: 1, long_context_pricing_enabled: true,
    models: ['gpt-6.1-sol', 'gpt-5.6-sol'].map(name => model(name)),
    ...overrides
  }
}

function render(groups: ModelPlazaGroup[], description = '') {
  return mount(ModelPlazaContent, {
    props: { response: { groups, description } satisfies ModelPlazaResponse, loading: false },
    global: {
      stubs: {
        BaseDialog: { props: ['show', 'title'], template: '<div v-if="show" role="dialog"><slot /></div>' },
        PlazaGroupSection: true,
        Teleport: true
      }
    }
  })
}

async function openPicker(picker: DOMWrapper<Element>) {
  await picker.get('button').trigger('click')
  return picker.findAll('[role="option"]')
}

async function pickOption(picker: DOMWrapper<Element>, name: string) {
  const options = await openPicker(picker)
  const option = options.find(item => item.text() === name || item.text().startsWith(`${name} ·`))
  expect(option).toBeDefined()
  await option!.trigger('click')
}

describe('Model Plaza cards and filters', () => {
  it('shows RMB on the actual home-page cards for CNY models, including group switches', async () => {
    const nativeModels = [
      { name: 'deepseek-v4.1-flash-1017', platform: 'deepseek', input: 1e-6, output: 4e-6, cache: 2e-8 },
      { name: 'kimi-k3', platform: 'kimi', input: 20e-6, output: 100e-6, cache: 2e-6 },
      { name: 'glm-5.3', platform: 'zhipu', input: 8e-6, output: 28e-6, cache: 2e-6 },
      { name: 'mimo-v2.6-flash', platform: 'mimo', input: 1e-6, output: 2e-6, cache: 0.02e-6 }
    ].map(item => ({
      ...model(item.name, { input_price: item.input, output_price: item.output, cache_read_price: item.cache }),
      platform: item.platform,
      official_pricing: { currency: 'CNY' as const, input_price: item.input, output_price: item.output, cache_write_price: null, cache_read_price: item.cache }
    }))
    const wrapper = render([
      group(1, { platform: 'composite', rate_multiplier: 0.2, models: [...nativeModels, model('gpt-6.1-sol')] }),
      group(2, { platform: 'deepseek', rate_multiplier: 0.3, models: [nativeModels[0]!] })
    ])
    try {
      for (const item of nativeModels) {
        const card = wrapper.get(`[data-model="${item.name}"]`)
        expect(card.text()).toContain('modelPlaza.table.unitPerMillionCny')
        expect(card.text()).not.toContain('$')
        for (const price of ['input', 'output', 'cache']) {
          expect(card.get(`[data-test="model-${price}-price"]`).text()).toMatch(/^¥/)
        }
      }
      const deepseek = wrapper.get('[data-model="deepseek-v4.1-flash-1017"]')
      expect(deepseek.get('[data-test="model-input-price"]').text()).toBe('¥0.20')
      expect(deepseek.get('[data-test="model-output-price"]').text()).toBe('¥0.80')
      expect(deepseek.get('[data-test="model-cache-price"]').text()).toBe('¥0.004')
      await pickOption(deepseek.get('[data-test="model-group-select"]'), 'Group 2')
      expect(deepseek.get('[data-test="model-input-price"]').text()).toBe('¥0.30')
      expect(deepseek.text()).not.toContain('$')
      const usd = wrapper.get('[data-model="gpt-6.1-sol"]')
      expect(usd.get('[data-test="model-input-price"]').text()).toBe('$0.40')
      expect(usd.text()).not.toContain('¥')
    } finally {
      wrapper.unmount()
    }
  })

  it('filters exact model chips locally and restores all choices without a fetch', async () => {
    const wrapper = render([group(1, { models: [model('gpt-6'), model('gpt-6-luna')] }), group(2, { models: [model('gpt-6')] })])
    const chip = wrapper.get('button[title="gpt-6"]')
    expect(chip.get('small').text()).toBe('2')
    await chip.trigger('click')
    expect(wrapper.findAll('[data-test="plaza-model-card"]').map(c => c.attributes('data-model'))).toEqual(['gpt-6'])
    await wrapper.get('.plaza-search input').setValue('luna')
    expect(wrapper.get('[data-test="plaza-model-card"]').attributes('data-model')).toBe('gpt-6-luna')
    await wrapper.get('[data-test="plaza-reset"]').trigger('click')
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(2)
    expect(wrapper.emitted('refresh')).toBeUndefined()
  })

  it('labels the private route as 路由中转 in the plaza', () => {
    const wrapper = render([group(1, { models: [{ ...model('aggregate-model'), platform: 'route_relay' }] })])
    expect(wrapper.text()).toContain('路由中转')
    expect(wrapper.text()).not.toContain('ShareLLM')
  })

  it('filters concrete models inside composite groups and resets a removed group', async () => {
    const wrapper = render([group(1, { platform: 'composite', models: [model('gpt-6.1-sol'), { ...model('claude-opus-5-5'), platform: 'anthropic' }] })])
    await wrapper.get('[data-brand="anthropic"]').trigger('click')
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(1)
    expect(wrapper.find('[data-test="plaza-model-card"]').attributes('data-model')).toBe('claude-opus-5-5')
    expect(wrapper.get('[data-model="claude-opus-5-5"] svg.model-icon path').attributes('d')).toMatch(/^M4\.709 15\.955/)
    expect(wrapper.get('[data-model="claude-opus-5-5"] [data-test="model-group-select"] img').attributes('src')).toContain('composite.png')
    await pickOption(wrapper.get('.plaza-group-filter'), 'Group 1')
    await wrapper.setProps({ response: { groups: [group(2)], description: '' } })
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(2)
  })

  it('classifies Nano Banana aliases as images while preserving token pricing', async () => {
    const names = ['nano-banana-3', 'gemini-nano-banana-3', 'models/gemini-nano-banana-3-preview']
    const models = [...names, 'gemini-flash', 'banana-chat'].map(name => ({ ...model(name), platform: 'gemini' }))
    const wrapper = render([group(1, { platform: 'gemini', models })])
    await wrapper.get('[data-kind="image"]').trigger('click')
    const cards = wrapper.findAll('[data-test="plaza-model-card"]')
    expect(cards.map(card => card.attributes('data-model')).sort()).toEqual([...names].sort())
    for (const card of cards) expect(card.find('[data-test="model-input-price"]').exists()).toBe(true)
    await wrapper.get('[data-kind="chat"]').trigger('click')
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(2)
  })

  it('finds image capability even when the model is billed by token', async () => {
    const wrapper = render([group(1, { models: [model('gpt-6.1-sol'), model('gpt-image-2.6'), model('gpt-4o-realtime-preview')] })])
    await wrapper.get('[data-kind="image"]').trigger('click')
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(1)
    expect(wrapper.get('[data-test="plaza-model-card"]').attributes('data-model')).toBe('gpt-image-2.6')
    await wrapper.get('[data-kind="audio"]').trigger('click')
    expect(wrapper.get('[data-test="plaza-model-card"]').attributes('data-model')).toBe('gpt-4o-realtime-preview')
  })
  it('shows each model once, switches groups and opens only that model with selected prices', async () => {
    const wrapper = render([group(1), group(2, { rate_multiplier: 0.25, models: [model('gpt-6.1-sol', { input_price: 0.000004 })] })])
    const cards = wrapper.findAll('[data-test="plaza-model-card"]')
    expect(cards).toHaveLength(2)
    const card = wrapper.find('[data-model="gpt-6.1-sol"]')
    const picker = card.get('[data-test="model-group-select"]')
    expect(card.find('[data-test="model-input-price"]').text()).toBe('$1.00')
    expect(card.find('[data-test="model-output-price"]').text()).toBe('$2.00')
    expect(card.find('[data-test="model-cache-price"]').text()).toBe('$0.05')
    const options = await openPicker(picker)
    expect(options.map(option => option.text())).toEqual(['Group 2 · 0.25×', 'Group 1 · 0.3×'])
    await options[1]!.trigger('click')
    expect(card.find('[data-test="model-input-price"]').text()).toBe('$0.60')
    expect(card.find('[data-test="model-output-price"]').text()).toBe('$2.40')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    await card.find('button').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    await picker.get('button').trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(false)
    await picker.get('button').trigger('click')
    expect(wrapper.find('table').exists()).toBe(false)
    await card.trigger('click')
    expect(wrapper.find('[role="dialog"]').exists()).toBe(true)
    expect(wrapper.findComponent(PlazaGroupSection).props('group').id).toBe(1)
    expect(wrapper.findComponent(PlazaGroupSection).props('group').models.map((m: PlazaModel) => m.name)).toEqual(['gpt-6.1-sol'])
  })

  it('searches models and limits in-card choices to the groups returned by the server', async () => {
    const wrapper = render([group(1), group(2, { models: [{ name: 'gpt-image-2', platform: 'openai', pricing: null, official_pricing: null }] })])
    await wrapper.find('input').setValue('  GPT-6.1  ')
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(1)
    expect(wrapper.find('[data-test="plaza-model-card"]').text()).not.toContain('gpt-5.6-sol')
    const picker = wrapper.get('[data-test="model-group-select"]')
    expect((await openPicker(picker)).map(option => option.text())).toEqual(['Group 1 · 0.3×'])
    await picker.get('button').trigger('click')
    await wrapper.find('input').setValue('unknown-model')
    expect(wrapper.text()).toContain('modelPlaza.noSearchResult')
  })

  it('filters the full catalog by billing mode', async () => {
    const wrapper = render([group(1, { models: [
      model('gpt-6.1-sol'),
      model('gpt-image-2', { billing_mode: 'image', per_request_price: 0.05 }),
    ] })])

    await pickOption(wrapper.get('[data-test="plaza-mode-filter"]'), 'modelPlaza.filters.image')

    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(1)
    expect(wrapper.find('[data-test="plaza-model-card"]').attributes('data-model')).toBe('gpt-image-2')
  })

  it('combines filters, removes unavailable choices and resets rates after refresh', async () => {
    const wrapper = render([group(1), group(2, { rate_multiplier: 0.25 })])
    const rateFilter = wrapper.get('[data-test="plaza-rate-filter"]')
    await pickOption(rateFilter, '0.25×')
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(2)
    const picker = wrapper.get('[data-test="model-group-select"]')
    expect((await openPicker(picker)).map(option => option.text())).toEqual(['Group 2 · 0.25×'])
    await picker.get('button').trigger('click')
    await pickOption(wrapper.get('.plaza-group-filter'), 'Group 2')
    await wrapper.setProps({ response: { groups: [group(2)], description: '' } })
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(2)
    expect(rateFilter.get('button').text()).toBe('modelPlaza.cards.allRates')
    const options = await openPicker(rateFilter)
    expect(options[0]?.attributes('aria-selected')).toBe('true')
  })

  it('honors zero personal rates and falls back safely when a selected group disappears', async () => {
    const wrapper = render([group(1), group(2, { user_rate_multiplier: 0 })])
    const card = wrapper.find('[data-model="gpt-6.1-sol"]')
    const picker = card.get('[data-test="model-group-select"] button')
    expect(picker.text()).toContain('Group 2 · 0×')
    expect(card.find('[data-test="model-input-price"]').text()).toBe('$0.00')
    await wrapper.setProps({ response: { groups: [group(1)], description: '' } })
    expect(picker.text()).toContain('Group 1 · 0.3×')
    expect(card.find('[data-test="model-input-price"]').text()).toBe('$0.60')
  })

  it('uses image and video independent rates, including a free media rate', async () => {
    const wrapper = render([group(1, { user_rate_multiplier: 0, image_rate_independent: true, image_rate_multiplier: 2, video_rate_independent: true, video_rate_multiplier: 0,
      models: [model('gpt-image-2', { billing_mode: 'image', per_request_price: 0.05 }), model('video-model', { billing_mode: 'video', per_request_price: 1 })] })])
    expect(wrapper.find('[data-model="gpt-image-2"] [data-test="model-request-price"]').text()).toContain('$0.10')
    expect(wrapper.find('[data-model="video-model"] [data-test="model-request-price"]').text()).toContain('$0.00')
  })

  it('resolves relative tier prices and discloses variable prices instead of presenting one final price', () => {
    const wrapper = render([group(1, { models: [model('gpt-6.1-sol', { intervals: [
      { min_tokens: 200000, max_tokens: null, input_price: null, output_price: null, cache_write_price: null, cache_read_price: null, per_request_price: null, input_multiplier: 4 },
      { min_tokens: 0, max_tokens: 200000, input_price: null, output_price: null, cache_write_price: null, cache_read_price: null, per_request_price: null, input_multiplier: 2, output_multiplier: 1.5 }
    ] })] })])
    expect(wrapper.find('[data-test="model-input-price"]').text()).toBe('$1.20')
    expect(wrapper.find('[data-test="model-output-price"]').text()).toBe('$3.60')
    expect(wrapper.find('[data-test="plaza-model-card"]').text()).toContain('modelPlaza.cards.variablePricing')
  })

  it('shows missing prices honestly and preserves separate providers with the same model name', () => {
    const wrapper = render([group(1, { models: [{ name: 'custom', platform: 'openai', pricing: null, official_pricing: null }, { name: 'custom', platform: 'gemini', pricing: null, official_pricing: null }] })])
    expect(wrapper.findAll('[data-test="plaza-model-card"]')).toHaveLength(2)
    expect(wrapper.find('[data-test="model-input-price"]').text()).toBe('-')
    expect(wrapper.text()).toContain('modelPlaza.detail.noPricing')
  })

  it('sanitizes configured Markdown and counts models once across groups', () => {
    const wrapper = render([group(1), group(2)], '<img src="x" onerror="alert(1)"><script>alert(1)</script>')
    expect(wrapper.find('[data-test="plaza-summary"]').findAll('dd').map(dd => dd.text())).toEqual(['2', '2'])
    expect(wrapper.find('.plaza-description').html()).not.toContain('onerror')
    expect(wrapper.find('.plaza-description').find('script').exists()).toBe(false)
  })
})

it('uses membership prices only on eligible token models and preserves negotiated prices', () => {
  const g = group(1, { membership_rate: 0.18 })
  expect(modelRate({group: g, model: model('gpt-6-sol')})).toBe(0.18)
  expect(modelRate({group: g, model: model('gpt-image-2')})).toBe(0.3)
  expect(modelRate({group: g, model: model('tts', {billing_mode:'per_request'})})).toBe(0.3)
  expect(modelRate({group: {...g, user_rate_multiplier: 0.22}, model: model('gpt-6-sol')})).toBe(0.22)
})
