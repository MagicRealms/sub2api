<template>
  <div ref="anchor" class="key-credential">
    <button
      type="button" class="key-chip" data-testid="copy-key"
      :class="{ copied }" :disabled="disabled" :title="t('keys.copyToClipboard')"
      :aria-label="t('keys.copyNamed', { name })"
      @click.stop="copy(false)"
    >
      <code>{{ masked }}</code>
      <Icon :name="copied ? 'check' : 'copy'" size="sm" />
    </button>
    <button
      ref="eye" type="button" class="key-eye" data-testid="view-key"
      :aria-expanded="open" aria-haspopup="dialog" :disabled="disabled"
      :title="open ? t('keys.hideKey') : t('keys.viewKey')"
      :aria-label="open ? t('keys.hideKey') : t('keys.viewKey')"
      @click.stop="open = !open"
    >
      <Icon :name="open ? 'eyeOff' : 'eye'" size="sm" />
    </button>
    <Teleport to="body">
      <section
        v-if="open" ref="panel" class="key-popover" role="dialog"
        :aria-label="t('keys.fullKey')" data-testid="key-popover"
        :style="position"
      >
        <header>
          <Icon name="key" size="sm" /> {{ t('keys.fullKey') }}
          <button type="button" class="key-eye" :aria-label="t('common.close')" @click="close(true)">
            <Icon name="x" size="sm" />
          </button>
        </header>
        <code dir="ltr" tabindex="0" translate="no">{{ secret }}</code>
        <button
          class="key-full-copy" :class="{ copied }" type="button"
          data-testid="copy-full-key" aria-live="polite" @click="copy(true)"
        >
          <Icon :name="copied ? 'check' : 'copy'" size="sm" />
          {{ copied ? t('common.copiedToClipboard') : t('keys.copyFull') }}
        </button>
      </section>
    </Teleport>
  </div>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch, onBeforeUnmount, type CSSProperties } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import { maskApiKey } from '@/utils/maskApiKey'

const props = defineProps<{ secret: string; name: string; disabled?: boolean }>()
const { t } = useI18n()
const { copyToClipboard } = useClipboard()
const anchor = ref<HTMLElement>()
const eye = ref<HTMLButtonElement>()
const panel = ref<HTMLElement>()
const open = ref(false)
const copied = ref(false)
const position = ref<CSSProperties>({ visibility: 'hidden' })
const masked = computed(() => {
  const value = props.secret.replace(/^sk-/, '')
  return value.length > 12 ? value.slice(0, 4) + '****...**' + value.slice(-4) : maskApiKey(value)
})
let reset: ReturnType<typeof setTimeout> | undefined

async function copy(inPanel: boolean) {
  const value = props.secret
  if (!value || props.disabled || !(await copyToClipboard(value, inPanel ? null : t('common.copiedToClipboard')))) return
  if (value !== props.secret || !anchor.value) return
  clearTimeout(reset)
  copied.value = true
  reset = setTimeout(() => { copied.value = false }, 1800)
}
function close(restoreFocus = false) {
  open.value = false
  if (restoreFocus) eye.value?.focus({ preventScroll: true })
}
function dismissOutside(event: Event) {
  const node = event.target as Node
  if (!panel.value?.contains(node) && !anchor.value?.contains(node)) close()
}
function escape(event: KeyboardEvent) {
  if (event.key === 'Escape') close(true)
}
function place() {
  if (!eye.value || !panel.value) return
  const box = eye.value.getBoundingClientRect()
  const { offsetWidth: width, offsetHeight: height } = panel.value
  if (box.bottom < 0 || box.top > innerHeight || box.right < 0 || box.left > innerWidth) return close()
  const below = box.bottom + 8
  position.value = {
    left: Math.max(10, Math.min(box.left, innerWidth - width - 10)) + 'px',
    top: Math.max(10, below + height <= innerHeight - 10 ? below : box.top - height - 8) + 'px'
  }
}
watch(open, async (visible, _, cleanup) => {
  if (!visible) return
  position.value = { visibility: 'hidden' }
  copied.value = false
  document.addEventListener('pointerdown', dismissOutside, true)
  document.addEventListener('focusin', dismissOutside)
  document.addEventListener('keydown', escape)
  window.addEventListener('scroll', place, true)
  window.addEventListener('resize', place)
  cleanup(() => {
    document.removeEventListener('pointerdown', dismissOutside, true)
    document.removeEventListener('focusin', dismissOutside)
    document.removeEventListener('keydown', escape)
    window.removeEventListener('scroll', place, true)
    window.removeEventListener('resize', place)
  })
  await nextTick()
  place()
  panel.value?.querySelector('button')?.focus({ preventScroll: true })
})
watch(() => [props.secret, props.disabled], () => { close(); copied.value = false })
onBeforeUnmount(() => clearTimeout(reset))
</script>

<style scoped>
.key-credential,.key-chip,.key-eye,.key-popover header,.key-full-copy {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
}
.key-chip,.key-popover code {
  background: color-mix(in srgb,var(--sw-sky) 4%,var(--sw-solid));
  border: 1px solid var(--sw-line);
  color: var(--sw-ink);
  border-radius: 7px;
  padding: 6px 9px;
  font: 500 13px/1.4 ui-monospace,SFMono-Regular,Consolas,monospace;
  letter-spacing: .02em;
}
.key-chip svg { width: 14px; color: var(--sw-muted) }
.key-chip:hover { border-color: #6aa8ef; color: #3483d3 }
.key-eye { border-radius: 7px; width: 28px; height: 28px; color: var(--sw-muted) }
.key-eye:hover,.key-eye[aria-expanded=true],.key-full-copy:hover { background: #578cc317; color: var(--sw-ink) }
button { transition: background-color .16s, color .16s, border-color .16s, transform .16s }
button:disabled { opacity: .55; cursor: wait }
button:focus-visible { outline: 2px solid var(--sw-sky); outline-offset: 2px }
.key-popover {
  position: fixed;
  z-index: 151;
  width: min(450px,calc(100vw - 20px));
  max-height: calc(100dvh - 20px);
  overflow: auto;
  padding: 9px 14px 8px;
  border: 1px solid var(--sw-line);
  border-radius: 14px;
  background: var(--sw-solid);
  color: var(--sw-ink);
  box-shadow: 0 14px 44px #162f531f,0 2px 6px #2536500d;
  font-size: 14px;
}
.key-popover header { display: flex; justify-content: start; font-weight: 600; padding-bottom: 9px; border-bottom: 1px solid var(--sw-line) }
.key-popover header button { margin-left: auto }
.key-popover code {
  display: block; overflow-x: auto; white-space: pre; user-select: all;
  margin: 14px 0 6px; padding: 12px; scrollbar-width: thin;
}
.key-full-copy { width: 100%; border-radius: 7px; min-height: 35px; font-weight: 500 }
button.copied,button.copied:hover { color: #008965 }
button.copied svg { color: inherit }
.dark button.copied,.dark button.copied:hover { color: #34d8ab }
@media (prefers-reduced-motion:no-preference) {
  button:active:not(:disabled) { transform: scale(.96) }
  .key-popover { animation: key-in .16s ease-out }
  @keyframes key-in { from { transform: translateY(4px); opacity: 0 } }
}
@media (max-width: 767px) {
  .key-eye { width: 36px; height: 36px }
  .key-chip { min-height: 36px }
}
</style>
