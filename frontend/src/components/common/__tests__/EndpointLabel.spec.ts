import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import EndpointLabel from '../EndpointLabel.vue'

vi.mock('vue-i18n', () => ({ useI18n: () => ({ t: (key: string) => key }) }))

describe('EndpointLabel', () => {
  it.each([
    ['/v1/responses', 'responses'],
    ['/v1/responses/compact', 'responses/compact'],
    ['/api/v1/chat/completions/', 'chat/completions'],
    ['/v1/messages', 'messages'],
    ['/v1beta/models/sample:generateContent', 'generateContent'],
    ['https://example.test/v1/images/generations', 'images/generations'],
    [null, '—']
  ])('shortens %s without reducing the original title', (inbound, name) => {
    const w = mount(EndpointLabel, { props: { inbound } })
    expect(w.text()).toBe(name)
    if (inbound) expect(w.attributes('title')).toContain(inbound)
  })
  it('shows a single operation with distinct routes kept in the tooltip', () => {
    const w = mount(EndpointLabel, { props: { inbound: '/v1/responses', upstream: '/v1/chat/completions' } })
    expect(w.text()).toBe('responses')
    expect(w.attributes('title')).toContain('/v1/chat/completions')
  })
})
