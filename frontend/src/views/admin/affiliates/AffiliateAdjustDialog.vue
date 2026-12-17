<template>
  <BaseDialog :show="true" :title="t('affiliate.payout.adjust')" @close="!saving && emit('close')">
    <div class="space-y-4 text-sm">
      <form class="flex gap-2" @submit.prevent="search">
        <input v-model.trim="query" class="input min-w-0" :placeholder="t('affiliate.payout.search')" :disabled="saving || loading" />
        <button type="submit" class="btn btn-secondary shrink-0" :disabled="saving || loading || !query">{{ t('common.search') }}</button>
      </form>
      <p v-if="loading" role="status">{{ t('common.loading') }}</p>
      <p v-else-if="searched && !users.length && !target">{{ t('affiliate.payout.empty') }}</p>
      <button v-for="user in users" :key="user.id" class="btn btn-secondary w-full break-all" @click="select(user)">
        #{{ user.id }} · {{ user.email }}
      </button>
      <form v-if="target" class="space-y-4" @submit.prevent="submit">
        <div class="space-y-2 rounded-xl bg-gray-50 p-4 dark:bg-dark-800">
          <strong class="block break-all">#{{ target.id }} · {{ target.email }}</strong>
          <p>{{ t('affiliate.payout.available') }} · {{ displayAmount(quota.toFixed(8)) }}</p>
          <p class="text-xs leading-5 text-gray-500">{{ t('affiliate.payout.adjustHint') }}</p>
        </div>
        <fieldset :disabled="saving" class="space-y-3">
          <div class="flex gap-2">
            <select v-model="direction" class="input max-w-32" :aria-label="t('affiliate.payout.adjust')">
              <option value="+">{{ t('affiliate.payout.credit') }}</option>
              <option value="-">{{ t('affiliate.payout.debit') }}</option>
            </select>
            <input v-model.trim="amount" class="input" inputmode="decimal" :placeholder="t('affiliate.payout.adjustAmount')" required />
          </div>
          <label class="block">{{ t('affiliate.payout.adjustReason') }}
            <input v-model.trim="reason" class="input mt-1" maxlength="300" required />
          </label>
          <button class="btn btn-primary w-full" type="submit" :disabled="!validAmount(amount) || !reason || (direction === '-' && Number(amount) > quota)">
            {{ t('affiliate.payout.confirmAdjust') }} {{ direction }}{{ amount }}
          </button>
        </fieldset>
      </form>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { affiliatesAPI, type SimpleUser } from '@/api/admin/affiliates'
import { displayAmount, payoutAPI, payoutError, payoutKey, validAmount } from '@/api/affiliatePayout'
import { extractApiErrorCode } from '@/utils/apiError'

const emit = defineEmits<{ close: []; changed: [] }>()
const { t } = useI18n()
const app = useAppStore()
const auth = useAuthStore()
const query = ref('')
const users = ref<SimpleUser[]>([])
const target = ref<SimpleUser>()
const quota = ref(0)
const amount = ref('')
const reason = ref('')
const direction = ref('+')
const saving = ref(false)
const loading = ref(false)
const searched = ref(false)
watch(query, () => { users.value = []; target.value = undefined; searched.value = false })
async function search() {
  if (!query.value || saving.value || loading.value) return
  target.value = undefined
  loading.value = true
  try {
    users.value = await affiliatesAPI.lookupUsers(query.value)
    searched.value = true
  } catch (err) { app.showError(t(payoutError(err))) }
  finally { loading.value = false }
}
async function select(user: SimpleUser) {
  users.value = []
  loading.value = true
  amount.value = reason.value = ''
  direction.value = '+'
  try {
    quota.value = (await affiliatesAPI.getUserOverview(user.id)).available_quota
    target.value = user
  } catch (err) {
    if (extractApiErrorCode(err) === 'USER_NOT_FOUND') {
      quota.value = 0
      target.value = user
    } else app.showError(t(payoutError(err)))
  } finally { loading.value = false }
}
// Keep only the opaque key across a timeout or reload. The server binds it to the full adjustment.
const keys = new Map<string, string>()
async function submit() {
  if (!target.value || saving.value || !validAmount(amount.value) || !reason.value) return
  const id = target.value.id
  const delta = (direction.value === '-' ? '-' : '') + amount.value
  const name = ['affiliate-adjust', auth.user?.id, id, delta].join(':')
  let key = keys.get(name) ?? payoutKey()
  try {
    key = sessionStorage.getItem(name) || key
    sessionStorage.setItem(name, key)
  } catch { /* In-memory retry protection still applies. */ }
  keys.set(name, key)
  saving.value = true
  try {
    await payoutAPI.adjust(id, delta, reason.value, key)
    app.showSuccess(t('affiliate.payout.saved'))
    emit('changed')
    emit('close')
  } catch (err) {
    app.showError(t(payoutError(err)))
    const status = (err as { status?: number }).status
    if (!status || status >= 500 || status === 408) return
  } finally { saving.value = false }
  keys.delete(name)
  try { sessionStorage.removeItem(name) } catch { /* Storage disabled. */ }
}
</script>
