import { describe, it, expect } from 'vitest'
import { defaultPreference, effectiveGroupIDs, linkedTargets } from '@/api/linkedGroups'
import { buildCcSwitchImportDeeplink } from '@/utils/ccswitchImport'

const links = [1, 2].map(group_id => ({ group_id, image_group_id: 3, luna_group_id: 4, luna_ready: true, catalog_models: ['gpt-6.3-astra'] }))

describe('linked group presentation', () => {
  it('keeps manual route order and deduplicates inherited targets', () => {
    expect(effectiveGroupIDs([3, 2, 1], { links, preferences: {} }, 9)).toEqual([3, 2, 1, 4])
    expect(linkedTargets([1, 2], links)).toHaveLength(2)
    expect(linkedTargets([1, 3, 4], links)).toHaveLength(0)
  })
  it('does not count pending or disabled links or suppress manual choices', () => {
    const settings = { links: links.map(l => ({ ...l, luna_ready: false })), preferences: { 9: { ...defaultPreference(), disable_image: true } } }
    expect(effectiveGroupIDs([1], settings, 9)).toEqual([1])
    expect(effectiveGroupIDs([1, 3], settings, 9)).toEqual([1, 3])
    expect(effectiveGroupIDs([1], settings, 10)).toEqual([1, 3])
  })
  it('uses the selected catalog model for Codex imports', () => {
    const uri = buildCcSwitchImportDeeplink({ baseUrl: 'https://example.com', platform: 'openai', providerName: 'Example', apiKey: 'local-test', clientType: 'codex-http', defaultModel: 'gpt-6.3-astra', usageScript: '' })
    expect(new URL(uri).searchParams.get('model')).toBe('gpt-6.3-astra')
  })
})
