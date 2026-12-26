import { nextTick, onBeforeUnmount, onMounted, ref, watch, type Ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { warmSidebarRoute } from '@/composables/useRoutePrefetch'

export function useSidebarNavigation(nav: Ref<HTMLElement | null>) {
  const router = useRouter()
  const route = useRoute()
  const indicator = ref<HTMLElement | null>(null)
  let hoverTimer: number | undefined
  let pending: HTMLAnchorElement | null = null
  let resize: ResizeObserver | undefined
  let links: MutationObserver | undefined
  let removeAfter: (() => void) | undefined
  let removeError: (() => void) | undefined

  function move() {
    const root = nav.value
    const bar = indicator.value
    if (!root || !bar) return
    const link = pending || root.querySelector<HTMLElement>('.sidebar-link-active')
    if (!link?.offsetHeight) {
      root.removeAttribute('data-highlight')
      return
    }
    const bounds = root.getBoundingClientRect()
    const target = link.getBoundingClientRect()
    // Coordinates are in the scrollable nav, including indented child items.
    const left = target.left - bounds.left
    const top = target.top - bounds.top + root.scrollTop
    bar.style.transform = `translate3d(${left}px, ${top}px, 0)`
    bar.style.width = target.width + 'px'
    bar.style.height = target.height + 'px'
    root.setAttribute('data-highlight', '')
  }

  function settle() {
    pending = null
    void nextTick(move)
  }
  function cancelHover(event?: PointerEvent) {
    if (event?.target instanceof Element && event.relatedTarget instanceof Node &&
      event.target.closest('a.sidebar-link')?.contains(event.relatedTarget)) return
    window.clearTimeout(hoverTimer)
  }
  function handleIntent(event: Event) {
    const link = event.target instanceof Element ? event.target.closest<HTMLAnchorElement>('a.sidebar-link') : null
    if (!link || link.origin !== location.origin || link.target === '_blank') return
    if (event instanceof MouseEvent && (event.button > 0 || event.ctrlKey || event.metaKey || event.altKey || event.shiftKey)) return
    if (event instanceof MouseEvent && event.relatedTarget instanceof Node && link.contains(event.relatedTarget)) return
    cancelHover()
    if (event.type === 'pointerover') {
      hoverTimer = window.setTimeout(() => warmSidebarRoute(router, link.pathname), 65)
      return
    }
    warmSidebarRoute(router, link.pathname)
    if (event.type === 'click') {
      pending = link
      move()
    }
  }

  watch(() => route.fullPath, settle, { flush: 'post' })
  onMounted(() => {
    move()
    // Account for feature-gated links and expanded groups changing the layout.
    if (nav.value && typeof ResizeObserver !== 'undefined') {
      resize = new ResizeObserver(move)
      resize.observe(nav.value)
      nav.value.querySelectorAll('.sidebar-section').forEach(section => resize?.observe(section))
    }
    // Access checks can insert a link above the current item while removing
    // another further down, leaving the section's measured size unchanged.
    if (nav.value && typeof MutationObserver !== 'undefined') {
      links = new MutationObserver(move)
      links.observe(nav.value, { childList: true, subtree: true })
    }
    removeAfter = router.afterEach?.((to, _from, failure) => {
      if (failure && pending?.pathname === to.path) settle()
    })
    removeError = router.onError?.(settle)
  })
  onBeforeUnmount(() => {
    cancelHover()
    resize?.disconnect()
    links?.disconnect()
    removeAfter?.()
    removeError?.()
  })
  return { indicator, handleIntent, cancelHover }
}
