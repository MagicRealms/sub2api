<template>
  <component :is="authStore.isAuthenticated ? AppLayout : 'div'" class="min-h-screen bg-slate-50 dark:bg-dark-950">
    <header v-if="!authStore.isAuthenticated" class="border-b border-slate-200 bg-white dark:border-dark-800 dark:bg-dark-900">
      <div class="cc-guide-shell flex items-center justify-between gap-3 py-4">
        <RouterLink to="/home" class="flex min-w-0 items-center gap-2.5 font-semibold text-slate-900 dark:text-white">
          <img :src="siteLogo || '/logo.svg'" alt="" class="h-9 w-9 rounded-xl object-contain" />
          <span class="truncate">{{ appStore.siteName }}</span>
        </RouterLink>
        <div class="flex items-center gap-3">
          <LocaleSwitcher />
          <RouterLink :to="{ path: '/login', query: { redirect: '/guide' } }" class="btn btn-primary text-sm">{{ t('usageGuide.login') }}</RouterLink>
        </div>
      </div>
    </header>

    <main class="cc-guide-shell space-y-6 py-6 sm:py-9" aria-labelledby="cc-guide-title">
      <section class="cc-guide-hero">
        <div class="cc-guide-hero-copy">
          <span class="cc-guide-eyebrow"><Icon name="sparkles" size="sm" /> CC SWITCH QUICK START</span>
          <h1 id="cc-guide-title">{{ t('usageGuide.cc.title') }}</h1>
          <p>{{ t('usageGuide.cc.intro', { site: appStore.siteName }) }}</p>
          <div class="mt-5 flex flex-wrap gap-3">
            <a class="btn btn-primary gap-2" href="https://github.com/farion1231/cc-switch/releases" target="_blank" rel="noopener noreferrer">
              <Icon name="download" size="sm" />{{ t('usageGuide.cc.download') }}<Icon name="externalLink" size="xs" />
            </a>
            <RouterLink to="/keys" class="btn btn-secondary gap-2"><Icon name="key" size="sm" />{{ t('usageGuide.cc.openKeys') }}</RouterLink>
          </div>
        </div>
        <div class="cc-guide-hero-card" aria-label="CC Switch">
          <div class="cc-switch-mark">CC</div>
          <div><strong>CC Switch</strong><small>{{ t('usageGuide.cc.desktop') }}</small></div>
          <Icon name="check" size="md" class="ml-auto text-emerald-400" />
        </div>
      </section>

      <section class="cc-guide-card" aria-labelledby="cc-steps-title">
        <div class="cc-guide-section-head"><div><span class="cc-guide-kicker">01</span><h2 id="cc-steps-title">{{ t('usageGuide.cc.stepsTitle') }}</h2></div><span class="cc-guide-muted">{{ t('usageGuide.cc.stepsHint') }}</span></div>
        <div class="cc-guide-steps">
          <article v-for="(step, index) in steps" :key="step.title" class="cc-guide-step">
            <span class="cc-guide-step-number">{{ index + 1 }}</span>
            <div><h3>{{ step.title }}</h3><p>{{ step.text }}</p></div>
          </article>
        </div>
      </section>

      <section class="cc-guide-card" aria-labelledby="cc-protocol-title">
        <div class="cc-guide-section-head"><div><span class="cc-guide-kicker">02</span><h2 id="cc-protocol-title">{{ t('usageGuide.cc.protocolTitle') }}</h2></div><span class="cc-guide-muted">{{ apiBase }}</span></div>
        <div class="cc-protocol-grid">
          <article v-for="protocol in protocols" :key="protocol.id" class="cc-protocol-card">
            <span class="cc-protocol-icon"><Icon :name="protocol.icon" size="md" /></span>
            <div><h3>{{ protocol.title }}</h3><p>{{ protocol.text }}</p></div>
            <button type="button" class="cc-copy-link" @click="copyToClipboard(apiBase)"><Icon name="copy" size="xs" />{{ t('usageGuide.cc.copyUrl') }}</button>
          </article>
        </div>
        <div class="cc-guide-note"><Icon name="infoCircle" size="sm" /><p>{{ t('usageGuide.cc.importHint') }}</p></div>
      </section>

      <section class="cc-guide-card" aria-labelledby="cc-verify-title">
        <div class="cc-guide-section-head"><div><span class="cc-guide-kicker">03</span><h2 id="cc-verify-title">{{ t('usageGuide.cc.verifyTitle') }}</h2></div></div>
        <div class="cc-verify-grid">
          <div><h3>{{ t('usageGuide.cc.verifyStepTitle') }}</h3><p>{{ t('usageGuide.cc.verifyStepText') }}</p></div>
          <div class="cc-command"><span>Base URL</span><code>{{ apiBase }}</code><button type="button" :aria-label="t('usageGuide.cc.copyUrl')" @click="copyToClipboard(apiBase)"><Icon name="copy" size="sm" /></button></div>
        </div>
      </section>

      <section class="cc-guide-card" aria-labelledby="cc-faq-title">
        <div class="cc-guide-section-head"><div><span class="cc-guide-kicker">04</span><h2 id="cc-faq-title">{{ t('usageGuide.cc.faqTitle') }}</h2></div></div>
        <div class="cc-faq-list">
          <details v-for="item in faqs" :key="item.q"><summary>{{ item.q }}<Icon name="chevronDown" size="sm" /></summary><p>{{ item.a }}</p></details>
        </div>
      </section>
    </main>
  </component>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { sanitizeUrl } from '@/utils/url'

