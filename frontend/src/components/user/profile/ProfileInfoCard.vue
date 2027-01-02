<template>
  <div class="member-stack">
    <section class="member-sheet" data-testid="profile-overview-hero">
      <div class="profile-overview">
        <div class="identity">
          <span class="avatar bg-gradient-to-br from-primary-500 to-primary-600">
            <img v-if="avatarUrl" :src="avatarUrl" :alt="displayName" class="h-full w-full object-cover" />
            <span v-else>{{ avatarInitial }}</span>
          </span>
          <div class="min-w-0">
            <div class="identity-name">
              <h1>{{ displayName }}</h1>
              <slot name="role"><span class="role">{{ user?.role === 'admin' ? t('profile.administrator') : user?.role === 'tester' ? t('tester.role') : t('profile.user') }}</span></slot>
              <span class="account-state" :class="{ active: user?.status === 'active' }">
                {{ t(user?.status === 'active' ? 'common.active' : 'common.disabled') }}
              </span>
            </div>
            <p v-if="primaryEmailDisplay && primaryEmailDisplay !== displayName" class="member-note">{{ primaryEmailDisplay }}</p>
          </div>
        </div>
        <dl class="member-tiles profile-metrics">
          <div class="member-tile" data-testid="profile-overview-metric-balance">
            <dt class="member-caption"><Icon name="creditCard" size="sm" />{{ t('profile.accountBalance') }}</dt>
            <dd>{{ formatCurrency(user?.balance || 0) }}</dd>
          </div>
          <div class="member-tile" data-testid="profile-overview-metric-concurrency">
            <dt class="member-caption"><Icon name="bolt" size="sm" />{{ t('profile.concurrencyLimit') }}</dt>
            <dd>{{ effectiveConcurrency ?? (user?.concurrency || 0) }}</dd>
          </div>
          <div class="member-tile" data-testid="profile-overview-metric-member-since">
            <dt class="member-caption"><Icon name="calendar" size="sm" />{{ t('profile.memberSince') }}</dt>
            <dd>{{ memberSinceLabel }}</dd>
          </div>
        </dl>
      </div>
      <slot name="navigation" />
    </section>

    <div v-show="showDetails" class="member-pair details">
      <div data-testid="profile-main-column" class="member-stack">
        <section class="member-sheet" data-testid="profile-basics-panel">
          <MemberHeading icon="userCircle" :title="t('profile.basicsTitle')" />
          <div class="member-body avatar-editor">
            <ProfileAvatarCard :user="user" embedded />
          </div>
          <div class="member-body name-editor">
            <ProfileEditForm :initial-username="user?.username || ''" embedded />
          </div>
        </section>
        <slot name="support" />
      </div>

      <div data-testid="profile-side-column" class="member-stack">
        <section class="member-sheet" data-testid="profile-auth-bindings-panel">
          <ProfileIdentityBindingsSection
            :user="user"
            :linuxdo-enabled="linuxdoEnabled"
            :dingtalk-enabled="dingtalkEnabled"
            :oidc-enabled="oidcEnabled"
            :oidc-provider-name="oidcProviderName"
            :wechat-enabled="wechatEnabled"
            :wechat-open-enabled="wechatOpenEnabled"
            :wechat-mp-enabled="wechatMpEnabled"
            embedded
            compact
          >
            <template #header>
              <MemberHeading icon="link" :title="t('profile.authBindings.title')" />
            </template>
          </ProfileIdentityBindingsSection>
        </section>
        <section v-if="sourceHints.length" class="member-sheet">
          <MemberHeading icon="infoCircle" :title="t('profile.linkedProfileSources')" />
          <div class="member-body member-note">
            <p>{{ t('profile.linkedProfileSourcesDescription') }}</p>
            <p v-for="hint in sourceHints" :key="hint.key" class="source"><Icon name="link" size="sm" />{{ hint.text }}</p>
          </div>
        </section>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import MemberHeading from '@/components/user/MemberHeading.vue'
