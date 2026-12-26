<template>
  <Teleport to="body">
    <div class="notifications" aria-live="polite" aria-relevant="additions">
      <TransitionGroup name="notice">
        <div
          v-for="toast in toasts"
          :key="toast.id"
          class="notification"
          :class="'notice-' + toast.type"
          :role="toast.type === 'error' ? 'alert' : 'status'"
        >
          <div class="notice-body">
            <div class="flex min-w-0 items-center gap-3">
              <div class="notice-icon">
                <Icon :name="getToastIconName(toast.type)" size="md" aria-hidden="true" />
              </div>

              <!-- Content -->
              <div class="min-w-0 flex-1">
                <p v-if="toast.title" class="text-sm font-semibold text-gray-900 dark:text-white">
                  {{ toast.title }}
                </p>
                <p
                  :class="[
                    'text-sm leading-relaxed',
                    toast.title
                      ? 'mt-1 text-gray-600 dark:text-gray-300'
                      : 'text-gray-900 dark:text-white'
                  ]"
                >
                  {{ toast.message }}
                </p>
              </div>

              <!-- Close button -->
              <button
                @click="removeToast(toast.id)"
                class="-m-1 flex-shrink-0 rounded p-1 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:text-gray-500 dark:hover:bg-dark-700 dark:hover:text-gray-300"
                :aria-label="t('common.close')"
              >
                <Icon name="x" size="sm" />
              </button>
            </div>
          </div>

          <div v-if="toast.duration" class="toast-progress" :style="{ animationDuration: toast.duration + 'ms' }"></div>
        </div>
      </TransitionGroup>
    </div>
  </Teleport>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'

const appStore = useAppStore()
const { t } = useI18n()

const toasts = computed(() => appStore.toasts)

const getToastIconName = (type: string): 'checkCircle' | 'xCircle' | 'exclamationTriangle' | 'infoCircle' => {
  switch (type) {
    case 'success':
      return 'checkCircle'
    case 'error':
      return 'xCircle'
    case 'warning':
      return 'exclamationTriangle'
    case 'info':
    default:
      return 'infoCircle'
  }
}

const removeToast = (id: string) => {
  appStore.hideToast(id)
}
</script>

<style scoped>
.notifications {
  position: fixed;
  z-index: 9999;
  top: max(18px, env(safe-area-inset-top));
  left: 50%;
  transform: translateX(-50%);
  width: max-content;
  max-width: min(450px, calc(100vw - 24px));
  pointer-events: none;
  display: flex;
  flex-direction: column;
  gap: 9px;
  align-items: center;
}
.notification {
  --tone: #388be3;
  pointer-events: auto;
  max-width: 100%;
  position: relative;
  overflow: hidden;
  border: 1px solid color-mix(in srgb, var(--tone) 22%, var(--sw-line));
  border-radius: 15px;
  background: var(--sw-solid);
  box-shadow: 0 12px 36px #183d6220, 0 2px 6px #183d620c;
  overflow-wrap: anywhere;
}
.notice-success { --tone: #04a778 }
.notice-error { --tone: #e45461 }
.notice-warning { --tone: #de8615 }
.notice-body { padding: 11px 14px 11px 12px }
.notice-icon { width: 28px; height: 28px; display: grid; place-items: center; flex: none; color: var(--tone); background: color-mix(in srgb, var(--tone) 11%, transparent); border-radius: 50% }
.toast-progress { height: 2px; width: 100%; background: var(--tone); opacity: .55; transform-origin: left; animation: shrink linear forwards }
@keyframes shrink { to { transform: scaleX(0) } }
@media (prefers-reduced-motion: no-preference) {
  .notice-enter-active,.notice-move { transition: opacity .16s, transform .27s cubic-bezier(.2,.94,.33,1.18) }
  .notice-leave-active { transition: opacity .14s ease, transform .14s ease }
  .notice-enter-from,.notice-leave-to { opacity: 0; transform: translateY(-10px) scale(.96) }
  .notice-enter-active .notice-icon { animation: appear .27s ease-out }
  @keyframes appear { from { transform: scale(.65) } }
}
@media (prefers-reduced-motion: reduce) {
  .toast-progress { animation: none }
}
</style>
