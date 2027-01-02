<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getModelPlaza, type ModelPlazaGroup } from '@/api/modelPlaza'
import { isTestChatModel, listTestModels } from '@/api/testCenter'
import { buildGatewayUrl } from '@/api/url'
import BaseDialog from '@/components/common/BaseDialog.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Select from '@/components/common/Select.vue'
import { platformDisplayName } from '@/constants/platformCatalog'
import type { Group, GroupPlatform } from '@/types'
import {
  ccSwitchClientNames, ccSwitchClients, ccSwitchNeedsModel, isConcreteCcSwitchModel,
  type CcSwitchClientType
} from '@/utils/ccswitchImport'

const props = defineProps<{ groups: Group[]; apiKey: string }>()
const emit = defineEmits<{
  close: []
  select: [id: number, platform: GroupPlatform, client: CcSwitchClientType, model?: string]
}>()
const { t } = useI18n()
const label = (key: string) => t('keys.ccsClientSelect.' + key)
const groupId = ref(props.groups[0].id)
const group = computed(() => props.groups.find(item => item.id === groupId.value))
const groupOptions = computed(() => props.groups.map(g => ({ value: g.id, label: g.name })))
const catalog = ref<ModelPlazaGroup[]>([])
const fallbackModels = ref<string[]>([])
const loading = ref(false)
const selected = ref('')
const model = ref('')
const isChat = (name: string) => isConcreteCcSwitchModel(name) && isTestChatModel(name) && !/\basr\b/i.test(name)
const usesCatalog = (platform: GroupPlatform) => platform === 'composite' || ccSwitchClients(platform).some(ccSwitchNeedsModel)

// Model IDs are scoped to the chosen group. A combined key's /v1/models
// response is a union and cannot safely assign models to individual groups.
watch(() => props.groups.some(g => usesCatalog(g.platform)), async (needed, _, onCleanup) => {
  if (!needed) return
  const controller = new AbortController()
  const { signal } = controller
  onCleanup(() => controller.abort())
  loading.value = true
  try {
    const data = await getModelPlaza({ signal }).catch(() => null)
    if (signal.aborted) return
    catalog.value = data?.groups ?? []
    const only = props.groups[0]
    if (props.groups.length === 1 && only.platform !== 'composite' &&
        !catalog.value.some(g => g.id === only.id && g.models.length) &&
        new URL(buildGatewayUrl('/v1/models'), window.location.href).origin === window.location.origin) {
      const names = await listTestModels({ apiKey: props.apiKey, signal }).catch(() => [])
      if (!signal.aborted) fallbackModels.value = names
    }
  } finally {
    if (!signal.aborted) loading.value = false
  }
}, { immediate: true })
// Keep vision models selectable, but prefer the newest general chat version
// for code clients when a catalog is sorted alphabetically.
function defaultChatModel(names: string[]) {
  const general = names.filter(name => !/(?:^|[-_/])(?:vision|vl|ocr|preview)(?:[-_/]|$)/i.test(name))
  return general.sort((a, b) => b.localeCompare(a, 'en', { numeric: true }))[0] ?? names[0] ?? ''
}
const clients = computed(() => {
  const route = group.value
  if (!route) return []
  const models = catalog.value.find(g => g.id === route.id)?.models.filter(m => isChat(m.name)) ?? []
  const composite = route.platform === 'composite'
  const platforms = composite && models.length
    ? [...new Set(models.map(m => m.platform))]
    : [route.platform]
  return platforms.flatMap(platform => ccSwitchClients(platform)
    .filter(client => !composite || client !== 'codex-websocket')
    .map(client => ({
      id: platform + '/' + client, platform, client,
      models: [...new Set([
        ...models.filter(m => !composite || m.platform === platform).map(m => m.name),
        ...fallbackModels.value.filter(isChat)
      ])]
    })))
})
const current = computed(() => clients.value.find(c => c.id === selected.value))
const clientLabels: Partial<Record<CcSwitchClientType, string>> = {
  'codex-http': 'codexHttp', 'codex-websocket': 'codexWebSocket', claude: 'claudeCode', gemini: 'geminiCli'
}
watch(clients, options => {
  selected.value = options.length === 1 ? options[0].id : ''
}, { immediate: true })
watch(current, option => { model.value = defaultChatModel(option?.models ?? []) }, { immediate: true })
function choose(option: typeof clients.value[number]) {
  if (!group.value) return
  if (ccSwitchNeedsModel(option.client)) {
    selected.value = option.id
    return
  }
  emit('select', group.value.id, option.platform, option.client,
    group.value.platform === 'composite' ? defaultChatModel(option.models) : undefined)
}
function confirm() {
  const option = current.value
  const value = model.value.trim()
  if (!group.value || !option || loading.value || !isChat(value)) return
  if (option.models.length && !option.models.includes(value)) return
  emit('select', group.value.id, option.platform, option.client, value)
}
</script>