import Icon from '@/components/icons/Icon.vue'
import ProfileAvatarCard from '@/components/user/profile/ProfileAvatarCard.vue'
import ProfileEditForm from '@/components/user/profile/ProfileEditForm.vue'
import ProfileIdentityBindingsSection from '@/components/user/profile/ProfileIdentityBindingsSection.vue'
import type { User, UserAuthBindingStatus, UserAuthProvider, UserProfileSourceContext } from '@/types'

const props = withDefaults(defineProps<{
  user: User | null
  effectiveConcurrency?: number
  showDetails?: boolean
  linuxdoEnabled?: boolean
  dingtalkEnabled?: boolean
  oidcEnabled?: boolean
  oidcProviderName?: string
  wechatEnabled?: boolean
  wechatOpenEnabled?: boolean
  wechatMpEnabled?: boolean
}>(), {
  showDetails: true,
  linuxdoEnabled: false,
  dingtalkEnabled: false,
  oidcEnabled: false,
  oidcProviderName: 'OIDC',
  wechatEnabled: false,
  wechatOpenEnabled: undefined,
  wechatMpEnabled: undefined,
})

const { t } = useI18n()

function normalizeBindingStatus(binding: boolean | UserAuthBindingStatus | undefined): boolean | null {
  if (typeof binding === 'boolean') {
    return binding
  }
  if (!binding) {
    return null
  }
  if (typeof binding.bound === 'boolean') {
    return binding.bound
  }
  return Boolean(binding.provider_subject || binding.issuer || binding.provider_key)
}

function isEmailBound(user: User | null | undefined): boolean {
  if (typeof user?.email_bound === 'boolean') {
    return user.email_bound
  }

  const nested = user?.auth_bindings?.email ?? user?.identity_bindings?.email
  const normalized = normalizeBindingStatus(nested)
  return normalized ?? false
}

const avatarUrl = computed(() => props.user?.avatar_url?.trim() || '')
const displayName = computed(() => props.user?.username?.trim() || props.user?.email?.trim() || t('profile.user'))
const primaryEmailDisplay = computed(() => {
  const email = props.user?.email?.trim() || ''
  if (!email) {
    return ''
  }
  if (email.endsWith('.invalid') && !isEmailBound(props.user)) {
    return ''
  }
  return email
})
const avatarInitial = computed(() => displayName.value.charAt(0).toUpperCase() || 'U')
const memberSinceLabel = computed(() => {
  const raw = props.user?.created_at?.trim()
  if (!raw) {
    return '-'
  }

  const date = new Date(raw)
  if (Number.isNaN(date.getTime())) {
    return '-'
  }

  return new Intl.DateTimeFormat(undefined, {
    year: 'numeric',
    month: 'short',
  }).format(date)
})

const providerLabels = computed<Record<UserAuthProvider, string>>(() => ({
  email: t('profile.authBindings.providers.email'),
  linuxdo: t('profile.authBindings.providers.linuxdo'),
  dingtalk: t('profile.authBindings.providers.dingtalk'),
  oidc: t('profile.authBindings.providers.oidc', { providerName: props.oidcProviderName }),
  wechat: t('profile.authBindings.providers.wechat'),
  github: 'GitHub',
  google: 'Google'
}))

function formatCurrency(value: number): string {
  return `$${value.toFixed(2)}`
}

function normalizeProvider(value: string): UserAuthProvider | null {
  const normalized = value.trim().toLowerCase()
  if (
    normalized === 'email' ||
    normalized === 'linuxdo' ||
    normalized === 'dingtalk' ||
    normalized === 'wechat' ||
    normalized === 'github' ||
    normalized === 'google'
  ) {
    return normalized
  }
  if (normalized === 'oidc' || normalized.startsWith('oidc:') || normalized.startsWith('oidc/')) {
    return 'oidc'
  }
  return null
}

function readObjectString(source: Record<string, unknown>, ...keys: string[]): string {
  for (const key of keys) {
    const value = source[key]
    if (typeof value === 'string' && value.trim()) {
      return value.trim()
    }
  }
  return ''
}

