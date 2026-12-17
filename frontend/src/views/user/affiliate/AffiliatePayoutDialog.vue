<template>
  <BaseDialog :show="true" :title="t('affiliate.payout.title')" @close="!sending && emit('close')">
    <div class="space-y-4 text-sm">
      <div class="rounded-xl bg-primary-50 p-4 dark:bg-primary-900/20">
        <div class="flex items-center justify-between gap-2">
          <span>{{ t('affiliate.payout.available') }}</span>
          <strong class="text-xl tabular-nums">{{ displayAmount(available) }}</strong>
        </div>
        <p class="mt-2 text-xs leading-5 text-gray-600 dark:text-gray-300">{{ t('affiliate.payout.hint') }}</p>
      </div>
      <p v-if="open" role="status" class="text-amber-600">{{ t('affiliate.payout.PAYOUT_OPEN') }}</p>
      <form v-else-if="ready && quota > 0" class="space-y-3" @submit.prevent="submit">
        <fieldset :disabled="sending" class="space-y-3">
          <div class="flex items-end gap-2">
            <label class="min-w-0 flex-1">{{ t('affiliate.payout.amount') }}
              <input v-model.trim="amount" inputmode="decimal" class="input mt-1" placeholder="0.00" required />
            </label>
            <button class="btn btn-secondary" type="button" @click="amount = available">{{ t('affiliate.payout.all') }}</button>
          </div>
          <label class="block">{{ t('affiliate.payout.method') }}
            <select v-model="method" class="input mt-1">
              <option value="alipay">{{ t('affiliate.payout.alipay') }}</option>
              <option value="wechat">{{ t('affiliate.payout.wechat') }}</option>
            </select>
          </label>
          <label class="block">{{ t('affiliate.payout.upload') }}
            <input type="file" class="input mt-1 cursor-pointer" accept="image/png,image/jpeg" required @change="choose" />
          </label>
          <img v-if="preview" class="mx-auto max-h-48 rounded-lg" :src="preview" :alt="t('affiliate.payout.code')" />
          <button type="submit" class="btn btn-primary w-full" :disabled="!file || !validAmount(amount) || Number(amount) > quota">
            {{ t('affiliate.payout.submit') }}
          </button>
        </fieldset>
      </form>
      <div class="flex items-center justify-between">
        <h3 class="font-semibold">{{ t('affiliate.payout.history') }}</h3>
        <button class="btn btn-secondary btn-sm" :disabled="loading || sending" @click="refresh">{{ t('common.refresh') }}</button>
      </div>
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <p v-else-if="!rows.length && ready" class="text-gray-500">{{ t('affiliate.payout.empty') }}</p>
      <article v-for="row in rows" :key="row.id" class="space-y-1 border-t border-gray-100 pt-3 dark:border-dark-700">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <strong>{{ displayAmount(row.amount) }} · {{ t('affiliate.payout.' + row.method) }}</strong>
          <span :class="['badge', row.status === 'paid' ? 'badge-success' : 'badge-gray']">{{ t('affiliate.payout.' + row.status) }}</span>
        </div>
        <p class="text-xs text-gray-500">#{{ row.id }} · {{ formatDateTime(row.created_at) }}</p>
        <p v-if="row.rejection_reason" class="break-words text-red-600">{{ row.rejection_reason }}</p>
      </article>
      <div v-if="pages > 1" class="flex items-center justify-between">
        <button class="btn btn-secondary" :disabled="page <= 1 || loading" @click="load(page - 1)">←</button>
        <span>{{ page }} / {{ pages }}</span>
        <button class="btn btn-secondary" :disabled="page >= pages || loading" @click="load(page + 1)">→</button>
      </div>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import { formatDateTime } from '@/utils/format'
import { displayAmount, payoutAPI, payoutError, payoutKey, validAmount, type Payout, type PayoutMethod } from '@/api/affiliatePayout'

const props = defineProps<{ quota: number }>()
const emit = defineEmits<{ close: []; refresh: [] }>()
const { t } = useI18n()
const app = useAppStore()
const available = computed(() => props.quota.toFixed(8).replace(/\.?0+$/, ''))
const amount = ref('')
const file = ref<File>()
const preview = ref('')
const method = ref<PayoutMethod>('alipay')
const rows = ref<Payout[]>([])
const loading = ref(false)
const ready = ref(false)
const sending = ref(false)
const open = ref(false)
const page = ref(1)
const pages = ref(1)
let key = payoutKey()
watch([amount, file, method], () => { key = payoutKey() })
function clearFile() {
  if (preview.value) URL.revokeObjectURL(preview.value)
  preview.value = ''
  file.value = undefined
}
function choose(event: Event) {
  clearFile()
  const input = event.target as HTMLInputElement
  const image = input.files?.[0]
  if (!image) return
  if (!['image/png', 'image/jpeg'].includes(image.type) || image.size > 2 * 1024 * 1024) {
    input.value = ''
    app.showError(t('affiliate.payout.PAYOUT_CODE_INVALID'))
    return
  }
  file.value = image
  preview.value = URL.createObjectURL(image)
}
async function load(target: number) {
  loading.value = true
  try {
    const data = await payoutAPI.list(target)
    rows.value = data.items
    pages.value = data.pages
    page.value = target
    if (target === 1) {
      open.value = rows.value.some(row => ['pending', 'approved'].includes(row.status))
      ready.value = true
    }
  } catch (err) { app.showError(t(payoutError(err))) }
  finally { loading.value = false }
}
function refresh() {
  emit('refresh')
  void load(1)
}
async function submit() {
  if (!file.value || sending.value || loading.value || !validAmount(amount.value) || Number(amount.value) > props.quota) return
  sending.value = true
  try {
    await payoutAPI.submit(amount.value, method.value, file.value, key)
    open.value = true
    amount.value = ''
    clearFile()
    app.showSuccess(t('affiliate.payout.submitted'))
    refresh()
  } catch (err) {
    app.showError(t(payoutError(err)))
    refresh()
  } finally { sending.value = false }
}
onMounted(() => load(1))
onUnmounted(clearFile)
</script>
