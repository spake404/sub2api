<template>
  <div
    class="fixed inset-0 z-50 flex justify-end bg-black/50"
    role="dialog"
    aria-modal="true"
    :aria-label="skill.name"
    @click.self="$emit('close')"
  >
    <div class="h-full w-full max-w-2xl overflow-y-auto bg-white p-6 shadow-2xl dark:bg-dark-900">
      <div class="flex items-start justify-between gap-3 border-b pb-3 dark:border-dark-700">
        <div class="min-w-0">
          <h3 class="truncate text-lg font-semibold">{{ skill.name }}</h3>
          <p class="mt-0.5 font-mono text-xs text-gray-500">{{ skill.slug }} · {{ skill.source_type }}<span v-if="skill.source_commit"> · {{ skill.source_commit.slice(0, 8) }}</span></p>
        </div>
        <button type="button" class="btn btn-secondary text-xs" @click="$emit('close')">{{ t('common.close') }}</button>
      </div>

      <p v-if="error" role="alert" class="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950 dark:text-red-300">{{ error }}</p>

      <div class="mt-4 space-y-4">
        <div class="flex flex-wrap gap-4 text-sm">
          <label class="flex items-center gap-2"><input v-model="draft.enabled" type="checkbox" />{{ t('common.enabled') }}</label>
          <label class="flex items-center gap-2"><input v-model="draft.suppress_on_site_qa" type="checkbox" />{{ t('qqbot.skills.suppressOnSiteQA') }}</label>
        </div>

        <div class="grid gap-3 sm:grid-cols-3">
          <label class="block space-y-1 text-sm">
            <span>{{ t('qqbot.skills.loadModeLabel') }}</span>
            <select v-model="draft.load_mode" class="input">
              <option value="always_lite">{{ t('qqbot.skills.loadModes.always_lite') }}</option>
              <option value="on_demand">{{ t('qqbot.skills.loadModes.on_demand') }}</option>
            </select>
          </label>
          <label class="block space-y-1 text-sm">
            <span>{{ t('qqbot.skills.priorityLabel') }}</span>
            <input v-model.number="draft.priority" type="number" min="1" max="1000" class="input" />
          </label>
          <label class="block space-y-1 text-sm">
            <span>{{ t('qqbot.skills.maxTokensLabel') }}</span>
            <input v-model.number="draft.max_tokens" type="number" min="200" max="4000" class="input" />
          </label>
        </div>

        <label class="block space-y-1 text-sm">
          <span>{{ t('qqbot.skills.groupScopeLabel') }}</span>
          <select v-model="draft.group_scope" class="input">
            <option value="all">{{ t('qqbot.skills.groupScopes.all') }}</option>
            <option value="allowlist">{{ t('qqbot.skills.groupScopes.allowlist') }}</option>
            <option value="denylist">{{ t('qqbot.skills.groupScopes.denylist') }}</option>
          </select>
        </label>

        <QQGroupPicker
          v-if="draft.group_scope !== 'all'"
          v-model="draft.group_ids"
          :groups="groups"
          :policies="policies"
          :names="names"
          :label="t('qqbot.skills.groupPickerLabel')"
        />

        <label class="block space-y-1 text-sm">
          <span>{{ t('qqbot.skills.keywordsLabel') }}</span>
          <input v-model="keywordsText" class="input" :placeholder="t('qqbot.skills.keywordsPlaceholder')" />
        </label>

        <div class="space-y-1 text-sm">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <span>{{ t('qqbot.skills.liteDigestLabel') }} (~{{ skill.lite_token_estimate }} tok · {{ draft.lite_digest.length }} chars)</span>
            <button type="button" class="btn btn-secondary text-xs" :disabled="busy" @click="resetDigest">{{ t('qqbot.skills.resetLiteDigest') }}</button>
          </div>
          <textarea v-model="draft.lite_digest" rows="7" class="input font-mono text-xs" data-testid="skill-detail-lite-digest" />
        </div>

        <div class="flex justify-end gap-2">
          <button type="button" class="btn btn-primary" data-testid="skill-detail-save-btn" :disabled="busy" @click="save">{{ t(busy ? 'common.saving' : 'common.save') }}</button>
        </div>

        <details class="rounded-lg border p-3 text-xs dark:border-dark-700">
          <summary class="cursor-pointer font-medium">{{ t('qqbot.skills.fullSkillMD') }} (~{{ skill.token_estimate }} tok)</summary>
          <pre class="mt-2 max-h-72 overflow-auto whitespace-pre-wrap break-words rounded bg-gray-50 p-3 dark:bg-dark-800">{{ skill.skill_md }}</pre>
        </details>

        <details v-if="skill.files?.length" class="rounded-lg border p-3 text-xs dark:border-dark-700">
          <summary class="cursor-pointer font-medium">{{ t('qqbot.skills.referenceFiles') }} ({{ skill.files.length }})</summary>
          <div v-for="file in skill.files" :key="file.rel_path" class="mt-3 border-t pt-2 dark:border-dark-700">
            <p class="font-mono font-medium">{{ file.rel_path }} · {{ (file.byte_size / 1024).toFixed(1) }} KB · ~{{ file.token_estimate }} tok · {{ file.chunk_count }} chunks</p>
            <pre class="mt-1 max-h-48 overflow-auto whitespace-pre-wrap break-words rounded bg-gray-50 p-2 dark:bg-dark-800">{{ file.content }}</pre>
          </div>
        </details>

        <div v-if="skill.ignored_files.length" class="rounded-lg bg-amber-50 p-3 text-xs text-amber-900 dark:bg-amber-950/60 dark:text-amber-200">
          <p class="font-medium">{{ t('qqbot.skills.ignoredFilesTitle') }}</p>
          <ul class="mt-1 space-y-0.5 font-mono">
            <li v-for="ig in skill.ignored_files" :key="ig.path">{{ ig.path }} — {{ ignoredReasonLabel(ig.reason) }}</li>
          </ul>
        </div>

        <div v-if="skill.security_warnings.length" class="rounded-lg bg-red-50 p-3 text-xs text-red-800 dark:bg-red-950/60 dark:text-red-200">
          <p class="font-medium">{{ t('qqbot.skills.securityWarningsTitle') }}</p>
          <ul class="mt-1 list-disc pl-4">
            <li v-for="(w, idx) in skill.security_warnings" :key="idx"><code>{{ w.path }}</code>: {{ w.message }}</li>
          </ul>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { reactive, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { qqbotAPI, type QQGroupPolicy, type QQSkillDetail } from '@/api/qqbot'
import QQGroupPicker from './QQGroupPicker.vue'

const props = defineProps<{
  skill: QQSkillDetail
  groups: string[]
  policies?: QQGroupPolicy[]
  names?: Record<string, string>
}>()
const emit = defineEmits<{ close: []; updated: [skill: QQSkillDetail] }>()
const { t, te } = useI18n()

function ignoredReasonLabel(reason: string) {
  const key = `qqbot.skills.ignoredReasons.${reason}`
  return te(key) ? t(key) : reason
}

const draft = reactive({
  enabled: props.skill.enabled,
  load_mode: props.skill.load_mode,
  suppress_on_site_qa: props.skill.suppress_on_site_qa,
  priority: props.skill.priority,
  max_tokens: props.skill.max_tokens,
  group_scope: props.skill.group_scope,
  group_ids: [...props.skill.group_ids],
  lite_digest: props.skill.lite_digest
})
const keywordsText = ref((props.skill.trigger_keywords || []).join(', '))
const busy = ref(false)
const error = ref('')

watch(() => props.skill, next => {
  draft.enabled = next.enabled
  draft.load_mode = next.load_mode
  draft.suppress_on_site_qa = next.suppress_on_site_qa
  draft.priority = next.priority
  draft.max_tokens = next.max_tokens
  draft.group_scope = next.group_scope
  draft.group_ids = [...next.group_ids]
  draft.lite_digest = next.lite_digest
  keywordsText.value = (next.trigger_keywords || []).join(', ')
})

function errorMessage(e: unknown) {
  return (e as { message?: string })?.message || t('common.error')
}

async function save() {
  busy.value = true; error.value = ''
  try {
    const keywords = keywordsText.value.split(/[,，\n]+/).map(s => s.trim()).filter(Boolean)
    const priority = Number.isFinite(Number(draft.priority)) && Number(draft.priority) > 0 ? Math.trunc(Number(draft.priority)) : props.skill.priority
    const maxTokens = Number.isFinite(Number(draft.max_tokens)) && Number(draft.max_tokens) > 0 ? Math.trunc(Number(draft.max_tokens)) : props.skill.max_tokens
    const payload: Parameters<typeof qqbotAPI.updateSkill>[1] = {
      enabled: draft.enabled,
      load_mode: draft.load_mode,
      suppress_on_site_qa: draft.suppress_on_site_qa,
      priority,
      max_tokens: maxTokens,
      group_scope: draft.group_scope,
      group_ids: draft.group_scope === 'all' ? [] : draft.group_ids,
      trigger_keywords: keywords
    }
    if (draft.lite_digest !== props.skill.lite_digest) {
      payload.lite_digest = draft.lite_digest
    }
    const updated = await qqbotAPI.updateSkill(props.skill.id, payload)
    emit('updated', updated)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}

async function resetDigest() {
  busy.value = true; error.value = ''
  try {
    const updated = await qqbotAPI.updateSkill(props.skill.id, { reset_lite_digest: true })
    draft.lite_digest = updated.lite_digest
    emit('updated', updated)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}
</script>