function resolveThirdPartySource(
  rawSource: string | UserProfileSourceContext | null | undefined
): { provider: UserAuthProvider; label: string } | null {
  if (!rawSource) {
    return null
  }

  if (typeof rawSource === 'string') {
    const provider = normalizeProvider(rawSource)
    if (!provider || provider === 'email') {
      return null
    }
    return {
      provider,
      label: providerLabels.value[provider]
    }
  }

  const sourceRecord = rawSource as Record<string, unknown>
  const provider = normalizeProvider(
    readObjectString(sourceRecord, 'provider', 'source', 'provider_type', 'auth_provider')
  )
  if (!provider || provider === 'email') {
    return null
  }

  const explicitLabel = readObjectString(
    sourceRecord,
    'provider_label',
    'label',
    'provider_name',
    'providerName'
  )

  return {
    provider,
    label: explicitLabel || providerLabels.value[provider]
  }
}

const sourceHints = computed(() => {
  const currentUser = props.user
  if (!currentUser) {
    return []
  }

  const hints: Array<{ key: string; text: string }> = []
  const avatarSource = resolveThirdPartySource(
    currentUser.profile_sources?.avatar ?? currentUser.avatar_source
  )
  const usernameSource = resolveThirdPartySource(
    currentUser.profile_sources?.username ??
      currentUser.profile_sources?.display_name ??
      currentUser.profile_sources?.nickname ??
      currentUser.display_name_source ??
      currentUser.username_source ??
      currentUser.nickname_source
  )

  if (avatarSource) {
    hints.push({
      key: 'avatar',
      text: t('profile.authBindings.source.avatar', { providerName: avatarSource.label })
    })
  }

  if (usernameSource) {
    hints.push({
      key: 'username',
      text: t('profile.authBindings.source.username', { providerName: usernameSource.label })
    })
  }

  return hints
})
</script>

<style scoped>
.profile-overview, .identity, .identity-name, .source { display: flex; align-items: center; }
.profile-overview { justify-content: space-between; gap: 20px; padding: 18px var(--pad); }
.identity { min-width: 0; gap: 15px; }
.avatar {
  display: grid;
  place-items: center;
  width: 60px;
  height: 60px;
  flex: none;
  overflow: hidden;
  border-radius: 18px;
  color: white;
  font-size: 24px;
  font-weight: 700;
  box-shadow: 0 4px 12px #15857c24;
}
.identity-name { flex-wrap: wrap; gap: 5px 9px; }
.identity-name h1 { font-size: 21px; font-weight: 700; letter-spacing: -.025em; }
.identity .member-note { margin-top: 3px; }
.account-state, .role { font-size: 12px; font-weight: 600; }
.role { border-radius: 6px; background: var(--soft); color: var(--blue); padding: 2px 7px; }
.account-state { color: #e05252; display: inline-flex; align-items: center; gap: 5px; }
.account-state.active { color: var(--success); }
.account-state::before { content: ''; width: 6px; height: 6px; border-radius: 50%; background: currentColor; }
.profile-metrics { width: clamp(500px, 54%, 800px); flex: none; }
.profile-metrics .member-tile { padding-block: 10px; }
.profile-metrics dd { margin-top: 3px; font-size: 18px; font-weight: 650; letter-spacing: -.02em; }
.profile-metrics > :first-child dd { color: var(--success); }
.name-editor { border-top: 1px solid var(--line); }
.source { margin-top: 8px; gap: 7px; color: var(--ink); }
.source svg { color: var(--blue); }
@container member (min-width: 841px) {
  .details { grid-template-columns: minmax(0, 5fr) minmax(0, 7fr); }
}
@container member (max-width: 840px) {
  .profile-overview { align-items: stretch; flex-direction: column; gap: 14px; }
  .profile-metrics { width: 100%; }
}
@container member (max-width: 540px) {
  .profile-overview { padding-block: 15px; }
  .avatar { width: 46px; height: 46px; font-size: 19px; border-radius: 14px; }
  .identity { gap: 10px; }
  .identity-name h1 { font-size: 18px; }
  .profile-metrics { grid-auto-flow: row; grid-template-columns: repeat(2, minmax(0, 1fr)); }
  .profile-metrics > :last-child { grid-column: 1/-1; display: flex; align-items: center; justify-content: space-between; }
  .profile-metrics > :last-child dd { font-size: 14px; margin: 0; }
}
</style>
