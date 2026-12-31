import { createSharedComposable } from '@vueuse/core'
import { computed, ref, watch } from 'vue'
import { payoutAPI, type PayoutCounts } from '@/api/affiliatePayout'

// The persistent sidebar and the review page share one request and one snapshot.
export const usePayoutReview = createSharedComposable(() => {
  const counts = ref<PayoutCounts>({ pending: 0, awaiting_me: 0 })
  const hasPayouts = computed(() => counts.value.pending > 0 || counts.value.awaiting_me > 0)
  let active = false
  let request: AbortController | undefined

  async function refresh(force = false) {
    if (!active || document.hidden || (request && !force)) return
    request?.abort()
    const current = new AbortController()
    request = current
    try {
      const data = await payoutAPI.counts(current.signal)
      if (!current.signal.aborted) counts.value = data
    } catch {
      // A temporary failure must not clear an outstanding payment reminder.
    } finally {
      if (request === current) request = undefined
    }
  }

  function pollFor(adminId: () => number | undefined) {
    watch(adminId, (id, _, onCleanup) => {
      if (!id) return
      active = true
      const update = () => void refresh()
      update()
      const timer = window.setInterval(update, 30_000)
      window.addEventListener('focus', update)
      document.addEventListener('visibilitychange', update)
      onCleanup(() => {
        active = false
        window.clearInterval(timer)
        window.removeEventListener('focus', update)
        document.removeEventListener('visibilitychange', update)
        request?.abort()
        request = undefined
        counts.value = { pending: 0, awaiting_me: 0 }
      })
    }, { immediate: true })
  }
  return { counts, hasPayouts, refresh, pollFor }
})
