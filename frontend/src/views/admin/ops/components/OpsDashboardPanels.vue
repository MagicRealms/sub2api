<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import OpsAccountStatsCard from './OpsAccountStatsCard.vue'
import OpsAlertEventsCard from './OpsAlertEventsCard.vue'
import OpsSystemLogTable from './OpsSystemLogTable.vue'
import OpsOpenAITokenStatsCard from './OpsOpenAITokenStatsCard.vue'

const props = defineProps<{
  timeRange: string
  customStartTime?: string | null
  customEndTime?: string | null
  showAlertEvents: boolean
  showTokenStats: boolean
  platform: string
  groupId: number | null
  refreshToken: number
}>()

const { t } = useI18n()
const panels = computed(() => ([
  { id: 'alerts', title: t('admin.ops.alertEvents.title'), icon: 'bell', visible: props.showAlertEvents },
  { id: 'logs', title: t('admin.ops.systemLogs.title'), icon: 'terminal', visible: true },
  { id: 'tokens', title: t('admin.ops.openaiTokenStats.title'), icon: 'trendingUp', visible: props.showTokenStats },
  { id: 'accounts', title: t('admin.ops.accountStats.title'), icon: 'server', visible: props.showTokenStats },
  { id: 'groups', title: t('admin.ops.groupStats.title'), icon: 'cube', visible: props.showTokenStats }
] as const).filter(panel => panel.visible))
const selected = ref<typeof panels.value[number]['id'] | null>(null)
const activePanel = computed(() => panels.value.find(panel => panel.id === selected.value))
</script>

<template>
  <div class="grid grid-cols-2 items-center gap-2 min-[380px]:flex min-[380px]:flex-wrap">
    <button
      v-for="panel in panels"
      :key="panel.id"
      type="button"
      aria-haspopup="dialog"
      :data-testid="`ops-open-${panel.id}`"
      class="inline-flex h-9 items-center justify-center gap-1.5 whitespace-nowrap rounded-lg border border-gray-200 bg-white px-2 text-xs font-semibold text-gray-700 transition-colors hover:border-primary-300 hover:bg-primary-50 hover:text-primary-700 focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-primary-500 sm:h-8 sm:px-3 dark:border-dark-600 dark:bg-dark-700 dark:text-gray-200 dark:hover:border-primary-500 dark:hover:bg-dark-600"
      @click="selected = panel.id"
    >
      <Icon :name="panel.icon" size="sm" aria-hidden="true" class="hidden text-primary-600 dark:text-primary-400 sm:block" />
      {{ panel.title }}
    </button>
  </div>

  <BaseDialog
    :show="!!activePanel"
    :title="activePanel?.title ?? ''"
    width="extra-wide"
    :close-on-click-outside="true"
    @close="selected = null"
  >
    <OpsAlertEventsCard v-if="activePanel?.id === 'alerts'" :group-id="groupId" />
    <OpsSystemLogTable
      v-else-if="activePanel?.id === 'logs'"
      :platform-filter="platform"
      :group-id="groupId"
      :refresh-token="refreshToken"
    />
    <OpsOpenAITokenStatsCard
      v-else-if="activePanel?.id === 'tokens'"
      :platform-filter="platform"
      :group-id-filter="groupId"
    />
    <OpsAccountStatsCard
      v-else-if="activePanel?.id === 'accounts' || activePanel?.id === 'groups'"
      :key="activePanel.id"
      :by-group="activePanel.id === 'groups'"
      :platform="platform"
      :group-id="groupId"
      :time-range="timeRange"
      :custom-start-time="customStartTime"
      :custom-end-time="customEndTime"
    />
  </BaseDialog>
</template>
