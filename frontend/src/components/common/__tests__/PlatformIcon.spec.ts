import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vitest'
import ModelIcon from '../ModelIcon.vue'
import PlatformIcon from '../PlatformIcon.vue'
import ProviderIcon from '@/components/user/monitor/ProviderIcon.vue'

describe('provider logos', () => {
  it('loads the extracted asset using the platform ID and requested size', async () => {
    const icon = mount(PlatformIcon, { props: { platform: 'mimo', size: 'lg' } })
    expect(icon.get('img').attributes('src')).toContain('/platform-logos/mimo.svg')
    expect(icon.get('img').attributes('alt')).toBe('')
    expect(icon.get('img').classes()).toContain('w-5')

    await icon.setProps({ platform: 'antigravity' })
    expect(icon.find('img').exists()).toBe(false)
    expect(icon.get('svg path').attributes('d')).toMatch(/^M19\.35 10\.04/)
    await icon.setProps({ platform: 'route_relay' })
    expect(icon.find('img').exists()).toBe(false)
    expect(icon.get('svg path').attributes('d')).toMatch(/^M12 2C6\.48/)
  })

  it('shares the provider marks with model families and keeps other model icons', async () => {
    const icon = mount(ModelIcon, { props: { model: 'moonshot-v1', size: '20px' } })
    const mark = icon.get<HTMLImageElement>('img')
    expect(mark.attributes('src')).toContain('/platform-logos/kimi.svg')
    expect(mark.element.style.width).toBe('20px')

    await icon.setProps({ model: 'mistral-small' })
    expect(icon.find('img').exists()).toBe(false)
    expect(icon.get('svg path').exists()).toBe(true)
  })

  it('shares monitor marks while keeping the original unknown-provider fallback', async () => {
    const icon = mount(ProviderIcon, { props: { provider: 'gemini', size: 18 } })
    const mark = icon.get<HTMLImageElement>('img')
    expect(mark.attributes('src')).toContain('/platform-logos/gemini.svg')
    expect(mark.element.style.height).toBe('18px')

    await icon.setProps({ provider: 'unlisted' })
    expect(icon.find('img').exists()).toBe(false)
    expect(icon.text()).toBe('U')
  })
})