const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo, { allowRelative: true, allowDataUrl: true }))
const baseRoot = computed(() => {
  const value = sanitizeUrl(appStore.apiBaseUrl) || window.location.origin
  const url = new URL(value)
  return `${url.origin}${url.pathname.replace(/\/+$/, '').replace(/\/v1$/, '')}`
})
const apiBase = computed(() => `${baseRoot.value}/v1`)
type GuideIcon = 'cube' | 'chat' | 'sparkles'
const steps = computed(() => [
  { title: t('usageGuide.cc.step1Title'), text: t('usageGuide.cc.step1Text') },
  { title: t('usageGuide.cc.step2Title'), text: t('usageGuide.cc.step2Text') },
  { title: t('usageGuide.cc.step3Title'), text: t('usageGuide.cc.step3Text') }
])
const protocols = computed(() => [
  { id: 'responses', icon: 'cube' as GuideIcon, title: t('usageGuide.cc.responsesTitle'), text: t('usageGuide.cc.responsesText') },
  { id: 'chat', icon: 'chat' as GuideIcon, title: t('usageGuide.cc.chatTitle'), text: t('usageGuide.cc.chatText') },
  { id: 'messages', icon: 'sparkles' as GuideIcon, title: t('usageGuide.cc.messagesTitle'), text: t('usageGuide.cc.messagesText') }
])
const faqs = computed(() => [
  { q: t('usageGuide.cc.faqKeyQ'), a: t('usageGuide.cc.faqKeyA') },
  { q: t('usageGuide.cc.faqModelQ'), a: t('usageGuide.cc.faqModelA') },
  { q: t('usageGuide.cc.faqErrorQ'), a: t('usageGuide.cc.faqErrorA') }
])
void locale
</script>

