import { afterEach, describe, expect, it, vi } from 'vitest'
import { loadAdminCatalog, resetPlatformCatalog } from '../platformCatalog'

const catalog = { platforms: [], composite_precedence: [] }
afterEach(() => {
  resetPlatformCatalog()
  vi.useRealTimers()
})

describe('private platform catalog', () => {
  it('shares requests for one admin, then expires, resets and isolates other admins', async () => {
    vi.useFakeTimers()
    const fetch = vi.fn().mockResolvedValue(catalog)
    await Promise.all([loadAdminCatalog(1, fetch), loadAdminCatalog(1, fetch)])
    await loadAdminCatalog(1, fetch)
    expect(fetch).toHaveBeenCalledOnce()
    vi.advanceTimersByTime(300001)
    await loadAdminCatalog(1, fetch)
    await loadAdminCatalog(2, fetch)
    resetPlatformCatalog()
    await loadAdminCatalog(2, fetch)
    expect(fetch).toHaveBeenCalledTimes(4)
  })

  it('discards late responses from a previous session and retries failures', async () => {
    const late = loadAdminCatalog(1, () => Promise.resolve(catalog))
    resetPlatformCatalog()
    await expect(late).rejects.toThrow('session changed')
    const fetch = vi.fn().mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(catalog)
    await expect(loadAdminCatalog(1, fetch)).rejects.toThrow('offline')
    await expect(loadAdminCatalog(1, fetch)).resolves.toBe(catalog)
    expect(fetch).toHaveBeenCalledTimes(2)
  })
})
