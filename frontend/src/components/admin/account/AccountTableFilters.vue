<template>
  <div class="account-filters">
    <SearchInput
      :model-value="searchQuery" class="min-w-0"
      :placeholder="t('admin.accounts.searchAccounts')"
      @update:model-value="$emit('update:searchQuery', $event)"
      @search="$emit('change')"
    />
    <button type="button" class="btn btn-secondary gap-1.5" data-test="more-account-filters"
      :aria-expanded="expanded" :class="{ 'active-filter': expanded || extraCount }" @click="expanded = !expanded">
      <Icon name="filter" size="sm" />{{ t('admin.accounts.console.filters') }}
      <span v-if="extraCount">{{ extraCount }}</span>
      <Icon :name="expanded ? 'chevronUp' : 'chevronDown'" size="xs" />
    </button>
    <Select :model-value="filters.platform" class="min-w-0" :options="pOpts" @update:model-value="updatePlatform" @change="$emit('change')" />
    <Select :model-value="filters.group" class="min-w-0" :options="gOpts" @update:model-value="updateGroup" @change="$emit('change')" />
    <Select :model-value="filters.status" class="min-w-0" :options="sOpts" @update:model-value="updateStatus" @change="$emit('change')" />
    <button type="button" class="reset-filter" data-test="reset-account-filters" :disabled="!hasFilters" @click="reset">
      <Icon name="refresh" size="sm" />{{ t('admin.accounts.console.clear') }}
    </button>
    <div v-if="expanded" class="col-span-full grid grid-cols-2 gap-2 sm:max-w-md">
      <Select :model-value="filters.type" class="min-w-0" :options="tOpts" @update:model-value="updateType" @change="$emit('change')" />
      <Select :model-value="filters.privacy_mode" class="min-w-0" :options="privacyOpts" @update:model-value="updatePrivacyMode" @change="$emit('change')" />
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Select from '@/components/common/Select.vue'
import SearchInput from '@/components/common/SearchInput.vue'
import Icon from '@/components/icons/Icon.vue'
import type { AdminGroup } from '@/types'
import { CONCRETE_PLATFORM_OPTIONS } from '@/constants/platforms'
const props = defineProps<{ searchQuery: string; filters: Record<string, any>; groups?: AdminGroup[] }>()
const emit = defineEmits(['update:searchQuery', 'update:filters', 'change']); const { t } = useI18n()
const expanded = ref(false)
const extraCount = computed(() => [props.filters.type, props.filters.privacy_mode].filter(Boolean).length)
const hasFilters = computed(() => Boolean(props.searchQuery || props.filters.platform || props.filters.group || props.filters.status || extraCount.value))
function reset() {
  emit('update:filters', { platform: '', group: '', status: '', type: '', privacy_mode: '' })
  emit('update:searchQuery', '')
}
const updatePlatform = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, platform: value }) }
const updateType = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, type: value }) }
const updateStatus = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, status: value }) }
const updatePrivacyMode = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, privacy_mode: value }) }
const updateGroup = (value: string | number | boolean | null) => { emit('update:filters', { ...props.filters, group: value }) }
const pOpts = computed(() => [{ value: '', label: t('admin.accounts.allPlatforms') }, ...CONCRETE_PLATFORM_OPTIONS])
const tOpts = computed(() => [{ value: '', label: t('admin.accounts.allTypes') }, { value: 'oauth', label: t('admin.accounts.oauthType') }, { value: 'setup-token', label: t('admin.accounts.setupToken') }, { value: 'apikey', label: t('admin.accounts.apiKey') }, { value: 'bedrock', label: 'AWS Bedrock' }])
const sOpts = computed(() => [{ value: '', label: t('admin.accounts.allStatus') }, { value: 'active', label: t('admin.accounts.status.active') }, { value: 'inactive', label: t('admin.accounts.status.inactive') }, { value: 'error', label: t('admin.accounts.status.error') }, { value: 'rate_limited', label: t('admin.accounts.status.rateLimited') }, { value: 'temp_unschedulable', label: t('admin.accounts.status.tempUnschedulable') }, { value: 'unschedulable', label: t('admin.accounts.status.unschedulable') }])
const privacyOpts = computed(() => [
  { value: '', label: t('admin.accounts.allPrivacyModes') },
  { value: '__unset__', label: t('admin.accounts.privacyUnset') },
  { value: 'training_off', label: 'Privacy' },
  { value: 'training_set_cf_blocked', label: 'CF' },
  { value: 'training_set_failed', label: 'Fail' }
])
const gOpts = computed(() => [
  { value: '', label: t('admin.accounts.allGroups') },
  { value: 'ungrouped', label: t('admin.accounts.ungroupedGroup') },
  ...(props.groups || []).map(g => ({ value: String(g.id), label: g.name }))
])
</script>

<style scoped>
.account-filters {
  @apply grid min-w-0 grid-cols-2 items-center gap-2;
}
.reset-filter {
  @apply inline-flex min-h-9 items-center justify-center gap-1 rounded-xl px-2 text-xs font-medium text-gray-600 transition-colors hover:bg-white hover:text-sky-600 disabled:opacity-50 dark:text-dark-300 dark:hover:bg-dark-700;
}
.active-filter { @apply border-sky-200 bg-sky-50 text-sky-700 dark:border-sky-800 dark:bg-sky-900/30 dark:text-sky-300; }
@container (min-width: 840px) {
  .account-filters { grid-template-columns: minmax(12rem, 1.7fr) minmax(8rem, 1fr) minmax(9rem, 1.15fr) minmax(8rem, 1fr) auto auto; }
  .account-filters > button:first-of-type { grid-column: 5; grid-row: 1; }
}
</style>
