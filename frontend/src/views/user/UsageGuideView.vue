<template>
  <component :is="signedIn ? AppLayout : 'div'" :class="{ 'sunworld-shell min-h-screen': !signedIn }">
    <header v-if="!signedIn" class="guest-bar">
      <RouterLink to="/home" class="guest-brand">
        <img :src="siteLogo" alt="" width="34" height="34" />
        <span class="truncate">{{ appStore.siteName }}</span>
      </RouterLink>
      <LocaleSwitcher />
      <RouterLink :to="{ path: '/login', query: { redirect: '/guide' } }" class="btn btn-primary">
        {{ t('usageGuide.login') }}
      </RouterLink>
    </header>

    <component :is="signedIn ? 'div' : 'main'" class="market-theme guide" :class="{ guest: !signedIn }" aria-labelledby="guide-title">
      <section class="sheet">
        <header class="guide-head">
          <img v-if="ccsEnabled" :src="ccSwitchIcon" alt="" width="42" height="42" />
          <span v-else class="symbol"><Icon name="terminal" size="lg" /></span>
          <div class="intro">
            <h1 id="guide-title">{{ t(ccsEnabled ? 'usageGuide.cc.title' : 'usageGuide.cc.manualTitle') }}</h1>
            <p>{{ t('usageGuide.cc.intro') }}</p>
          </div>
          <nav v-if="showPlaza || showUsage" class="shortcuts">
            <RouterLink v-if="showPlaza"
              :to="signedIn ? '/model-plaza?embedded=1' : '/model-plaza'" class="control">
              <Icon name="grid" size="sm" />{{ t('nav.modelPlaza') }}
            </RouterLink>
            <RouterLink v-if="showUsage" to="/usage" class="control">
              <Icon name="chartBar" size="sm" />{{ t('nav.usage') }}
            </RouterLink>
          </nav>
        </header>
        <div class="clients" role="group" :aria-label="t('usageGuide.cc.choose')">
          <button v-for="item in clients" :key="item.id" type="button" :data-client="item.id"
            :aria-pressed="selected === item.id" @click="selected = item.id">
            <ModelIcon v-if="item.model" :model="item.model" size="26px" aria-hidden="true" />
            <Icon v-else name="terminal" size="lg" />
            <span><strong>{{ item.label }}</strong><small>{{ item.protocol }}</small></span>
            <span v-if="selected === item.id" class="chosen"><Icon name="check" size="xs" /></span>
          </button>
        </div>
      </section>

      <div class="setup">
        <section class="sheet" aria-labelledby="steps-heading">
          <h2 id="steps-heading"><span class="symbol"><Icon name="bolt" size="md" /></span>
            {{ t('usageGuide.cc.steps', { client: client.label }) }}
          </h2>
          <ol class="steps">
            <li v-if="automatic">
              <h3>{{ t('usageGuide.cc.install') }}</h3>
              <p>{{ t('usageGuide.cc.package') }}</p>
              <div class="actions">
                <div class="systems" role="group" :aria-label="t('usageGuide.cc.selectOS')">
                  <button v-for="(_, os) in packages" :key="os" type="button"
                    :aria-pressed="system === os" @click="system = os">{{ os }}</button>
                </div>
                <div class="download-links">
                  <a class="control primary" href="https://ccswitch.io/zh/" target="_blank" rel="noopener noreferrer">
                    <Icon name="download" size="sm" />{{ t('usageGuide.cc.download') }}
                  </a>
                  <a class="control backup" href="https://github.com/farion1231/cc-switch/releases/latest" target="_blank" rel="noopener noreferrer">
                    {{ t('usageGuide.cc.backup') }}<Icon name="externalLink" size="xs" />
                  </a>
                </div>
              </div>
              <p class="package" aria-live="polite">{{ t('usageGuide.cc.file') }} <code>{{ packages[system] }}</code></p>
            </li>
            <li v-else>
              <h3>{{ t('usageGuide.cc.manualStart') }}</h3>
              <p>{{ t('usageGuide.cc.manualText', { protocol: client.protocol }) }}</p>
            </li>
            <li>
              <h3>{{ t(automatic ? 'usageGuide.cc.import' : 'usageGuide.cc.configure') }}</h3>
              <p v-if="automatic">{{ t('usageGuide.cc.importText', { action: t('keys.importToCcSwitch') }) }} {{ t('usageGuide.cc.hints.' + selected) }}</p>
              <p v-else>{{ t('usageGuide.cc.configureText', { action: t('keys.useKey') }) }}</p>
              <RouterLink :to="signedIn ? '/keys' : { path: '/login', query: { redirect: '/keys' } }" class="control keys">
                <Icon name="key" size="sm" />{{ t(signedIn ? 'usageGuide.cc.openKeys' : 'usageGuide.cc.loginKeys') }}<Icon name="arrowRight" size="sm" />
              </RouterLink>
            </li>
            <li>
              <h3>{{ t('usageGuide.cc.verify') }}</h3>
              <p>{{ t(automatic ? 'usageGuide.cc.verifyText' : 'usageGuide.cc.testText', { client: client.label, site: appStore.siteName }) }}</p>
              <button type="button" class="sample" :class="{ copied: sampleCopied }" @click="copySample(t('usageGuide.cc.message'), null)">
                <Icon name="chat" size="sm" />
                <span>{{ t('usageGuide.cc.message') }}</span>
                <span class="copy-action" aria-live="polite"><Icon :name="sampleCopied ? 'check' : 'copy'" size="sm" />
                  {{ t(sampleCopied ? 'keys.copied' : 'usageGuide.cc.copyExample') }}
                </span>
              </button>
            </li>
          </ol>
        </section>

        <aside class="sheet preview" aria-labelledby="preview-heading">
          <h2 id="preview-heading"><span class="symbol"><Icon name="link" size="md" /></span>
            {{ t(automatic ? 'usageGuide.cc.preview' : 'usageGuide.cc.manualTitle') }}
          </h2>
          <div class="flow" aria-hidden="true">
            <div><span><img :src="siteLogo" alt="" /></span>{{ appStore.siteName }}</div>
            <template v-if="automatic">
              <i></i><div class="hub"><span><img :src="ccSwitchIcon" alt="" /></span>CC Switch</div>
            </template>
            <i></i>
            <div><span><ModelIcon v-if="client.model" :model="client.model" size="30px" /><Icon v-else name="terminal" size="lg" /></span>{{ client.label }}</div>
          </div>
          <dl class="settings">
            <div><dt>{{ t('usageGuide.cc.group') }}</dt><dd>{{ client.group }}</dd></div>
            <div><dt>{{ t('usageGuide.cc.protocol') }}</dt><dd>{{ client.protocol }}</dd></div>
            <div v-if="automatic">
              <dt>{{ t('usageGuide.cc.action') }}</dt>
              <dd class="cc-action"><img :src="ccSwitchIcon" alt="" width="17" height="17" />{{ t('keys.importToCcSwitch') }}</dd>
            </div>
          </dl>
          <div class="manual">
            <div class="base-label">
              <strong>{{ t('usageGuide.cc.baseLabel') }}</strong>
              <button type="button" class="copy-action" :class="{ copied: urlCopied }" @click="copyURL(manualURL, null)">
                <Icon :name="urlCopied ? 'check' : 'copy'" size="sm" />
                {{ t(urlCopied ? 'keys.copied' : 'usageGuide.cc.copyUrl') }}
              </button>
            </div>
            <code data-test="base-url">{{ manualURL }}</code>
            <p>{{ t(automatic ? 'usageGuide.cc.autoHint' : 'usageGuide.cc.manualHint', { action: t('keys.useKey') }) }}</p>
          </div>
        </aside>
      </div>

      <section class="sheet faq" aria-labelledby="faq-heading">
        <h2 id="faq-heading"><span class="symbol"><Icon name="questionCircle" size="md" /></span>{{ t('usageGuide.cc.faqTitle') }}</h2>
        <div class="questions">
          <details v-for="item in questions" :key="item">
            <summary>{{ t('usageGuide.cc.faq.' + item + '.q') }}<Icon name="chevronDown" size="sm" /></summary>
            <p>{{ t('usageGuide.cc.faq.' + item + '.a') }}</p>
          </details>
        </div>
      </section>
    </component>
  </component>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import ccSwitchIcon from '@/assets/icons/cc-switch.png'
