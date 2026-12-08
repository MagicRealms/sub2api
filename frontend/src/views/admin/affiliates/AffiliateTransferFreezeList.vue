<template>
  <section class="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-700">
    <div>
      <h3 class="text-sm font-semibold text-gray-900 dark:text-white">{{ t(key + '.title') }}</h3>
      <p class="mt-1 text-xs text-gray-500 dark:text-gray-400">{{ t(key + '.description') }}</p>
    </div>
    <div class="flex gap-2">
      <input v-model="keyword" class="input min-w-0 flex-1" :placeholder="t(key + '.searchPlaceholder')" :aria-label="t(key + '.searchPlaceholder')" @keydown.enter.prevent="lookup" />
      <button type="button" class="btn btn-secondary" :disabled="keyword.trim().length < 2 || searching" @click="lookup">
        {{ t('common.search') }}
      </button>
    </div>
    <p v-if="searched && !matches.length" class="text-xs text-gray-500 dark:text-gray-400">{{ t(key + '.noMatches') }}</p>
    <ul v-if="matches.length" class="divide-y divide-gray-100 rounded-lg border border-gray-200 dark:divide-dark-700 dark:border-dark-600">
      <li v-for="user in matches" :key="user.id" class="flex items-center justify-between gap-2 px-3 py-2">
        <span class="min-w-0 break-all text-sm text-gray-700 dark:text-gray-300">#{{ user.id }} · {{ user.email }} {{ user.username }}</span>
        <button type="button" class="btn btn-secondary btn-sm shrink-0" :disabled="saving || frozenIds.has(user.id)" @click="setFrozen(user.id, true)">
          {{ t(key + (frozenIds.has(user.id) ? '.alreadyFrozen' : '.freeze')) }}
        </button>
      </li>
    </ul>
    <div class="rounded-lg border border-gray-200 dark:border-dark-600">
      <p v-if="loading" class="p-3 text-sm text-gray-500">{{ t('common.loading') }}</p>
      <p v-else-if="!entries.length" class="p-3 text-sm text-gray-500 dark:text-gray-400">{{ t(key + '.empty') }}</p>
      <ul v-else class="divide-y divide-gray-100 dark:divide-dark-700">
        <li v-for="user in entries" :key="user.user_id" class="flex items-center justify-between gap-2 px-3 py-2">
          <span class="min-w-0 break-all text-sm text-gray-700 dark:text-gray-300">#{{ user.user_id }} · {{ user.email }} {{ user.username }}</span>
          <button type="button" class="btn btn-secondary btn-sm shrink-0" :disabled="saving" @click="setFrozen(user.user_id, false)">{{ t(key + '.unfreeze') }}</button>
        </li>
      </ul>
    </div>
    <Pagination v-if="total > 0" :page="page" :total="total" :page-size="pageSize" @update:page="changePage" @update:pageSize="changePageSize" />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { affiliatesAPI, type AffiliateAdminEntry, type SimpleUser } from '@/api/admin/affiliates'
import Pagination from '@/components/common/Pagination.vue'
import { useAppStore } from '@/stores/app'
import { extractApiErrorMessage } from '@/utils/apiError'

const { t } = useI18n()
const appStore = useAppStore()
const key = 'admin.settings.features.affiliate.transferFreeze'
const keyword = ref('')
const matches = ref<SimpleUser[]>([])
const entries = ref<AffiliateAdminEntry[]>([])
const searching = ref(false)
const searched = ref(false)
const loading = ref(false)
const saving = ref(false)
const page = ref(1)
const pageSize = ref(20)
const total = ref(0)
const frozenIds = computed(() => new Set(entries.value.map((entry) => entry.user_id)))
let loadSequence = 0

async function load() {
  const sequence = ++loadSequence
  loading.value = true
  try {
    const result = await affiliatesAPI.listUsers({ page: page.value, page_size: pageSize.value, transfer_frozen_only: true })
    if (sequence !== loadSequence) return
    total.value = result.total
    entries.value = result.items
    if (!entries.value.length && page.value > 1) {
      page.value = Math.max(1, Math.ceil(total.value / pageSize.value))
      await load()
    }
  } catch (error) {
    if (sequence === loadSequence) appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    if (sequence === loadSequence) loading.value = false
  }
}

async function lookup() {
  const query = keyword.value.trim()
  if (query.length < 2 || searching.value) return
  searching.value = true
  searched.value = false
  matches.value = []
  try {
    matches.value = await affiliatesAPI.lookupUsers(query)
    searched.value = true
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    searching.value = false
  }
}

async function setFrozen(userId: number, frozen: boolean) {
  if (saving.value) return
  saving.value = true
  try {
    await affiliatesAPI.setUserTransferFrozen(userId, frozen)
    if (frozen) page.value = 1
    await load()
    appStore.showSuccess(t('common.success'))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('common.error')))
  } finally {
    saving.value = false
  }
}

function changePage(value: number) {
  page.value = value
  void load()
}

function changePageSize(value: number) {
  pageSize.value = value
  page.value = 1
  void load()
}

onMounted(load)
</script>
