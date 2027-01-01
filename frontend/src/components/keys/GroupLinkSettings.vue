<template>
  <details class="mt-4 rounded-xl border border-sky-200/70 bg-sky-50/40 p-4 dark:border-sky-900 dark:bg-sky-950/20" @toggle="onToggle">
    <summary class="cursor-pointer font-medium text-sky-800 dark:text-sky-300">{{ t('keys.routing.adminTitle') }}</summary>
    <p class="my-3 text-xs leading-5 text-gray-500 dark:text-gray-400">{{ t('keys.routing.adminHint') }}</p>
    <p v-if="message" role="status" class="text-sm text-amber-600">{{ message }}</p>
    <div v-if="link" class="space-y-3">
      <div class="grid gap-3 md:grid-cols-2">
        <div>
          <label for="link-images" class="input-label">{{ t('keys.routing.imagePool') }}</label>
          <Select id="link-images" v-model="link.image_group_id" :options="imageOptions" :disabled="saving" />
        </div>
        <div>
          <label for="link-luna" class="input-label">{{ t('keys.routing.lunaPool') }}</label>
          <Select id="link-luna" v-model="link.luna_group_id" :options="lunaOptions" :disabled="saving" />
        </div>
      </div>
      <div>
        <label for="link-models" class="input-label">{{ t('keys.routing.catalog') }}</label>
        <input id="link-models" v-model="catalog" :disabled="saving" class="input w-full font-mono text-sm" placeholder="gpt-6.3-astra, gpt-6.2-sol" />
        <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t('keys.routing.catalogHint') }}</p>
      </div>
      <button type="button" class="btn btn-primary btn-sm" :disabled="saving" @click="save">{{ t('keys.routing.saveLinks') }}</button>
    </div>
    <p v-else-if="!message" class="text-sm">{{ t('common.loading') }}</p>
  </details>
</template>

<script setup lang="ts">
import { ref, computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { getAll } from '@/api/admin/groups'
import { getAdminLinks, saveGroupLink, type GroupLink } from '@/api/linkedGroups'
import type { AdminGroup } from '@/types'
import Select from '@/components/common/Select.vue'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ groupId: number }>()
const { t } = useI18n()
const app = useAppStore()
const link = ref<GroupLink>()
const choices = ref<AdminGroup[]>([])
const catalog = ref('')
const saving = ref(false)
const message = ref('')
const options = (image: boolean) => [
  { label: t('keys.routing.none'), value: 0 },
  ...choices.value.filter(g => image ? g.allow_image_generation && g.id !== link.value?.luna_group_id : g.id !== link.value?.image_group_id)
    .map(g => ({ label: g.name, value: g.id }))
]
const imageOptions = computed(() => options(true))
const lunaOptions = computed(() => options(false))

async function onToggle(event: Event) {
  if (!(event.target as HTMLDetailsElement).open || link.value) return
  message.value = ''
  try {
    const [groups, links] = await Promise.all([getAll('openai'), getAdminLinks()])
    if (links.some(l => [l.image_group_id, l.luna_group_id].includes(props.groupId))) {
      message.value = t('keys.routing.isTarget')
      return
    }
    choices.value = groups.filter(g => g.id !== props.groupId && !g.is_exclusive && g.subscription_type === 'standard' &&
      !links.some(l => l.group_id === g.id))
    link.value = links.find(l => l.group_id === props.groupId) ?? {
      group_id: props.groupId, image_group_id: 0, luna_group_id: 0, luna_ready: false, catalog_models: []
    }
    catalog.value = (link.value.catalog_models ?? []).join(', ')
  } catch {
    message.value = t('admin.groups.failedToLoad')
  }
}

async function save() {
  if (saving.value || !link.value) return
  saving.value = true
  message.value = ''
  try {
    await saveGroupLink({ ...link.value, catalog_models: catalog.value.split(/[，,\s]+/).filter(Boolean) })
    app.showSuccess(t('keys.routing.linksSaved'))
  } catch {
    message.value = t('keys.routing.linkError')
  } finally {
    saving.value = false
  }
}
</script>