import AppLayout from '@/components/layout/AppLayout.vue'
import LocaleSwitcher from '@/components/common/LocaleSwitcher.vue'
import ModelIcon from '@/components/common/ModelIcon.vue'
import Icon from '@/components/icons/Icon.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { sanitizeUrl } from '@/utils/url'
import '@/styles/market-theme.css'

const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const signedIn = computed(() => authStore.isAuthenticated)
const showPlaza = computed(() => appStore.cachedPublicSettings?.model_plaza_enabled !== false)
const showUsage = computed(() => signedIn.value && !authStore.isSimpleMode)
const ccsEnabled = computed(() => !appStore.cachedPublicSettings?.hide_ccs_import_button)
const siteLogo = computed(() => sanitizeUrl(appStore.siteLogo, { allowRelative: true, allowDataUrl: true }) || '/logo.svg')

const packages = { Windows: 'Windows.msi', macOS: 'macOS.dmg', Linux: '.AppImage / .deb / .rpm' }
const desktopOS = /Mac/i.test(navigator.platform) ? 'macOS'
  : /Linux/i.test(navigator.platform) && !/Android/i.test(navigator.userAgent) ? 'Linux' : 'Windows'
const system = ref<keyof typeof packages>(desktopOS)
const clients = computed(() => [
  { id: 'codex', label: 'Codex', model: 'codex', protocol: 'Responses', group: 'OpenAI', v1: true },
  { id: 'claude', label: 'Claude Code', model: 'claude', protocol: 'Messages', group: 'Anthropic', v1: false },
  { id: 'gemini', label: 'Gemini CLI', model: 'gemini', protocol: 'GenerateContent', group: 'Gemini', v1: false },
  { id: 'grok', label: 'Grok Build', model: 'grok', protocol: 'Chat Completions', group: 'Grok', v1: true },
  { id: 'deepseek', label: 'DeepSeek Harness', model: 'deepseek', protocol: 'Chat Completions', group: 'DeepSeek', v1: true },
  { id: 'kimi', label: 'Kimi Code', model: 'kimi', protocol: 'Chat Completions', group: 'Kimi', v1: true },
  { id: 'minimax', label: 'MiniMax Code', model: 'minimax', protocol: 'Chat Completions', group: 'MiniMax', v1: true },
  { id: 'zhipu', label: 'ZCode', model: 'glm', protocol: 'Chat Completions', group: 'Zhipu GLM', v1: true },
  { id: 'mimo', label: 'OpenCode', model: 'mimo', protocol: 'Chat Completions', group: 'MiMo', v1: true },
  { id: 'chat', label: t('usageGuide.cc.other'), model: '', protocol: 'Chat Completions', group: t('usageGuide.cc.compatible'), v1: true }
])
const selected = ref('codex')
const client = computed(() => clients.value.find(item => item.id === selected.value)!)
const automatic = computed(() => ccsEnabled.value && selected.value !== 'chat')
const questions = computed(() => [...(automatic.value ? ['launch'] : ['address']), 'auth', 'model', 'verify'])