<template>
  <BaseDialog :show="true" :title="label(group?.platform === 'openai' ? 'transportTitle' : 'title')" width="narrow" @close="emit('close')">
    <div class="space-y-4">
      <Select v-if="groups.length > 1" v-model="groupId" :options="groupOptions" :aria-label="t('keys.group')" data-testid="ccs-group" />
      <div v-else-if="group" class="flex items-center gap-2 text-sm text-gray-600 dark:text-gray-300">
        <PlatformIcon :platform="group.platform" size="sm" />
        {{ group.name }}
      </div>
      <div v-if="group?.platform === 'composite' && loading" role="status">{{ label('loadingModels') }}</div>
      <div v-else-if="!clients.length" role="alert">{{ label('unknown') }}</div>
      <div v-else class="grid gap-3" :class="{ 'grid-cols-2': clients.length > 1 }">
        <button v-for="option in clients" :key="option.id" type="button"
          :data-client="option.client" :aria-pressed="selected === option.id" @click="choose(option)"
          class="flex flex-col items-center gap-2 rounded-xl border p-4 text-center transition-colors hover:border-primary-400"
          :class="selected === option.id ? 'border-primary-400 bg-primary-50 dark:bg-primary-900/25' : 'border-gray-200 dark:border-dark-600'">
          <PlatformIcon :platform="option.platform" size="lg" />
          <span class="font-medium text-gray-900 dark:text-white">{{ clientLabels[option.client] ? label(clientLabels[option.client]!) : ccSwitchClientNames[option.client] }}</span>
          <span class="text-xs text-gray-500 dark:text-gray-400">
            {{ clientLabels[option.client] ? label(clientLabels[option.client] + 'Desc') : platformDisplayName(option.platform) }}
            <template v-if="option.client === 'opencode'"> · {{ label('compatible') }}</template>
          </span>
        </button>
      </div>
      <div v-if="current && ccSwitchNeedsModel(current.client)" class="space-y-2">
        <p class="text-sm font-medium">{{ label('model') }}</p>
        <p v-if="loading" role="status" class="text-sm text-gray-500">{{ label('loadingModels') }}</p>
        <Select v-else-if="current.models.length" v-model="model" :aria-label="label('model')" data-testid="ccs-model"
          :options="current.models.map(name => ({ value: name, label: name }))" />
        <input v-else v-model.trim="model" :aria-label="label('model')" class="input w-full" maxlength="256" :placeholder="label('enterModel')" />
      </div>
    </div>
    <template #footer>
      <div class="flex justify-end gap-2">
        <button type="button" class="btn btn-secondary" @click="emit('close')">{{ t('common.cancel') }}</button>
        <button v-if="current && ccSwitchNeedsModel(current.client)" type="button" data-testid="ccs-confirm"
          class="btn btn-primary" :disabled="loading || !isChat(model)" @click="confirm">
          {{ label('open') }} {{ ccSwitchClientNames[current.client] }}
        </button>
      </div>
    </template>
  </BaseDialog>
</template>
