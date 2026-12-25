<template>
  <div class="editorial-shell min-h-screen">
    <!-- Background Decoration -->
    <div v-if="isAdmin" class="pointer-events-none fixed inset-0 bg-mesh-gradient"></div>

    <!-- Sidebar -->
    <AppSidebar />

    <!-- Main Content Area -->
    <div
      class="app-content relative min-h-screen transition-all duration-300"
      :class="[sidebarCollapsed ? 'lg:ml-[72px]' : 'lg:ml-64']"
    >
      <!-- Header -->
      <AppHeader />

      <!-- Main Content -->
      <main class="relative p-4 md:p-6 lg:p-8">
        <WinterPageAccent />
        <slot />
      </main>
    </div>
    <button v-if="prefs.supportButtonEnabled" type="button" class="editorial-support btn fixed z-30" @click="openSupport">
      <Icon name="chat" size="sm" aria-hidden="true" />
      {{ t('editorial.support') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import '@/styles/onboarding.css'
import '@/styles/customer-mobile.css'
import '@/styles/customer-workspace.css'
import { computed, onMounted } from 'vue'
import { useI18n } from 'vue-i18n'
import { useRouter } from 'vue-router'
import { useAppStore } from '@/stores'
import { useAuthStore } from '@/stores/auth'
import { useOnboardingTour } from '@/composables/useOnboardingTour'
import { useOnboardingStore } from '@/stores/onboarding'
import AppSidebar from './AppSidebar.vue'
import AppHeader from './AppHeader.vue'
import WinterPageAccent from '@/components/winter/WinterPageAccent.vue'
import Icon from '@/components/icons/Icon.vue'
import { useWorkbenchPreferences } from '@/composables/useWorkbenchPreferences'
import { sanitizeUrl } from '@/utils/url'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'

const appStore = useAppStore()
const { t } = useI18n()
const router = useRouter()
const { prefs } = useWorkbenchPreferences()

function openSupport() {
  const url = sanitizeUrl(appStore.contactInfo)
  if (url) {
    window.open(url, '_blank', 'noopener,noreferrer')
  } else if (appStore.contactInfo.trim()) {
    appStore.showInfo(appStore.contactInfo)
  } else if (isFeatureFlagEnabled(FeatureFlags.supportTickets)) {
    router.push('/support')
  } else {
    appStore.showInfo(t('editorial.supportUnavailable'))
  }
}
const authStore = useAuthStore()
const sidebarCollapsed = computed(() => appStore.sidebarCollapsed)
const isAdmin = computed(() => authStore.user?.role === 'admin')

const { replayTour } = useOnboardingTour({
  storageKey: isAdmin.value ? 'admin_guide' : 'user_guide',
  autoStart: true
})

const onboardingStore = useOnboardingStore()

onMounted(() => {
  onboardingStore.setReplayCallback(replayTour)
})

defineExpose({ replayTour })
</script>
