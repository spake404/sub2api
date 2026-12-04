<template>
  <AppLayout>
    <div
      data-testid="profile-shell"
      class="mx-auto w-full max-w-[1260px] space-y-6 pb-8"
    >
      <header class="flex flex-wrap items-end justify-between gap-4 px-1 pt-1">
        <div>
          <p class="text-[11px] font-medium uppercase tracking-[0.2em] text-[var(--ed-text-muted)]">
            {{ t('editorial.profile.eyebrow') }}
          </p>
          <h1 class="editorial-serif mt-1.5 text-3xl font-semibold tracking-tight sm:text-[42px] sm:leading-[1.14]">
            {{ t('editorial.profile.heroTitle') }}
          </h1>
          <p class="mt-2 text-sm text-[var(--ed-text-secondary)]">
            {{ t('editorial.profile.heroSubtitle') }}
          </p>
        </div>
      </header>

      <ProfileInfoCard
        :user="user"
        :show-auth-bindings="false"
      />

      <div
        v-if="contactInfo"
        class="card border border-[var(--ed-border)] bg-[var(--ed-surface-subtle)] p-5 sm:p-6"
      >
        <div class="flex items-center gap-4">
          <div class="rounded-xl bg-[var(--ed-ink-soft)] p-3 text-[var(--ed-ink)]">
            <Icon name="chat" size="lg" />
          </div>
          <div>
            <h3 class="text-[15px] font-semibold tracking-tight text-[var(--ed-text)]">
              {{ t('common.contactSupport') }}
            </h3>
            <p class="mt-0.5 text-sm text-[var(--ed-text-secondary)]">{{ contactInfo }}</p>
          </div>
        </div>
      </div>

      <ProfileQQBotCard />

      <ProfileBalanceNotifyCard
        v-if="user && balanceLowNotifyEnabled"
        :enabled="user.balance_notify_enabled ?? true"
        :threshold="user.balance_notify_threshold"
        :extra-emails="user.balance_notify_extra_emails ?? []"
        :system-default-threshold="systemDefaultThreshold"
        :user-email="user.email"
      />

      <section
        data-testid="profile-security-link-card"
        class="card flex flex-wrap items-center justify-between gap-4 border border-[var(--ed-border)] bg-[var(--ed-surface-subtle)] p-5 sm:p-6"
      >
        <div class="flex items-start gap-3.5">
          <div class="rounded-xl bg-[var(--ed-ink-soft)] p-2.5 text-[var(--ed-ink)]">
            <Icon name="shield" size="md" aria-hidden="true" />
          </div>
          <div>
            <h3 class="text-[15px] font-semibold tracking-tight text-[var(--ed-text)]">
              {{ t('editorial.security.navTitle') }}
            </h3>
            <p class="mt-0.5 text-sm text-[var(--ed-text-secondary)]">
              {{ t('editorial.profile.goSecurityHint') }}
            </p>
          </div>
        </div>
        <RouterLink
          to="/security-records"
          class="btn btn-secondary inline-flex items-center gap-1.5 rounded-full px-4 py-2 text-xs font-medium"
        >
          <span>{{ t('editorial.profile.goSecurityAction') }}</span>
          <Icon name="arrowRight" size="xs" aria-hidden="true" />
        </RouterLink>
      </section>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { RouterLink } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { Icon } from '@/components/icons'
import AppLayout from '@/components/layout/AppLayout.vue'
import ProfileBalanceNotifyCard from '@/components/user/profile/ProfileBalanceNotifyCard.vue'
import ProfileInfoCard from '@/components/user/profile/ProfileInfoCard.vue'
import ProfileQQBotCard from '@/components/user/profile/ProfileQQBotCard.vue'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const user = computed(() => authStore.user)

const contactInfo = ref('')
const balanceLowNotifyEnabled = ref(false)
const systemDefaultThreshold = ref(0)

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
    })
    .catch((error) => {
      console.error('Failed to load settings:', error)
    })

  await Promise.all([profileRefresh, settingsLoad])
})
</script>
