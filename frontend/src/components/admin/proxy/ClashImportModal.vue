<template>
  <BaseDialog
    :show="show"
    :title="t('admin.proxies.clash.title')"
    :close-on-escape="!busy"
    @close="close"
  >
    <div class="space-y-4 text-sm text-gray-700 dark:text-gray-300">
      <template v-if="!preview">
        <p>{{ t('admin.proxies.clash.hint') }}</p>
        <div class="flex gap-1 rounded-xl bg-gray-100 p-1 dark:bg-dark-700">
          <button
            v-for="kind in sources"
            :key="kind"
            type="button"
            :aria-pressed="mode === kind"
            :disabled="busy"
            class="flex-1 rounded-lg px-3 py-2 font-medium"
            :class="{ 'bg-white text-primary-600 shadow-sm dark:bg-dark-800 dark:text-primary-400': mode === kind }"
            @click="switchMode(kind)"
          >{{ t('admin.proxies.clash.' + kind) }}</button>
        </div>
        <label v-if="mode === 'file'" class="block cursor-pointer rounded-xl border border-dashed border-gray-300 p-5 text-center dark:border-dark-600">
          <span class="font-medium text-primary-600 dark:text-primary-400">{{ file?.name || t('common.chooseFile') }}</span>
          <span class="mt-1 block text-xs text-gray-500 dark:text-gray-400">.yaml / .yml · 2 MiB</span>
          <input type="file" class="sr-only" accept=".yaml,.yml,application/yaml,text/yaml" :disabled="busy" @change="chooseFile" />
        </label>
        <label v-else class="block">
          <span class="input-label">{{ t('admin.proxies.clash.link') }}</span>
          <input v-model.trim="url" :disabled="busy" type="password" class="input" placeholder="https://…" autocomplete="off" spellcheck="false" maxlength="8192" @keydown.enter.prevent="readSource" />
        </label>
        <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('admin.proxies.clash.privacy') }}</p>
      </template>
      <template v-else>
        <div class="flex flex-wrap items-center justify-between gap-2">
          <p class="font-medium">{{ t('admin.proxies.clash.found', { total: preview.nodes.length, skipped: preview.skipped }) }}</p>
          <button type="button" class="text-primary-600 dark:text-primary-400" :disabled="busy" @click="reset">{{ t('admin.proxies.clash.again') }}</button>
        </div>
        <input v-model.trim="search" type="search" :aria-label="t('admin.proxies.clash.filter')" :placeholder="t('admin.proxies.clash.filter')" class="input" />
        <div class="flex flex-wrap items-center justify-between gap-2 text-xs">
          <span>{{ t('admin.proxies.clash.count', { selected: selected.length, limit: preview.limit }) }}</span>
          <button type="button" class="text-primary-600 dark:text-primary-400" :disabled="busy || !filtered.length" @click="toggleVisible">
            {{ t(allVisible ? 'admin.proxies.clash.unselect' : 'admin.proxies.clash.select') }}
          </button>
        </div>
        <div class="max-h-[37vh] divide-y divide-gray-100 overflow-y-auto rounded-xl border border-gray-200 dark:divide-dark-700 dark:border-dark-600">
          <label v-for="node in filtered" :key="node.id" class="flex cursor-pointer items-center gap-3 px-3 py-3 hover:bg-gray-50 dark:hover:bg-dark-700">
            <input v-model="selected" type="checkbox" :value="node.id" :disabled="busy || (selected.length >= preview.limit && !selected.includes(node.id))" />
            <span class="min-w-0 flex-1 break-words">{{ node.name }}</span>
            <span class="badge badge-gray uppercase">{{ node.type }}</span>
          </label>
          <div v-if="!filtered.length" class="p-4 text-center">{{ t('admin.proxies.clash.empty') }}</div>
        </div>
        <p class="text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('admin.proxies.clash.next') }}</p>
      </template>
      <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ error }}</p>
    </div>
    <template #footer>
      <div class="flex flex-wrap justify-end gap-3">
        <button type="button" class="btn btn-secondary" :disabled="busy" @click="close">{{ t('common.cancel') }}</button>
        <button v-if="!preview" type="button" class="btn btn-primary" :disabled="busy || !ready" @click="readSource">
          {{ t(busy ? 'admin.proxies.clash.reading' : 'admin.proxies.clash.preview') }}
        </button>
        <button v-else type="button" class="btn btn-primary" :disabled="busy || !selected.length" @click="submit">
          {{ busy ? t('admin.proxies.dataImporting') : t('admin.proxies.clash.confirm', { count: selected.length }) }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { adminAPI } from '@/api/admin'
import type { ClashPreview } from '@/api/admin/proxies'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ show: boolean }>()
const emit = defineEmits<{ close: [], imported: [] }>()
const { t } = useI18n()
const app = useAppStore()
const sources = ['file', 'link'] as const
const mode = ref<(typeof sources)[number]>('file')
const file = ref<File | null>(null)
const url = ref('')
const preview = ref<ClashPreview | null>(null)
const selected = ref<number[]>([])
const search = ref('')
const busy = ref(false)
const error = ref('')
const ready = computed(() => mode.value === 'file' ? !!file.value : /^https:\/\//i.test(url.value))
const filtered = computed(() => (preview.value?.nodes || []).filter(n =>
  (n.name + ' ' + n.type).toLowerCase().includes(search.value.toLowerCase())
))
const allVisible = computed(() => filtered.value.every(n => selected.value.includes(n.id)))

function toggleVisible() {
  const ids = new Set(filtered.value.map(n => n.id))
  selected.value = allVisible.value
    ? selected.value.filter(id => !ids.has(id))
    : [...new Set([...selected.value, ...ids])].slice(0, preview.value?.limit)
}

function reset() {
  file.value = null
  url.value = ''
  error.value = ''
  preview.value = null
  selected.value = []
  search.value = ''
}

function switchMode(kind: (typeof sources)[number]) {
  if (mode.value === kind) return
  reset()
  mode.value = kind
}

function close() {
  if (!busy.value) emit('close')
}

watch(() => props.show, () => {
  reset()
  mode.value = 'file'
})

function chooseFile(e: Event) {
  const input = e.target as HTMLInputElement
  const picked = input.files?.[0]
  input.value = ''
  error.value = ''
  if (picked && picked.size > 2 * 1024 * 1024) {
    file.value = null
    error.value = t('admin.proxies.clash.size')
  } else {
    file.value = picked || null
  }
}

function message(e: unknown) {
  return (e as { message?: string })?.message || t('admin.proxies.dataImportFailed')
}

async function readSource() {
  if (busy.value || !ready.value) return
  busy.value = true
  error.value = ''
  try {
    preview.value = await adminAPI.proxies.previewClash(file.value ? { content: await file.value.text() } : { url: url.value })
    url.value = ''
    file.value = null
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}

async function submit() {
  if (busy.value || !preview.value || !selected.value.length) return
  busy.value = true
  error.value = ''
  try {
    const result = await adminAPI.proxies.importClash({ ticket: preview.value.ticket, ids: selected.value })
    app.showSuccess(t('admin.proxies.clash.done', result))
    emit('imported')
  } catch (e) {
    error.value = message(e)
  } finally {
    busy.value = false
  }
}
</script>
