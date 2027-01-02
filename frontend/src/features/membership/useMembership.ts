import { createSharedComposable } from '@vueuse/core'
import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { apiClient } from '@/api/client'
import { useAuthStore } from '@/stores/auth'
import { dashboardDate } from '@/utils/dashboardTime'
import type { Membership } from './rules'

// The header and the current page share one authenticated snapshot. Never
// persist account-specific deposits, tiers or rates in browser storage.
const useSnapshot = createSharedComposable(() => {
  const auth = useAuthStore()
  const profiles = ref(0)
  const loaded = ref(false)
  const membership = shallowRef<Membership>({})
  const customer = computed(() => auth.user?.role === 'user')
  const owner = computed(() => {
    const user = auth.user
    if (!user?.id || auth.isSimpleMode || !(customer.value || (profiles.value && user.role === 'admin'))) return
    return user.role + '/' + user.id
  })
  const view = computed(() => membership.value.live ?? membership.value.preview)
  const live = computed(() => customer.value && !!membership.value.live)
  const effectiveConcurrency = computed(() => {
    const base = auth.user?.concurrency ?? 0
    const plan = membership.value.live
    if (!live.value || !plan || base <= 0) return base
    return Math.max(base, plan.levels[plan.tier - 1]?.concurrency ?? 0)
  })
  let request: AbortController | undefined
  let lastUpdate = 0

  async function refresh(force = false) {
    if (!owner.value || (!force && (request || Date.now() - lastUpdate < 30_000))) return
    request?.abort()
    const current = new AbortController()
    request = current
    try {
      const { data } = await apiClient.get<Membership>('/user/membership', { signal: current.signal })
      if (current.signal.aborted) return
      membership.value = data ?? {}
      loaded.value = true
      lastUpdate = Date.now()
    } catch {
      // An unavailable membership service should never block other pages.
      if (!current.signal.aborted) membership.value = {}
    } finally {
      if (request === current) request = undefined
    }
  }

  watch(owner, (key, _, cleanup) => {
    membership.value = {}
    loaded.value = false
    lastUpdate = 0
    if (!key) return
    let day = dashboardDate()
    const resume = () => {
      if (document.hidden) return
      const today = dashboardDate()
      const rollover = day !== today
      day = today
      const next = membership.value.live?.next_switch_at
      const unlocked = next && Date.parse(next) <= Date.now()
      if (rollover || unlocked || Date.now() - lastUpdate >= 300_000) void refresh(rollover)
    }
    const timer = window.setInterval(resume, 30_000)
    const focus = () => { if (!document.hidden) void refresh() }
    window.addEventListener('focus', focus)
    document.addEventListener('visibilitychange', resume)
    void refresh()
    cleanup(() => {
      window.clearInterval(timer)
      window.removeEventListener('focus', focus)
      document.removeEventListener('visibilitychange', resume)
      request?.abort()
      request = undefined
    })
  }, { immediate: true, flush: 'sync' })

  return { profiles, membership, loaded, view, live, customer, effectiveConcurrency, refresh }
})

export function useMembership(profile = false) {
  const { profiles, membership, loaded, view, live, customer, effectiveConcurrency, refresh } = useSnapshot()
  if (profile) {
    profiles.value++
    onScopeDispose(() => { profiles.value-- })
  }
  void refresh()
  return { membership, loaded, view, live, customer, effectiveConcurrency, refresh }
}
