<template>
  <div class="relative min-w-0" ref="containerRef">
    <button
      type="button"
      :aria-expanded="isOpen"
      :aria-label="withTime ? t('dates.selectMinuteRange') + ' ' + displayValue : undefined"
      :class="{ 'date-picker-minute': withTime, 'date-picker-trigger-open': isOpen }"
      @click="toggle"
      class="date-picker-trigger"
    >
      <span class="date-picker-icon">
        <Icon name="calendar" size="sm" />
      </span>
      <span class="date-picker-value">
        <template v-if="withTime">{{ displayValue.slice(0, 16) }}-<wbr>{{ displayValue.slice(17) }}</template>
        <template v-else>{{ displayValue }}</template>
      </span>
      <span class="date-picker-chevron">
        <Icon
          name="chevronDown"
          size="sm"
          :class="['transition-transform duration-200', isOpen && 'rotate-180']"
        />
      </span>
    </button>
    <FloatingPanel :open="isOpen" :anchor="containerRef" align="start" :min-width="withTime ? 350 : 320" @close="isOpen = false" class="date-picker-dropdown">
        <!-- Quick presets -->
        <div class="date-picker-presets" :class="{ 'date-picker-minute-presets': withTime }">
          <button
            v-for="preset in presets"
            type="button"
            :key="preset.value"
            @click="selectPreset(preset)"
            :class="['date-picker-preset', isPresetActive(preset) && 'date-picker-preset-active']"
          >
            {{ t(preset.labelKey) }}
          </button>
        </div>

        <div class="date-picker-divider"></div>

        <!-- Custom date range inputs -->
        <div v-if="withTime" class="space-y-3 p-3">
          <label class="block">
            <span class="date-picker-label">{{ t('dates.startTime') }}</span>
            <input v-model="localStart" type="datetime-local" step="60" required
              class="date-picker-input" @input="activePreset = null" @paste="pasteMinuteRange" @keydown.enter.prevent="apply" />
          </label>
          <label class="block">
            <span class="date-picker-label">{{ t('dates.endTime') }}</span>
            <input v-model="localEnd" type="datetime-local" step="60" required
              class="date-picker-input" @input="activePreset = null" @paste="pasteMinuteRange" @keydown.enter.prevent="apply" />
          </label>
          <p v-if="!validMinutes" role="alert" class="text-xs text-red-600 dark:text-red-400">{{ t('dates.invalidMinuteRange') }}</p>
          <p v-else class="text-xs text-gray-500 dark:text-dark-400">{{ t('dates.minuteHint') }}</p>
        </div>
        <div v-else class="date-picker-custom">
          <div class="date-picker-field">
            <label class="date-picker-label">{{ t('dates.startDate') }}</label>
            <input
              type="date"
              v-model="localStartDate"
              :max="localEndDate || tomorrow()"
              class="date-picker-input"
              @change="onDateChange"
            />
          </div>
          <div class="date-picker-separator">
            <Icon name="arrowRight" size="sm" class="text-gray-400" />
          </div>
          <div class="date-picker-field">
            <label class="date-picker-label">{{ t('dates.endDate') }}</label>
            <input
              type="date"
              v-model="localEndDate"
              :min="localStartDate"
              :max="tomorrow()"
              class="date-picker-input"
              @change="onDateChange"
            />
          </div>
        </div>

        <!-- Apply button -->
        <div class="date-picker-actions" :class="{ 'date-picker-minute-actions': withTime }">
          <button v-if="withTime" type="button" class="mr-auto px-2 text-sm text-primary-600 dark:text-primary-400" @click="wholeDays">
            {{ t('dates.wholeDays') }}
          </button>
          <button type="button" @click="apply" class="date-picker-apply disabled:cursor-not-allowed disabled:opacity-50" :disabled="withTime && !validMinutes">
            {{ t(withTime ? 'dates.query' : 'dates.apply') }}
          </button>
        </div>
      </FloatingPanel>
  </div>
</template>

<script setup lang="ts">
import FloatingPanel from '@/components/common/FloatingPanel.vue'
import { DASHBOARD_TIMEZONE, dateInTimeZone, reportingDateTimeInput } from '@/utils/dashboardTime'
import { formatUsageRange, usageMinuteBounds, type UsageRange } from '@/composables/useUsageRange'
import { ref, computed, watch, onMounted, onUnmounted } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'

interface DatePreset {
  labelKey: string
  value: string
  getRange: () => { start: string; end: string }
}

