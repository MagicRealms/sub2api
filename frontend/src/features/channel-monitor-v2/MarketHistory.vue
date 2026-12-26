<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import { groupHistoryState, type GroupHistorySlot } from './groupCardHistory'
import { formatMonitorPercent, type HealthDisplayMode } from './monitorFormat'

defineProps<{ slots: GroupHistorySlot[]; mode: HealthDisplayMode; interactive?: boolean; active?: number }>()
const emit = defineEmits<{ select: [slot: GroupHistorySlot] }>()
const { t, locale } = useI18n()
const formatter = computed(
  () =>
    new Intl.DateTimeFormat(locale.value, {
      timeZone: 'Asia/Shanghai',
      month: '2-digit',
      day: '2-digit',
      hour: '2-digit',
      minute: '2-digit',
      hourCycle: 'h23'
    })
)
function tip(slot: GroupHistorySlot) {
  const rate = slot.bucket?.metrics.success_rate
  const info = slot.probe
    ? t('channelMonitorV2.cards.probe', { model: slot.probe.model })
    : rate != null
      ? t('channelMonitorV2.metrics.successRateValue', { value: formatMonitorPercent(rate) })
      : t('channelMonitorV2.cards.noTraffic')
  return formatter.value.format(slot.start) + ' – ' + formatter.value.format(slot.end) + ' · ' + info
}
</script>

<template>
  <span class="market-history" :class="{ interactive }">
    <component
      :is="interactive ? 'button' : 'span'"
      v-for="slot in slots"
      :key="slot.start"
      :type="interactive ? 'button' : undefined"
      :title="tip(slot)"
      :aria-label="interactive ? tip(slot) : undefined"
      :aria-pressed="interactive ? slot.start === active : undefined"
      :data-state="groupHistoryState(slot, mode)"
      :class="{ probed: slot.probe }"
      @click="interactive && emit('select', slot)"
      @focus="interactive && emit('select', slot)"
      @mouseenter="interactive && emit('select', slot)"
    />
  </span>
</template>

<style scoped>
.market-history {
  display: flex;
  gap: 3px;
  align-items: stretch;
  min-width: 0;
  height: 20px;
  width: 100%;
}
.market-history > * {
  position: relative;
  min-width: 0;
  flex: 1;
  border-radius: 4px;
  background: var(--color);
  transition:
    opacity 0.15s,
    transform 0.15s;
}
.market-history > *:hover {
  transform: scaleY(1.15);
  opacity: 0.8;
}
.interactive {
  height: 26px;
}
.interactive [aria-pressed='true'] {
  outline: 2px solid var(--blue);
  outline-offset: 2px;
  z-index: 1;
}
@media (max-width: 600px) {
  .market-history {
    gap: 2px;
  }
}
</style>