// These are manual client settings, as in UseKeyModal. CC Switch manages its own endpoints.
const manualURL = computed(() => {
  const url = new URL(sanitizeUrl(appStore.apiBaseUrl) || window.location.origin)
  const root = url.origin + url.pathname.replace(/\/+$/, '').replace(/\/v1$/, '')
  return client.value.v1 ? root + '/v1' : root
})
const { copied: urlCopied, copyToClipboard: copyURL } = useClipboard()
const { copied: sampleCopied, copyToClipboard: copySample } = useClipboard()
watch(manualURL, () => { urlCopied.value = false })
watch(locale, () => { sampleCopied.value = false })
</script>

<style scoped>
.guest-bar, .guest { width: min(1280px, 100% - 28px); margin-inline: auto; }
.guest-bar, .guest-brand { display: flex; align-items: center; gap: 10px; }
.guest-bar { padding-block: 18px; }
.guest-brand { min-width: 0; margin-right: auto; font-size: 16px; font-weight: 650; }
.guest-brand img { border-radius: 10px; }
.guest { padding-bottom: 28px; }

.guide {
  container-type: inline-size;
  display: grid;
  grid-template-columns: minmax(0, 1fr);
  gap: 14px;
  --pad: clamp(14px, 2vw, 24px);
  font-size: 14px;
}
.sheet {
  border: 1px solid var(--line);
  border-radius: 18px;
  background: var(--surface);
  box-shadow: 0 4px 18px #24476a06;
  min-width: 0;
}
.guide-head, .control, .shortcuts, .clients button, h2, .systems, .actions, .sample, .copy-action,
.flow, .settings div, .cc-action, .base-label, summary { display: flex; align-items: center; gap: 8px; }
.guide-head, h2 {
  padding: 15px var(--pad);
  border-bottom: 1px solid var(--line);
  gap: 11px;
}
.guide-head { flex-wrap: wrap; }
.guide-head > img { border-radius: 12px; }
.intro { flex: 1; }
h1, h2, h3 { color: var(--ink); font-weight: 700; }
h1 { font-size: 20px; letter-spacing: -.025em; }
h2 { font-size: 16px; }
h3 { font-size: 15px; line-height: 26px; }
p { color: var(--muted); font-size: 13px; line-height: 1.7; }
.symbol {
  display: grid;
  place-items: center;
  width: 32px;
  height: 32px;
  flex: none;
  border-radius: 10px;
  color: var(--blue);
  background: var(--soft);
}
.control {
  width: fit-content;
  min-height: 36px;
  padding: 7px 13px;
  border: 1px solid var(--line);
  background: var(--surface);
  color: var(--ink);
  border-radius: 10px;
  font-size: 13px;
  font-weight: 550;
  justify-content: center;
}
.clients { display: grid; grid-template-columns: repeat(5, minmax(0, 1fr)); gap: 12px; padding: 18px var(--pad); }
.clients button {
  position: relative;
  gap: 12px;
  text-align: left;
  border-radius: 14px;
  border: 1px solid var(--line);
  padding: 13px 16px;
  background: var(--wash);
}
.clients strong, .clients small { display: block; }
.clients strong { font-size: 14px; line-height: 1.5; }
.clients small { margin-top: 2px; font-size: 12px; color: var(--muted); }
.clients button[aria-pressed="true"] {
  color: var(--blue);
  border-color: var(--highlight);
  background: linear-gradient(120deg, var(--soft), var(--glow));
  box-shadow: 0 3px 12px #008cdb14;
}
.clients [aria-pressed="true"] small { color: var(--blue); }
.chosen {
  position: absolute;
  right: 9px;
  top: 9px;
  display: grid;
  place-items: center;
  color: white;
  background: #0786d4;
  width: 16px;
  height: 16px;
  border-radius: 50%;
}
.setup { display: grid; grid-template-columns: minmax(0, 1.35fr) minmax(356px, 1fr); gap: 14px; }
.steps { padding: var(--pad); counter-reset: step; }
.steps li { position: relative; padding-left: 43px; counter-increment: step; }
.steps li:not(:last-child) { padding-bottom: 23px; }
.steps li:not(:last-child)::after {
  content: '';
  position: absolute;
  inset: 35px auto 8px 14px;
  border-left: 1px dashed var(--brand-line);
}
.steps li::before {
  content: counter(step);
  position: absolute;
  left: 0;
  top: -1px;
  width: 29px;
  height: 29px;
  display: grid;
  place-items: center;
  font-weight: 700;
  border-radius: 10px;
  color: var(--blue);
  background: var(--soft);
}
.steps p { margin-top: 4px; }
.actions, .keys, .sample { margin-top: 11px; }
.actions { flex-wrap: wrap; gap: 12px; }
.download-links { display: flex; flex-wrap: wrap; gap: 8px; }
.download-links .control { white-space: nowrap; }
.systems { gap: 2px; border: 1px solid var(--line); background: var(--wash); padding: 3px; border-radius: 10px; }
.systems button { padding: 5px 11px; color: var(--muted); font-size: 12px; border-radius: 7px; }
.systems [aria-pressed="true"] { background: var(--surface); box-shadow: 0 1px 5px #203e6921; color: var(--blue); font-weight: 650; }
.steps .package { font-size: 12px; margin-top: 6px; }
.package code { color: var(--ink); padding-left: 4px; }
.keys { color: var(--blue); background: var(--soft); border-color: transparent; }
.primary { background: #087cca; color: white; border-color: transparent; box-shadow: 0 3px 9px #0b87d524; }
.sample {
  width: min(100%, 475px);
  padding: 11px 13px;
  border: 1px solid var(--line);
  background: var(--wash);
  border-radius: 11px;
  color: var(--ink);
  text-align: left;
  font-size: 13px;
}
.sample > svg { color: var(--muted); flex: none; }
.copy-action { color: var(--blue); gap: 5px; font-size: 12px; font-weight: 600; margin-left: auto; flex: none; }
.copied, .copied .copy-action { color: #0caa7b; }

.preview { display: flex; flex-direction: column; }
.flow {
  margin: var(--pad) var(--pad) 0;
  justify-content: center;
  flex: 1;
  min-height: 134px;
  padding: 20px 12px;
  border-radius: 14px;
  background: radial-gradient(var(--line) 1px, transparent 1.2px) center / 13px 13px, linear-gradient(125deg, var(--wash), var(--soft));
}
.flow div { display: grid; justify-items: center; flex: none; max-width: 30%; text-align: center; overflow-wrap: anywhere; gap: 10px; font-weight: 600; font-size: 12px; }
.flow span {
  display: grid;
  place-items: center;
  height: 52px;
  width: 52px;
  border: 1px solid var(--line);
  box-shadow: 0 5px 15px #213e6714;
  background: var(--surface);
  border-radius: 16px;
}
.flow img { width: 36px; height: 36px; object-fit: contain; border-radius: 10px; }
.hub span { border-color: var(--brand-line); box-shadow: 0 0 0 5px #119af21a, 0 8px 20px #119af21a; }
.flow i {
  flex: 0 1 78px;
  position: relative;
  margin: 0 2px 28px;
  border-top: 2px dotted var(--brand-line);
}
.flow i::after {
  content: '';
  position: absolute;
  top: -4px;
  right: 0;
  width: 6px;
  height: 6px;
  border-top: 1.5px solid var(--highlight);
  border-right: 1.5px solid var(--highlight);
  transform: rotate(45deg);
}
.settings, .manual { margin: 12px var(--pad); font-size: 13px; }
.settings div { justify-content: space-between; padding-block: 9px; }
.settings div + div { border-top: 1px solid var(--line); }
.settings dt { color: var(--muted); }
.settings dd { font-weight: 600; text-align: right; }
.cc-action { gap: 6px; }
.manual { margin-block: 0 var(--pad); }
.manual code {
  display: block;
  margin-block: 9px;
  padding: 12px 14px;
  border-radius: 10px;
  background: var(--wash);
  border: 1px solid var(--line);
  font-size: 13px;
  overflow-wrap: anywhere;
  user-select: all;
}
.manual p { font-size: 12px; }
.questions { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); column-gap: 4%; padding: 2px var(--pad); align-items: start; }
.questions details:nth-child(n + 3) { border-top: 1px solid var(--line); }
summary { padding-block: 15px; justify-content: space-between; cursor: pointer; font-weight: 550; font-size: 13px; list-style: none; }
summary::-webkit-details-marker { display: none; }
summary svg { flex: none; color: var(--muted); }
details[open] summary { color: var(--blue); }
details[open] summary svg { transform: rotate(180deg); }
details p { padding-bottom: 15px; }

.guide :is(button, a, summary):focus-visible { outline: 2px solid var(--highlight); outline-offset: 3px; }
@media (hover: hover) {
  .control:hover, .clients button:hover, .sample:hover { border-color: var(--brand-line); background: var(--soft); color: var(--blue); }
  .primary:hover { background: #0369b4; color: white; }
  .copy-action:hover, .systems button:hover, summary:hover { color: var(--blue); }
}
@media (prefers-reduced-motion: no-preference) {
  .control, .clients button, .sample, summary svg { transition: transform .16s, background-color .16s, border-color .16s; }
  .control:active, .clients button:active { transform: scale(.98); }
}
@container (max-width: 1050px) {
  .clients { gap: 8px; }
  .clients button { padding: 12px 8px; gap: 8px; }
  .clients small { font-size: 11px; }
  .chosen { width: 13px; height: 13px; top: 5px; right: 5px; }
}
@container (max-width: 900px) {
  .setup { grid-template-columns: minmax(0, 1fr); }
  .clients button { flex-direction: column; justify-content: center; text-align: center; }
  .flow { min-height: 118px; }
  .systems button { min-height: 32px; }
  .manual button { min-height: 34px; }
}
@container (max-width: 650px) {
  .intro { min-width: calc(100% - 56px); }
  h1 { font-size: 18px; }
  .intro p { font-size: 12px; }
  .clients button:nth-child(-n+4) { min-height: 46px; }
  .clients { grid-template-columns: repeat(2, minmax(0, 1fr)); padding-block: 12px; }
  .clients button { flex-direction: row; justify-content: flex-start; text-align: left; gap: 7px; }
  .clients strong { font-size: 13px; }
  .clients button > svg { width: 21px; height: 21px; flex: none; }
  .steps li { padding-left: 35px; }
  .steps li::before { width: 25px; height: 25px; }
  .steps li:not(:last-child)::after { left: 12px; }
  .actions { gap: 8px; }
  .systems, .steps .control { width: 100%; }
  .download-links { width: 100%; }
  .download-links .control { width: auto; flex: 1 0 auto; }
  .systems button { flex: 1; padding-inline: 4px; }
  .sample { flex-wrap: wrap; }
  .questions { grid-template-columns: minmax(0, 1fr); }
  .questions details + details { border-top: 1px solid var(--line); }
}
@container (max-width: 370px) {
  .clients button { padding: 12px 8px; }
  .clients button > svg { width: 18px; height: 18px; }
  .clients small { display: none; }
  .clients strong { font-size: 12px; overflow-wrap: anywhere; }
  .chosen { display: none; }
  .clients button[aria-pressed="true"] { box-shadow: inset 0 0 0 1px var(--highlight); }
  .shortcuts, .shortcuts .control { flex: 1; }
  .shortcuts .control { font-size: 12px; padding-inline: 5px; }
  .flow { padding-inline: 6px; gap: 3px; }
  .flow div { font-size: 11px; }
  .sample { padding: 10px 8px; gap: 5px; font-size: 12px; }
  .sample > svg { display: none; }
  .sample .copy-action { margin-left: auto; }
}
</style>