interface Props extends UsageRange {
  withTime?: boolean
  timeZone?: string
}

interface Emits {
  (e: 'update:startDate', value: string): void
  (e: 'update:endDate', value: string): void
  (e: 'change', range: UsageRange & { preset: string | null }): void
}

const props = withDefaults(defineProps<Props>(), { timeZone: DASHBOARD_TIMEZONE })
const emit = defineEmits<Emits>()

const { t, locale } = useI18n()

const isOpen = ref(false)
const containerRef = ref<HTMLElement | null>(null)
const localStartDate = ref(props.startDate)
const localEndDate = ref(props.endDate)
const localStart = ref('')
const localEnd = ref('')
const activePreset = ref<string | null>('last24Hours')
const draft = computed(() => ({
  startDate: localStart.value.slice(0, 10),
  startClock: localStart.value.slice(11),
  endDate: localEnd.value.slice(0, 10),
  endClock: localEnd.value.slice(11),
}))
const validMinutes = computed(() => !!usageMinuteBounds(draft.value))

// Support pasting the displayed range into either time field.
function pasteMinuteRange(event: ClipboardEvent) {
  const text = event.clipboardData?.getData('text')?.trim()
  if (!text || !/^\d{4}(:\d{2}){4}-\d{4}(:\d{2}){4}$/.test(text)) return
  event.preventDefault()
  const [start, end] = text.split('-').map(value =>
    value.slice(0, 10).replace(/:/g, '-') + 'T' + value.slice(11))
  localStart.value = start
  localEnd.value = end
  activePreset.value = null
}

function wholeDays() {
  localStart.value = (draft.value.startDate || props.startDate) + 'T00:00'
  localEnd.value = (draft.value.endDate || props.endDate) + 'T23:59'
  activePreset.value = null
}

// Use a local calendar carrier so preset arithmetic follows the selected reporting day.
const calendarNow = () => props.timeZone
  ? new Date(`${dateInTimeZone(new Date(), props.timeZone)}T12:00:00`)
  : new Date()

const today = () => formatDateToString(calendarNow())

// Tomorrow's date - used for max date to handle timezone differences
// When user is in a timezone behind the server, "today" on server might be "tomorrow" locally
const tomorrow = () => {
  const d = calendarNow()
  d.setDate(d.getDate() + 1)
  return formatDateToString(d)
}

// Helper function to format date to YYYY-MM-DD using local timezone
const formatDateToString = (date: Date): string => {
  const year = date.getFullYear()
  const month = String(date.getMonth() + 1).padStart(2, '0')
  const day = String(date.getDate()).padStart(2, '0')
  return `${year}-${month}-${day}`
}

const presets: DatePreset[] = [
  {
    labelKey: 'dates.today',
    value: 'today',
    getRange: () => {
      const t = today()
      return { start: t, end: t }
    }
  },
  {
    labelKey: 'dates.thisWeek',
    value: 'thisWeek',
    getRange: () => {
      const start = calendarNow()
      start.setDate(start.getDate() - (start.getDay() + 6) % 7)
      return { start: formatDateToString(start), end: today() }
    }
  },
  {
    labelKey: 'dates.yesterday',
    value: 'yesterday',
    getRange: () => {
      const d = calendarNow()
      d.setDate(d.getDate() - 1)
      const yesterday = formatDateToString(d)
      return { start: yesterday, end: yesterday }
    }
  },
  {
    labelKey: 'dates.last24Hours',
    value: 'last24Hours',
    getRange: () => {
      const end = calendarNow()
      const start = new Date(end.getTime() - 24 * 60 * 60 * 1000)
      return {
        start: formatDateToString(start),
        end: formatDateToString(end)
      }
    }
  },
  {
    labelKey: 'dates.last7Days',
    value: '7days',
    getRange: () => {
      const end = today()
      const d = calendarNow()
      d.setDate(d.getDate() - 6)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last14Days',
    value: '14days',
    getRange: () => {
      const end = today()
      const d = calendarNow()
      d.setDate(d.getDate() - 13)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.last30Days',
    value: '30days',
    getRange: () => {
      const end = today()
      const d = calendarNow()
      d.setDate(d.getDate() - 29)
      const start = formatDateToString(d)
      return { start, end }
    }
  },
  {
    labelKey: 'dates.thisMonth',
    value: 'thisMonth',
    getRange: () => {
      const now = calendarNow()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 1))
      return { start, end: today() }
    }
  },
  {
    labelKey: 'dates.lastMonth',
    value: 'lastMonth',
    getRange: () => {
      const now = calendarNow()
      const start = formatDateToString(new Date(now.getFullYear(), now.getMonth() - 1, 1))
      const end = formatDateToString(new Date(now.getFullYear(), now.getMonth(), 0))
      return { start, end }
    }
  }
]

