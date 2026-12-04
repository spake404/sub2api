<template>
  <AppLayout>
    <div
      data-testid="security-access-shell"
      class="mx-auto w-full max-w-[1260px] space-y-6 pb-8"
    >
      <header class="flex flex-wrap items-end justify-between gap-4 px-1 pt-1">
        <div>
          <p class="text-[11px] font-medium uppercase tracking-[0.2em] text-[var(--ed-text-muted)]">
            {{ t('editorial.security.eyebrow') }}
          </p>
          <h1 class="editorial-serif mt-1.5 text-3xl font-semibold tracking-tight sm:text-[42px] sm:leading-[1.14]">
            {{ t('editorial.security.heroTitle') }}
          </h1>
          <p class="mt-2 text-sm text-[var(--ed-text-secondary)]">
            {{ t('editorial.security.heroSubtitle') }}
          </p>
        </div>
      </header>

      <section
        data-testid="security-auth-bindings-panel"
        class="card border border-[var(--ed-border)] bg-[var(--ed-surface)] p-6"
      >
        <ProfileIdentityBindingsSection
          :user="user"
          :linuxdo-enabled="linuxdoOAuthEnabled"
          :dingtalk-enabled="dingtalkOAuthEnabled"
          :oidc-enabled="oidcOAuthEnabled"
          :oidc-provider-name="oidcOAuthProviderName"
          :wechat-enabled="wechatOAuthEnabled"
          :wechat-open-enabled="wechatOAuthOpenEnabled"
          :wechat-mp-enabled="wechatOAuthMPEnabled"
          embedded
          compact
        />
      </section>

      <div class="grid grid-cols-1 gap-6 lg:grid-cols-2">
        <ProfilePasswordForm />
        <ProfileTotpCard />
      </div>

      <ProfilePasskeyCard :enabled="passkeyEnabled" />

      <SecurityRecords />
    </div>
  </AppLayout>
</template>
<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import ProfileIdentityBindingsSection from '@/components/user/profile/ProfileIdentityBindingsSection.vue'
import ProfilePasswordForm from '@/components/user/profile/ProfilePasswordForm.vue'
import ProfileTotpCard from '@/components/user/profile/ProfileTotpCard.vue'
import ProfilePasskeyCard from '@/components/user/profile/ProfilePasskeyCard.vue'
import { isWeChatWebOAuthEnabled } from '@/api/auth'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import SecurityRecords from './SecurityRecords.vue'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const user = computed(() => authStore.user)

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
      if (!settings) return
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
