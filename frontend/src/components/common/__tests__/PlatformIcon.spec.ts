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
    expect(icon.get('img').attributes('src')).toContain('/platform-logos/composite.png')
    await icon.setProps({ platform: 'ollama_cloud' })
    expect(icon.get('svg path').attributes('d')).toMatch(/^M7\.905/)
  })

  it('uses the Anthropic mark for the group and a sunburst for the Claude model', async () => {
    const group = mount(PlatformIcon, { props: { platform: 'anthropic' } })
    expect(group.get('img').attributes('src')).toContain('/platform-logos/anthropic.svg')

    const model = mount(ModelIcon, { props: { model: 'claude-opus-5-5', size: '20px' } })
    expect(model.get('svg').attributes('width')).toBe('20px')
    expect(model.get('svg path').attributes('d')).toMatch(/^M4\.709 15\.955/)
    expect(model.get('svg path').attributes('fill')).toBe('#D97706')

    await group.setProps({ platform: 'composite' })
    expect(group.get('img').attributes('src')).toContain('/platform-logos/composite.png')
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