const displayValue = computed(() => {
  if (props.withTime) return formatUsageRange(props)
  if (activePreset.value) {
    const preset = presets.find((p) => p.value === activePreset.value)
    if (preset) return t(preset.labelKey)
  }

  if (localStartDate.value && localEndDate.value) {
    if (localStartDate.value === localEndDate.value) {
      return formatDate(localStartDate.value)
    }
    return `${formatDate(localStartDate.value)} - ${formatDate(localEndDate.value)}`
  }

  return t('dates.selectDateRange')
})

const formatDate = (dateStr: string): string => {
  const date = new Date(dateStr + 'T00:00:00')
  const dateLocale = locale.value === 'zh' ? 'zh-CN' : 'en-US'
  return date.toLocaleDateString(dateLocale, { month: 'short', day: 'numeric' })
}

const isPresetActive = (preset: DatePreset): boolean => {
  return activePreset.value === preset.value
}

const selectPreset = (preset: DatePreset) => {
  const range = preset.getRange()
  localStartDate.value = range.start
  localEndDate.value = range.end
  activePreset.value = preset.value
  if (props.withTime) {
    if (preset.value === 'last24Hours') {
      const now = new Date()
      localStart.value = reportingDateTimeInput(new Date(now.getTime() - (24 * 60 - 1) * 60_000))
      localEnd.value = reportingDateTimeInput(now)
    } else {
      localStart.value = range.start + 'T00:00'
      localEnd.value = range.end + 'T23:59'
    }
  }
}

const onDateChange = () => {
  // Preserve an explicitly chosen preset when equivalent ranges overlap (Sunday's
  // current week equals the last seven days; Monday's week equals today).
  const current = presets.find(preset => preset.value === activePreset.value)?.getRange()
  if (current?.start === localStartDate.value && current.end === localEndDate.value) return
  activePreset.value = null
  for (const preset of presets) {
    const range = preset.getRange()
    if (range.start === localStartDate.value && range.end === localEndDate.value) {
      activePreset.value = preset.value
      break
    }
  }
}

const toggle = () => {
  isOpen.value = !isOpen.value
}

const apply = () => {
  if (props.withTime) {
    if (!validMinutes.value) return
    emit('change', { ...draft.value, preset: activePreset.value })
    isOpen.value = false
    return
  }
  emit('update:startDate', localStartDate.value)
  emit('update:endDate', localEndDate.value)
  emit('change', {
    startDate: localStartDate.value,
    endDate: localEndDate.value,
    preset: activePreset.value
  })
  isOpen.value = false
}

const handleClickOutside = (event: MouseEvent) => {
  if (containerRef.value && !containerRef.value.contains(event.target as Node)) {
    isOpen.value = false
  }
}

const handleEscape = (event: KeyboardEvent) => {
  if (event.key === 'Escape' && isOpen.value) {
    isOpen.value = false
  }
}

// Restore the applied range after dismissal, including parent updates from Apply.
watch(isOpen, (open) => {
  if (props.withTime) {
    if (open) {
      localStart.value = props.startDate + 'T' + (props.startClock ?? '00:00')
      localEnd.value = props.endDate + 'T' + (props.endClock ?? '23:59')
      activePreset.value = null
      if (localStart.value.endsWith('T00:00') && localEnd.value.endsWith('T23:59')) {
        activePreset.value = presets.find(preset => {
          const range = preset.getRange()
          return preset.value !== 'last24Hours' && range.start === props.startDate && range.end === props.endDate
        })?.value ?? null
      }
    }
    return
  }
  if (open) return
  localStartDate.value = props.startDate
  localEndDate.value = props.endDate
  onDateChange()
}, { flush: 'post' })

// Sync local state with props
watch(
  () => props.startDate,
  (val) => {
    localStartDate.value = val
    onDateChange()
  }
)

watch(
  () => props.endDate,
  (val) => {
    localEndDate.value = val
    onDateChange()
  }
)

