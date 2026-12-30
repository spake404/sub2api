<template>
  <template v-if="prefs.qqGroupTrialEnabled">
    <button
      v-if="!hideTrigger"
      type="button"
      class="editorial-trial-btn inline-flex items-center gap-1.5 whitespace-nowrap rounded-full px-3 py-1.5 text-xs font-medium transition-colors"
      @click="openTrial"
    >
      <Icon name="gift" size="xs" aria-hidden="true" />
      <span>{{ t('editorial.qqTrial.button') }}</span>
    </button>

    <Teleport to="body">
      <div
        v-if="open"
        class="fixed inset-0 z-50 flex items-center justify-center bg-black/45 p-4 backdrop-blur-[2px]"
        role="dialog"
        aria-modal="true"
        :aria-label="t('editorial.qqTrial.button')"
        @click.self="open = false"
      >
        <div class="card relative w-full max-w-sm p-6 text-center">
          <button
            type="button"
            class="editorial-icon-btn absolute right-3 top-3"
            :aria-label="t('common.close')"
            @click="open = false"
          >
            <Icon name="x" size="sm" aria-hidden="true" />
          </button>

          <div class="mx-auto mb-3 inline-flex h-10 w-10 items-center justify-center rounded-full bg-[var(--ed-ink-soft)] text-[var(--ed-ink)]">
            <Icon name="gift" size="md" aria-hidden="true" />
          </div>
          <h3 class="editorial-serif text-xl font-semibold text-[var(--ed-text)]">
            {{ t('editorial.qqTrial.button') }}
          </h3>
          <p class="mt-1.5 text-xs text-[var(--ed-text-secondary)]">
            {{ t('editorial.qqTrial.subtitle') }}
          </p>

          <div class="editorial-panel mt-5 flex min-h-56 items-center justify-center rounded-xl p-4">
            <img
              v-if="qrSrc"
              :src="qrSrc"
              :alt="t('editorial.qqTrial.qrAlt')"
              class="max-h-[min(56dvh,28rem)] w-auto rounded-lg object-contain"
              @error="onQrLoadError"
            />
            <div v-else class="space-y-2 py-6 text-xs text-[var(--ed-text-muted)]">
              <p>{{ t('editorial.qqTrial.unconfigured') }}</p>
              <RouterLink
                v-if="isAdmin"
                to="/admin/settings"
                class="inline-flex items-center gap-1 font-medium text-[var(--ed-ink)] hover:underline"
                @click="open = false"
              >
                {{ t('editorial.qqTrial.goSettings') }}
              </RouterLink>
            </div>
          </div>
        </div>
      </div>
    </Teleport>
  </template>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { useAuthStore } from '@/stores/auth'
import { sanitizeQrImageSrc, useWorkbenchPreferences } from '@/composables/useWorkbenchPreferences'

withDefaults(
  defineProps<{
    hideTrigger?: boolean
  }>(),
  {
    hideTrigger: false,
  }
)

const { t } = useI18n()
const authStore = useAuthStore()
const { prefs } = useWorkbenchPreferences()

const open = ref(false)
const defaultQrUnavailable = ref(false)
const isAdmin = computed(() => authStore.user?.role === 'admin')
const localQrSrc = computed(() => sanitizeQrImageSrc(prefs.qqGroupQrCode))
const qrSrc = computed(() => localQrSrc.value || (defaultQrUnavailable.value ? '' : '/qq-group-trial.png'))

function openTrial() {
  defaultQrUnavailable.value = false
  open.value = true
}

function onQrLoadError() {
  if (!localQrSrc.value) defaultQrUnavailable.value = true
}

function handleKeydown(event: KeyboardEvent) {
  if (event.key === 'Escape' && open.value) {
    open.value = false
  }
}

onMounted(() => {
  window.addEventListener('keydown', handleKeydown)
})

onBeforeUnmount(() => {
  window.removeEventListener('keydown', handleKeydown)
})

defineExpose({ openTrial })
</script>

<style scoped>
.editorial-trial-btn {
  border: 1px solid var(--ed-border-strong);
  background: var(--ed-surface-subtle);
  color: var(--ed-text);
}
.editorial-trial-btn:hover {
  background: var(--ed-surface-muted);
}
</style>
