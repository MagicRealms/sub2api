<template>
  <AppLayout>
    <div data-testid="profile-shell" class="market-theme member-page profile-page">
      <ProfileInfoCard
        :show-details="section === 'account'"
        :user="user"
        :linuxdo-enabled="linuxdoOAuthEnabled"
        :dingtalk-enabled="dingtalkOAuthEnabled"
        :oidc-enabled="oidcOAuthEnabled"
        :oidc-provider-name="oidcOAuthProviderName"
        :wechat-enabled="wechatOAuthEnabled"
        :wechat-open-enabled="wechatOAuthOpenEnabled"
        :wechat-mp-enabled="wechatOAuthMPEnabled"
      >
        <template #navigation>
          <nav class="member-tabs profile-nav" :aria-label="t('profile.title')">
            <button type="button" :aria-pressed="section === 'account'" @click="section = 'account'">
              <Icon name="user" size="sm" />{{ t('profile.detailsTab') }}
            </button>
            <button type="button" :aria-pressed="section === 'security'" @click="section = 'security'">
              <Icon name="shield" size="sm" />{{ t('profile.securityTitle') }}
            </button>
            <button v-if="user && balanceLowNotifyEnabled" type="button" :aria-pressed="section === 'alerts'" @click="section = 'alerts'">
              <Icon name="bell" size="sm" />{{ t('profile.balanceNotify.title') }}
            </button>
            <button v-if="hasMembership" type="button" data-testid="membership-tab" :aria-pressed="section === 'membership'" @click="section = 'membership'">
              <Icon name="sparkles" size="sm" />{{ locale === 'en' ? 'My membership' : '我的会员' }}
            </button>
          </nav>
        </template>
        <template v-if="contactInfo" #support>
          <aside class="member-sheet support">
            <span class="member-symbol"><Icon name="chat" size="md" /></span>
            <h2>{{ t('common.contactSupport') }}</h2>
            <p>{{ contactInfo }}</p>
          </aside>
        </template>
      </ProfileInfoCard>

      <MemberProfile
        v-if="user && hasMembership && section === 'membership'"
        :key="user.id" :membership="membership" :admin="user.role === 'admin'" :concurrency="user.concurrency"
      />

      <div v-show="section === 'security'" class="member-pair profile-security">
        <ProfilePasswordForm />
        <div class="member-stack">
          <ProfileTotpCard />
          <ProfilePasskeyCard :enabled="passkeyEnabled" />
        </div>
      </div>

      <ProfileBalanceNotifyCard
        v-show="section === 'alerts'"
        v-if="user && balanceLowNotifyEnabled"
        :enabled="user.balance_notify_enabled ?? true"
        :threshold="user.balance_notify_threshold"
        :extra-emails="user.balance_notify_extra_emails ?? []"
        :system-default-threshold="systemDefaultThreshold"
        :user-email="user.email"
      />
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import '@/styles/member-pages.css'
import { computed, defineAsyncComponent, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { apiClient } from '@/api/client'
import type { Membership } from '@/features/membership/rules'
import { Icon } from '@/components/icons'
import AppLayout from '@/components/layout/AppLayout.vue'
import ProfileBalanceNotifyCard from '@/components/user/profile/ProfileBalanceNotifyCard.vue'
import ProfileInfoCard from '@/components/user/profile/ProfileInfoCard.vue'
import ProfilePasswordForm from '@/components/user/profile/ProfilePasswordForm.vue'
import ProfileTotpCard from '@/components/user/profile/ProfileTotpCard.vue'
import ProfilePasskeyCard from '@/components/user/profile/ProfilePasskeyCard.vue'
import { isWeChatWebOAuthEnabled } from '@/api/auth'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const user = computed(() => authStore.user)

const MemberProfile = defineAsyncComponent(() => import('@/features/membership/MemberProfile.vue'))
const section = ref<'account' | 'security' | 'alerts' | 'membership'>('account')
const membership = ref<Membership>({})
const hasMembership = computed(() => !!(membership.value.live || membership.value.preview))
watch([() => user.value?.id, () => user.value?.role], async ([id], _, onCleanup) => {
  membership.value = {}
  if (section.value === 'membership') section.value = 'account'
  if (!id || authStore.isSimpleMode) return
  const controller = new AbortController()
  onCleanup(() => controller.abort())
  try {
    const { data } = await apiClient.get<Membership>('/user/membership', { signal: controller.signal })
    if (controller.signal.aborted || id !== user.value?.id) return
    membership.value = data
    if (hasMembership.value && section.value === 'account' && new URLSearchParams(window.location.search).get('tab') === 'membership') {
      section.value = 'membership'
    }
  } catch {
    // Membership visibility must not block the rest of the profile.
  }
}, { immediate: true })
const contactInfo = ref('')
const balanceLowNotifyEnabled = ref(false)
const systemDefaultThreshold = ref(0)
const linuxdoOAuthEnabled = ref(false)
const dingtalkOAuthEnabled = ref(false)
const wechatOAuthEnabled = ref(false)
const wechatOAuthOpenEnabled = ref<boolean | undefined>(undefined)
const wechatOAuthMPEnabled = ref<boolean | undefined>(undefined)
const oidcOAuthEnabled = ref(false)
const oidcOAuthProviderName = ref('OIDC')
const passkeyEnabled = ref(false)

onMounted(async () => {
  const profileRefresh = authStore.refreshUser().catch((error) => {
    console.error('Failed to refresh profile:', error)
  })

  const settingsLoad = appStore.fetchPublicSettings()
    .then((settings) => {
      if (!settings) {
        return
      }
      contactInfo.value = settings.contact_info || ''
      balanceLowNotifyEnabled.value = settings.balance_low_notify_enabled ?? false
      systemDefaultThreshold.value = settings.balance_low_notify_threshold ?? 0
      linuxdoOAuthEnabled.value = settings.linuxdo_oauth_enabled ?? false
      dingtalkOAuthEnabled.value = settings.dingtalk_oauth_enabled ?? false
      wechatOAuthEnabled.value = isWeChatWebOAuthEnabled(settings)
      wechatOAuthOpenEnabled.value = typeof settings.wechat_oauth_open_enabled === 'boolean'
        ? settings.wechat_oauth_open_enabled
        : undefined
      wechatOAuthMPEnabled.value = typeof settings.wechat_oauth_mp_enabled === 'boolean'
        ? settings.wechat_oauth_mp_enabled
        : undefined
      oidcOAuthEnabled.value = settings.oidc_oauth_enabled ?? false
      oidcOAuthProviderName.value = settings.oidc_oauth_provider_name || 'OIDC'
      passkeyEnabled.value = settings.passkey_enabled === true
    })
    .catch((error) => {
      console.error('Failed to load settings:', error)
    })

  await Promise.all([profileRefresh, settingsLoad])
})
</script>

<style scoped>
.profile-nav { padding: 10px var(--pad); border-top: 1px solid var(--line); }
.profile-security { align-items: start; }
.support { display: flex; align-items: center; flex-wrap: wrap; gap: 10px; padding: 14px var(--pad); }
.support h2 { font-size: 14px; font-weight: 650; }
.support p { font-size: 13px; color: var(--muted); margin-left: auto; }
.profile-page :deep(.input) { font-size: 14px !important; min-width: 0; }
.profile-page :deep(.btn) { font-size: 13px !important; }
.profile-page :deep(.btn-primary) { background: #087cca !important; border-color: transparent !important; }
.profile-page :deep(.btn-primary:enabled:hover) { background: #036db6 !important; }
.profile-page :deep(.input-label) { color: var(--muted); font-size: 13px; }
@container member (max-width: 540px) {
  .profile-nav { padding: 8px; }
  .profile-nav button { flex: 1 1 auto; }
  .profile-page :deep(.input) { font-size: 16px !important; }
}
</style>
