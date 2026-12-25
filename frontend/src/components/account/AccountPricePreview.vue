<template>
  <div v-if="models.length" class="rounded-xl border border-gray-200 px-4 py-3 text-xs dark:border-dark-600">
    <div class="flex items-center justify-between gap-2">
      <strong>计费预览 · 每百万 tokens</strong>
      <RouterLink class="text-primary-600" to="/admin/price-book" target="_blank">定价管理 ↗</RouterLink>
    </div>
    <p v-if="warning" class="mt-2 text-amber-600">{{ warning }}</p>
    <div v-else class="mt-2 max-h-36 space-y-2 overflow-y-auto">
      <div v-for="(row, i) in lines" :key="i" class="break-words">
        {{ row.group_name }} · {{ row.model }} · {{ sources[row.source] }}
        <strong v-if="row.issue" class="text-amber-600">{{ row.issue }}，可保存账号，需核价后使用</strong>
        <span v-else-if="row.rates" class="text-emerald-600">
          {{ row.card }} · 输入 {{ price(row.rates.input, row.currency) }} /
          输出 {{ price(row.rates.output, row.currency) }} · 基础倍率 {{ row.rate }}×，折后输入
          {{ price(row.rates.input * row.rate, row.currency) }}
        </span>
      </div>
    </div>
    <p class="mt-1 text-gray-500">默认档预览，实际结算还受个人倍率、路由和时段影响。</p>
  </div>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { priceBook, price, sources, type BookLine } from '@/api/admin/priceBook'

const props = defineProps<{ models: string[]; groups: number[] }>()
const lines = ref<BookLine[]>([])
const warning = ref('')
watch(() => JSON.stringify([props.models, props.groups]), (_, __, cleanup) => {
  let cancelled = false
  lines.value = []
  if (!props.models.length) return
  warning.value = '正在核对价卡…'
  const timer = setTimeout(async () => {
    try {
      const data = await priceBook.preview([...new Set(props.models)], props.groups)
      if (!cancelled) {
        lines.value = data
        warning.value = data.length ? '' : '请在定价管理中核对具体型号'
      }
    } catch {
      if (!cancelled) warning.value = '价格预览不可用，请在定价管理中核对'
    }
  }, 420)
  cleanup(() => { cancelled = true; clearTimeout(timer) })
}, { immediate: true })
</script>
