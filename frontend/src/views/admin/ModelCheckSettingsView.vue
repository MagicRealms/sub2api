<script setup lang="ts">
import { defineAsyncComponent, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Toggle from '@/components/common/Toggle.vue'
import Icon from '@/components/icons/Icon.vue'
import { modelChecks, type BehaviorProfile, type CheckSettings } from '@/api/modelChecks'
import { useAppStore } from '@/stores/app'

const Legacy = defineAsyncComponent(() => import('./ChannelIQView.vue'))
const legacy = ref(false)
const { t } = useI18n()
const label = (name: string) => t('channelMonitorV2.checks.' + name)
const app = useAppStore()
const form = ref<CheckSettings>()
const defaults = ref<CheckSettings>()
const busy = ref(false)
const profiles = ref<BehaviorProfile[]>([])
const removing = ref('')
async function removeProfile(id: string) {
  if (busy.value || removing.value !== id) return
  busy.value = true
  try {
    await modelChecks.removeProfile(id)
    profiles.value = profiles.value.filter((p) => p.id !== id)
    app.showSuccess(label('profileRemoved'))
  } catch {
    app.showError(label('profileError'))
  } finally {
    removing.value = ''
    busy.value = false
  }
}
const types = ['fingerprint', 'svg'] as const
async function load() {
  busy.value = true
  try {
    const result = await modelChecks.settings()
    form.value = result.settings
    defaults.value = result.defaults
    profiles.value = result.profiles ?? []
  } catch {
    app.showError(label('saveError'))
  } finally {
    busy.value = false
  }
}
async function save() {
  if (!form.value || busy.value) return
  busy.value = true
  try {
    form.value = await modelChecks.save(form.value)
    profiles.value = (await modelChecks.settings()).profiles ?? []
    app.showSuccess(label('saved'))
  } catch {
    app.showError(label('saveError'))
  } finally {
    busy.value = false
  }
}
function addReference() {
  if (!form.value) return
  form.value.references ??= []
  if (form.value.references.length < 32) form.value.references.push({ model: '', signature: '' })
}
function restore() {
  if (defaults.value) form.value = { ...defaults.value, references: form.value?.references }
}
onMounted(load)
</script>

<template>
  <Legacy v-if="legacy">
    <button type="button" class="btn btn-secondary mb-4" @click="legacy = false">
      ← {{ label('settings') }}
    </button>
  </Legacy>
  <AppLayout v-else :header-title="label('settings')" header-icon="shield">
    <form v-if="form" class="settings-page" data-testid="model-check-settings" @submit.prevent="save">
      <section class="card intro">
        <div class="flex flex-wrap justify-between items-center gap-2">
          <h2 class="flex items-center gap-2 text-lg font-semibold">
            <Icon name="shield" class="text-sky-500" />{{ label('enable') }}
          </h2>
          <Toggle v-model="form.enabled" :disabled="busy" :aria-label="label('enable')" />
        </div>
        <p>{{ label('adminIntro') }}</p>
        <label class="flex flex-wrap items-center gap-3"
          >{{ label('cooldown') }}
          <input
            v-model.number="form.cooldown"
            class="input max-w-28"
            type="number"
            min="5"
            max="3600"
            required
            :disabled="busy"
          />
        </label>
        <div class="flex flex-wrap items-center gap-3 text-sm">
          <span>{{ label('reasoning') }}</span>
          <strong
            class="rounded-lg bg-sky-50 px-3 py-1.5 font-mono text-sky-700 dark:bg-sky-950/40 dark:text-sky-300"
            >{{ form.reasoning_effort || 'max' }}</strong
          >
          <span class="text-xs text-gray-500 dark:text-dark-400">{{ label('reasoningHint') }}</span>
        </div>
      </section>
      <div class="settings-grid">
        <section v-for="kind in types" :key="kind" class="card">
          <div class="flex items-center justify-between gap-2">
            <h3 class="flex items-center font-semibold gap-2">
              <Icon :name="kind === 'svg' ? 'eye' : 'shield'" class="text-sky-500" />{{
                label(kind === 'svg' ? 'animation' : kind)
              }}
            </h3>
            <Toggle v-model="form[`${kind}_enabled`]" :disabled="busy" :aria-label="label(kind)" />
          </div>
          <p>{{ label(kind === 'svg' ? 'adminSVG' : 'adminBlind') }}</p>
          <label
            >{{ label('prompt') }}
            <textarea
              v-model.trim="form[`${kind}_prompt`]"
              rows="7"
              required
              :maxlength="kind === 'svg' ? 3000 : 1500"
              class="input mt-2"
              :disabled="busy"
            />
          </label>
          <label class="flex flex-wrap items-center justify-between gap-3"
            >{{ label('output') }}
            <input
              v-model.number="form[`${kind}_tokens`]"
              class="input max-w-28"
              type="number"
              :min="kind === 'svg' ? 1024 : 128"
              :max="kind === 'svg' ? 32000 : 4096"
              required
              :disabled="busy"
            />
          </label>
        </section>
      </div>
      <section class="card" data-testid="behavior-library">
        <div class="flex items-center justify-between flex-wrap gap-2">
          <h3 class="font-semibold">{{ label('profileLibrary') }} · {{ profiles.length }}</h3>
          <RouterLink to="/monitor" class="btn btn-secondary">
            {{ label('collect') }} <Icon name="arrowRight" size="sm" />
          </RouterLink>
        </div>
        <p>{{ label('profileGuide') }}</p>
        <div v-if="profiles.length" class="grid gap-2">
          <div v-for="profile in profiles" :key="profile.id" class="flex flex-wrap items-center gap-3 border border-gray-200 dark:border-dark-700 rounded-xl px-3 py-2 text-sm">
            <b class="break-all">{{ profile.model }}</b>
            <span :class="profile.active ? 'text-emerald-600' : 'text-amber-600'">
              {{ label(profile.active ? 'profileActive' : 'profileStale') }}
            </span>
            <span>{{ label('repeatability') }} {{ Math.round(1000 * profile.pairs / profile.total) / 10 }}%</span>
            <span class="text-xs text-gray-500">{{ new Date(profile.at).toLocaleString() }}</span>
            <div class="ml-auto flex gap-2">
              <template v-if="removing === profile.id">
                <button type="button" class="btn btn-secondary text-red-500" :disabled="busy" @click="removeProfile(profile.id)">{{ label('confirmRemove') }}</button>
                <button type="button" class="btn btn-secondary" :disabled="busy" @click="removing = ''">{{ t('common.cancel') }}</button>
              </template>
              <button v-else type="button" class="btn btn-secondary" :disabled="busy" @click="removing = profile.id">{{ t('common.delete') }}</button>
            </div>
          </div>
        </div>
      </section>
      <section class="card">
        <div class="flex flex-wrap gap-3 items-center justify-between">
          <h3 class="font-semibold">{{ label('references') }}</h3>
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="busy || (form.references?.length ?? 0) >= 32"
            @click="addReference"
          >
            {{ label('addReference') }}
          </button>
        </div>
        <p>{{ label('referenceHint') }}</p>
        <div v-for="(reference, i) in form.references" :key="i" class="flex flex-col sm:flex-row gap-2">
          <input
            v-model.trim="reference.model"
            :placeholder="label('declared')"
            :aria-label="label('declared')"
            class="input sm:max-w-56"
            maxlength="96"
            required
            :disabled="busy"
          />
          <input
            v-model.trim="reference.signature"
            :placeholder="label('referenceCode')"
            :aria-label="label('referenceCode')"
            class="input font-mono min-w-0 flex-1"
            pattern="[0-9a-f]{64}"
            maxlength="64"
            required
            :disabled="busy"
          />
          <button
            type="button"
            class="btn btn-secondary"
            :disabled="busy"
            @click="form.references?.splice(i, 1)"
          >
            {{ t('common.delete') }}
          </button>
        </div>
      </section>
      <p>{{ label('adminHint') }}</p>
      <footer class="flex flex-wrap gap-3">
        <button class="btn btn-secondary mr-auto" type="button" :disabled="busy" @click="legacy = true">
          {{ label('legacy') }}
        </button>
        <button class="btn btn-secondary" type="button" :disabled="busy" @click="restore">
          {{ label('restore') }}
        </button>
        <button class="btn btn-primary" type="submit" :disabled="busy">{{ t('common.save') }}</button>
      </footer>
    </form>
    <button v-else class="btn btn-secondary" :disabled="busy" type="button" @click="load">
      {{ busy ? t('common.loading') : t('common.refresh') }}
    </button>
  </AppLayout>
</template>

<style scoped>
.settings-page {
  max-width: 1180px;
  margin: 0 auto;
  display: grid;
  gap: 20px;
  color: var(--sw-ink);
  font-size: 14px;
}
.settings-grid {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 18px;
}
.settings-page .card {
  display: grid;
  grid-template-rows: auto auto 1fr auto;
  gap: 15px;
  padding: 22px;
  border-radius: 18px;
}
.settings-page .intro {
  background: linear-gradient(110deg, #2695ff0f, transparent), var(--sw-solid);
}
p {
  font-size: 13px;
  line-height: 1.75;
  color: var(--sw-muted);
}
textarea.input {
  line-height: 1.8;
  resize: vertical;
  min-height: 165px;
}
@media (max-width: 880px) {
  .settings-grid {
    grid-template-columns: 1fr;
  }
  .settings-page .card {
    padding: 16px;
  }
}
</style>