onMounted(() => {
  document.addEventListener('click', handleClickOutside)
  document.addEventListener('keydown', handleEscape)
  // Initialize active preset detection
  onDateChange()
})

onUnmounted(() => {
  document.removeEventListener('click', handleClickOutside)
  document.removeEventListener('keydown', handleEscape)
})
</script>

<style scoped>
.date-picker-trigger {
  @apply flex items-center gap-2;
  @apply rounded-lg px-3 py-2 text-sm;
  @apply bg-white dark:bg-dark-800;
  @apply border border-gray-200 dark:border-dark-600;
  @apply text-gray-700 dark:text-gray-300;
  @apply transition-all duration-200;
  @apply focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/30;
  @apply hover:border-gray-300 dark:hover:border-dark-500;
  @apply cursor-pointer;
}

.date-picker-trigger-open {
  @apply border-primary-500 ring-2 ring-primary-500/30;
}

.date-picker-minute {
  @apply max-w-full text-left tabular-nums;
}

.date-picker-minute .date-picker-value {
  @apply min-w-0 whitespace-normal;
  overflow-wrap: anywhere;
}

.date-picker-input[type='datetime-local'] {
  @apply block min-w-0;
  min-height: 2.5rem;
  color-scheme: light;
}

:global(.dark .date-picker-input[type='datetime-local']) {
  color-scheme: dark;
}

.date-picker-icon {
  @apply text-gray-400 dark:text-dark-400;
}

.date-picker-value {
  @apply font-medium;
}

.date-picker-chevron {
  @apply text-gray-400 dark:text-dark-400;
}

:global(.date-picker-dropdown) {
  @apply bg-white;
  @apply rounded-xl;
  @apply border border-gray-200;
  @apply shadow-lg shadow-black/10;
  @apply overflow-hidden;
}

:global(.dark .date-picker-dropdown) {
  @apply border-dark-700 bg-dark-800 shadow-black/30;
}

.date-picker-presets {
  @apply grid grid-cols-2 gap-1 p-2;
}

.date-picker-preset {
  @apply rounded-md px-3 py-1.5 text-xs font-medium;
  @apply text-gray-600 dark:text-gray-400;
  @apply hover:bg-gray-100 dark:hover:bg-dark-700;
  @apply transition-colors duration-150;
}

.date-picker-minute-presets {
  @apply grid-cols-3;
}

.date-picker-minute-presets .date-picker-preset {
  @apply min-h-8 px-1;
}

.date-picker-preset-active {
  @apply bg-primary-100 dark:bg-primary-900/30;
  @apply text-primary-700 dark:text-primary-300;
}

.date-picker-divider {
  @apply border-t border-gray-100 dark:border-dark-700;
}

.date-picker-custom {
  @apply flex items-end gap-2 p-3;
}

.date-picker-field {
  @apply min-w-0 flex-1;
}

.date-picker-label {
  @apply mb-1 block text-xs font-medium text-gray-500 dark:text-gray-400;
}

.date-picker-input {
  @apply w-full rounded-md px-2 py-1.5 text-sm;
  @apply bg-gray-50 dark:bg-dark-700;
  @apply border border-gray-200 dark:border-dark-600;
  @apply text-gray-900 dark:text-gray-100;
  @apply focus:border-primary-500 focus:outline-none focus:ring-2 focus:ring-primary-500/30;
}

.date-picker-input::-webkit-calendar-picker-indicator {
  @apply cursor-pointer opacity-60 hover:opacity-100;
  filter: invert(0.5);
}

.dark .date-picker-input::-webkit-calendar-picker-indicator {
  filter: none;
}

.date-picker-separator {
  @apply flex items-center justify-center pb-1;
}

.date-picker-actions {
  @apply flex justify-end p-2 pt-0;
}

.date-picker-minute-actions {
  @apply sticky bottom-0 border-t border-gray-100 bg-white pt-2 dark:border-dark-700 dark:bg-dark-800;
}

.date-picker-apply {
  @apply rounded-lg px-4 py-1.5 text-sm font-medium;
  @apply bg-primary-600 text-white;
  @apply hover:bg-primary-700;
  @apply transition-colors duration-150;
}

/* Dropdown animation */
.date-picker-dropdown-enter-active,
.date-picker-dropdown-leave-active {
  transition: all 0.2s ease;
}

.date-picker-dropdown-enter-from,
.date-picker-dropdown-leave-to {
  opacity: 0;
  transform: translateY(-8px);
}
</style>
