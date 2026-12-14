<template>
  <div class="space-y-4 p-6">
    <p v-if="loading" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <p v-if="error" role="alert" class="text-sm text-red-600 dark:text-red-400">{{ t(error) }}</p>
    <template v-if="current !== null">
      <div class="flex items-center justify-between gap-4">
        <label for="openai-websocket-ingress" class="font-medium text-gray-900 dark:text-white">
          {{ t('admin.settings.openaiWebSocketIngress.enabled') }}
        </label>
        <Toggle id="openai-websocket-ingress" v-model="enabled" :disabled="saving" @update:model-value="clearFeedback" />
      </div>
      <div class="flex items-center justify-end gap-4 border-t border-gray-100 pt-4 dark:border-dark-700">
        <p v-if="saved" role="status" class="text-sm text-green-600 dark:text-green-400">
          {{ t('admin.settings.openaiWebSocketIngress.saved') }}
        </p>
        <button type="button" class="btn btn-primary btn-sm" :disabled="saving || current === enabled" @click="save">
          {{ saving ? t('common.saving') : t('common.save') }}
        </button>
      </div>
    </template>
    <button v-else-if="!loading" type="button" class="btn btn-secondary btn-sm" @click="load">
      {{ t('common.refresh') }}
    </button>
  </div>
</template>

<script setup lang="ts">
import { onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api'
import Toggle from '@/components/common/Toggle.vue'

const { t } = useI18n()
const current = ref<boolean | null>(null)
const enabled = ref(true)
const loading = ref(false)
const saving = ref(false)
const saved = ref(false)
const error = ref('')

function clearFeedback() {
  saved.value = false
  error.value = ''
}

async function readCurrent(requested?: boolean) {
  try {
    const settings = await adminAPI.settings.getOpenAIWebSocketIngressSettings()
    current.value = settings.enabled
    enabled.value = settings.enabled
    if (requested !== undefined) {
      saved.value = requested === settings.enabled
      if (!saved.value) error.value = 'admin.settings.openaiWebSocketIngress.mismatch'
    }
  } catch {
    current.value = null
    error.value = requested === undefined
      ? 'admin.settings.openaiWebSocketIngress.loadFailed'
      : 'admin.settings.openaiWebSocketIngress.verifyFailed'
  }
}

async function load() {
  if (loading.value || saving.value) return
  loading.value = true
  clearFeedback()
  await readCurrent()
  loading.value = false
}

async function save() {
  const requested = enabled.value
  if (saving.value || current.value === null || current.value === requested) return
  saving.value = true
  clearFeedback()
  try {
    await adminAPI.settings.updateOpenAIWebSocketIngressSettings({ enabled: requested })
    await readCurrent(requested)
  } catch {
    error.value = 'admin.settings.openaiWebSocketIngress.saveFailed'
  } finally {
    saving.value = false
  }
}

onMounted(load)
</script>
