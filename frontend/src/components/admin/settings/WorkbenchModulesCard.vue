<template>
  <section class="card p-5 sm:p-6">
    <div class="flex flex-wrap items-center gap-2">
      <h3 class="editorial-serif text-lg font-semibold">{{ t('editorial.settings.title') }}</h3>
      <span class="editorial-pill rounded-full px-2 py-0.5 text-xs">{{ t('editorial.journal.preview') }}</span>
    </div>
    <p class="mt-1 text-sm text-[var(--ed-text-secondary)]">{{ t('editorial.settings.local') }}</p>
    <div class="mt-4 divide-y divide-[var(--ed-border)]">
      <div v-for="module in modules" :key="module.flag" class="space-y-3 py-3">
        <label class="flex items-center justify-between gap-4 text-sm font-medium">
          {{ t(`editorial.settings.${module.label}`) }}
          <Toggle v-model="prefs[module.flag]" class="editorial-toggle" :aria-label="t(`editorial.settings.${module.label}`)" />
        </label>
        <label v-if="module.url && prefs[module.flag]" class="block max-w-xl text-sm">
          <span class="input-label">{{ t(`editorial.settings.${module.urlLabel}`) }}</span>
          <input v-model.trim="prefs[module.url]" type="text" inputmode="url" class="input" placeholder="https://" />
        </label>
      </div>

      <div class="space-y-3 py-3">
        <label class="flex items-center justify-between gap-4 text-sm font-medium">
          {{ t('editorial.settings.qqGroupTrial') }}
          <Toggle v-model="prefs.qqGroupTrialEnabled" class="editorial-toggle" :aria-label="t('editorial.settings.qqGroupTrial')" />
        </label>
        <div v-if="prefs.qqGroupTrialEnabled" class="max-w-xl space-y-2.5 text-sm">
          <span class="input-label block">{{ t('editorial.settings.qqGroupQrCode') }}</span>
          <div class="flex flex-wrap items-center gap-2">
            <input
              v-model.trim="prefs.qqGroupQrCode"
              type="text"
              class="input min-w-0 flex-1"
              :placeholder="t('editorial.settings.qqGroupQrPlaceholder')"
            />
            <button type="button" class="btn btn-secondary rounded-lg px-3 py-2 text-xs" @click="triggerFilePicker">
              {{ t('editorial.settings.uploadQr') }}
            </button>
            <button
              v-if="prefs.qqGroupQrCode"
              type="button"
              class="btn btn-secondary rounded-lg px-3 py-2 text-xs"
              @click="prefs.qqGroupQrCode = ''"
            >
              {{ t('editorial.settings.clearQr') }}
            </button>
            <input ref="fileInputRef" type="file" accept="image/png,image/jpeg,image/webp,image/gif" class="hidden" @change="handleQrUpload" />
          </div>
          <div v-if="qrPreviewSrc" class="editorial-panel inline-flex items-center gap-3 rounded-xl p-2.5">
            <img :src="qrPreviewSrc" :alt="t('editorial.qqTrial.qrAlt')" class="h-20 w-20 rounded-lg object-contain" />
          </div>
        </div>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Toggle from '@/components/common/Toggle.vue'
import { useAppStore } from '@/stores'
import { sanitizeQrImageSrc, useWorkbenchPreferences } from '@/composables/useWorkbenchPreferences'

const { t } = useI18n()
const appStore = useAppStore()
const { prefs } = useWorkbenchPreferences()
const fileInputRef = ref<HTMLInputElement | null>(null)
const qrPreviewSrc = computed(() => sanitizeQrImageSrc(prefs.qqGroupQrCode))
const modules = [
  { flag: 'checkinEnabled', label: 'checkin', url: null },
  { flag: 'webChatCardEnabled', label: 'webChat', url: 'webChatUrl', urlLabel: 'webChatUrl' },
  { flag: 'videoCardEnabled', label: 'video', url: 'videoStudioUrl', urlLabel: 'videoUrl' },
  { flag: 'supportButtonEnabled', label: 'support', url: null }
] as const

function triggerFilePicker() {
  fileInputRef.value?.click()
}

function handleQrUpload(event: Event) {
  const input = event.target as HTMLInputElement
  const file = input.files?.[0]
  input.value = ''
  if (!file) return
  if (!/^image\/(png|jpeg|webp|gif)$/.test(file.type)) {
    appStore.showError(t('editorial.settings.qrInvalidFile'))
    return
  }
  if (file.size > 2 * 1024 * 1024) {
    appStore.showError(t('editorial.settings.qrTooLarge'))
    return
  }
  const reader = new FileReader()
  reader.onload = () => {
    if (typeof reader.result === 'string') {
      prefs.qqGroupQrCode = reader.result
    }
  }
  reader.readAsDataURL(file)
}
</script>
