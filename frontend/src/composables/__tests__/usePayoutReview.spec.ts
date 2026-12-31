import { effectScope, nextTick, ref } from 'vue'
import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { payoutAPI } from '@/api/affiliatePayout'
import { usePayoutReview } from '../usePayoutReview'

vi.mock('@/api/affiliatePayout', () => ({ payoutAPI: { counts: vi.fn() } }))
const fetchCounts = vi.mocked(payoutAPI.counts)
const open = { pending: 2, awaiting_me: 1 }
const cleared = { pending: 0, awaiting_me: 0 }

describe('payout reminders', () => {
  let scope: ReturnType<typeof effectScope>
  beforeEach(() => {
    scope = effectScope()
    vi.useFakeTimers({ toFake: ['setInterval', 'clearInterval'] })
    vi.spyOn(document, 'hidden', 'get').mockReturnValue(false)
    fetchCounts.mockReset().mockResolvedValue(open)
  })
  afterEach(() => {
    scope.stop()
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('polls only for a visible admin, refreshes on return and clears on logout', async () => {
    const id = ref<number>()
    const review = scope.run(() => {
      const sidebar = usePayoutReview()
      sidebar.pollFor(() => id.value)
      return usePayoutReview()
    })!
    vi.advanceTimersByTime(30_000)
    expect(fetchCounts).not.toHaveBeenCalled()
    id.value = 3
    await flushPromises()
    expect(review.counts.value).toEqual(open)
    const hidden = vi.spyOn(document, 'hidden', 'get').mockReturnValue(true)
    vi.advanceTimersByTime(60_000)
    expect(fetchCounts).toHaveBeenCalledTimes(1)
    hidden.mockReturnValue(false)
    fetchCounts.mockRejectedValueOnce(new Error('offline'))
    document.dispatchEvent(new Event('visibilitychange'))
    await flushPromises()
    expect(fetchCounts).toHaveBeenCalledTimes(2)
    expect(review.counts.value).toEqual(open)
    vi.advanceTimersByTime(30_000)
    await flushPromises()
    expect(fetchCounts).toHaveBeenCalledTimes(3)
    id.value = undefined
    await nextTick()
    expect(review.hasPayouts.value).toBe(false)
    window.dispatchEvent(new Event('focus'))
    vi.advanceTimersByTime(60_000)
    expect(fetchCounts).toHaveBeenCalledTimes(3)
  })

  it('ignores late responses after review, account change and unmount', async () => {
    const id = ref(3)
    let finish!: (counts: typeof open) => void
    fetchCounts.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    const review = scope.run(() => {
      const sidebar = usePayoutReview()
      sidebar.pollFor(() => id.value)
      return usePayoutReview()
    })!
    await review.refresh()
    expect(fetchCounts).toHaveBeenCalledTimes(1)
    fetchCounts.mockResolvedValueOnce(cleared)
    await review.refresh(true)
    expect(fetchCounts.mock.calls[0][0].aborted).toBe(true)
    finish(open)
    await flushPromises()
    expect(review.counts.value).toEqual(cleared)
    await review.refresh()
    expect(review.hasPayouts.value).toBe(true)
    fetchCounts.mockImplementationOnce(() => new Promise(resolve => { finish = resolve }))
    id.value = 4
    await nextTick()
    expect(review.counts.value).toEqual(cleared)
    scope.stop()
    finish(open)
    await flushPromises()
    expect(review.counts.value).toEqual(cleared)
    expect(vi.getTimerCount()).toBe(0)
  })
})