<style scoped>
.cc-guide-shell { width: min(1100px, calc(100% - 32px)); margin: 0 auto; }
.cc-guide-hero, .cc-guide-card { border: 1px solid #dfe8f2; border-radius: 22px; background: rgba(255,255,255,.92); box-shadow: 0 14px 34px rgba(32, 61, 91, .06); }
.cc-guide-hero { display: grid; grid-template-columns: minmax(0, 1fr) 300px; gap: 28px; padding: 34px; background: linear-gradient(115deg, #f4fbff, #fff 65%); }
.cc-guide-hero-copy h1 { margin-top: 15px; color: #172a43; font-size: clamp(30px, 5vw, 46px); font-weight: 750; letter-spacing: -.04em; }
.cc-guide-hero-copy p { max-width: 620px; margin-top: 13px; color: #64748b; font-size: 15px; line-height: 1.8; }
.cc-guide-eyebrow, .cc-guide-kicker { display: inline-flex; align-items: center; gap: 6px; color: #0787cb; font-size: 11px; font-weight: 800; letter-spacing: .12em; }
.cc-guide-hero-card { display: flex; align-items: center; gap: 12px; align-self: center; border: 1px solid #cfe3f2; border-radius: 17px; padding: 18px; background: #fff; color: #1c3655; box-shadow: 0 10px 25px rgba(7, 135, 203, .1); }
.cc-guide-hero-card small, .cc-guide-section-head small { display: block; color: #8190a6; font-size: 11px; }
.cc-switch-mark { display: grid; height: 50px; width: 50px; place-items: center; border-radius: 15px; color: #fff; background: linear-gradient(135deg,#177ed5,#5d4bd6); font-weight: 800; letter-spacing: -.08em; }
.cc-guide-card { padding: 24px; }
.cc-guide-section-head { display: flex; align-items: end; justify-content: space-between; gap: 16px; margin-bottom: 18px; }
.cc-guide-section-head h2 { margin-top: 5px; color: #1b304b; font-size: 20px; font-weight: 700; }
.cc-guide-muted { color: #8190a6; font-size: 11px; }
.cc-guide-steps { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 14px; }
.cc-guide-step { display: flex; gap: 12px; border: 1px solid #e4ebf2; border-radius: 15px; padding: 17px; background: #fbfdff; }
.cc-guide-step-number { display: grid; height: 28px; width: 28px; flex: none; place-items: center; border-radius: 9px; color: #087fca; background: #e9f7ff; font-size: 12px; font-weight: 800; }
.cc-guide-step h3, .cc-protocol-card h3, .cc-verify-grid h3 { color: #203650; font-size: 14px; font-weight: 700; }
.cc-guide-step p, .cc-protocol-card p, .cc-verify-grid p { margin-top: 6px; color: #718096; font-size: 12px; line-height: 1.7; }
.cc-protocol-grid { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; }
.cc-protocol-card { display: grid; grid-template-columns: auto 1fr; gap: 12px; border: 1px solid #e4ebf2; border-radius: 15px; padding: 16px; }
.cc-protocol-icon { display: grid; height: 34px; width: 34px; place-items: center; border-radius: 10px; color: #0a8bc9; background: #eaf8ff; }
.cc-copy-link { grid-column: 1 / -1; display: inline-flex; align-items: center; gap: 5px; width: fit-content; color: #0787cb; font-size: 11px; font-weight: 650; }
.cc-guide-note { display: flex; gap: 8px; margin-top: 16px; border-radius: 12px; padding: 11px 13px; color: #6b5a24; background: #fff9e9; font-size: 12px; line-height: 1.7; }
.cc-verify-grid { display: grid; grid-template-columns: minmax(0, 1fr) minmax(280px, .8fr); gap: 18px; align-items: center; }
.cc-command { display: flex; align-items: center; gap: 10px; border: 1px solid #dce7f1; border-radius: 12px; padding: 11px 13px; color: #718096; font-size: 11px; }
.cc-command code { min-width: 0; flex: 1; overflow: auto; color: #1b5d89; font-family: ui-monospace, monospace; white-space: nowrap; }
.cc-faq-list { border-top: 1px solid #e4ebf2; }
.cc-faq-list details { border-bottom: 1px solid #e4ebf2; }
.cc-faq-list summary { display: flex; align-items: center; justify-content: space-between; gap: 12px; cursor: pointer; padding: 14px 2px; color: #30445e; font-size: 13px; font-weight: 650; list-style: none; }
.cc-faq-list summary::-webkit-details-marker { display: none; }
.cc-faq-list details[open] summary svg { transform: rotate(180deg); }
.cc-faq-list p { padding: 0 24px 14px 2px; color: #718096; font-size: 12px; line-height: 1.75; }
.dark .cc-guide-hero, .dark .cc-guide-card { border-color: #334155; background: rgba(15,23,42,.82); }
.dark .cc-guide-hero { background: linear-gradient(115deg, rgba(10,54,83,.6), rgba(15,23,42,.86) 70%); }
.dark .cc-guide-hero-copy h1, .dark .cc-guide-section-head h2, .dark .cc-guide-step h3, .dark .cc-protocol-card h3, .dark .cc-verify-grid h3, .dark .cc-faq-list summary { color: #e5edf6; }
.dark .cc-guide-step, .dark .cc-protocol-card { border-color: #334155; background: rgba(15,23,42,.5); }
.dark .cc-guide-note { color: #f7d98b; background: rgba(120,88,20,.25); }
@media (max-width: 760px) { .cc-guide-hero { grid-template-columns: 1fr; padding: 24px; } .cc-guide-hero-card { max-width: none; } .cc-guide-steps, .cc-protocol-grid, .cc-verify-grid { grid-template-columns: 1fr; } .cc-guide-card { padding: 18px; } .cc-guide-section-head { align-items: start; flex-direction: column; gap: 5px; } }
</style>
