<template>
  <div
    class="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4"
    role="dialog"
    aria-modal="true"
    :aria-label="t('qqbot.skills.importTitle')"
    @click.self="$emit('close')"
  >
    <div class="max-h-[90vh] w-full max-w-2xl overflow-y-auto rounded-2xl bg-white p-6 shadow-2xl dark:bg-dark-900">
      <div class="flex items-center justify-between gap-3 border-b pb-3 dark:border-dark-700">
        <h3 class="text-lg font-semibold">{{ t('qqbot.skills.importTitle') }}</h3>
        <button type="button" class="btn btn-secondary text-xs" @click="$emit('close')">{{ t('common.close') }}</button>
      </div>

      <div class="mt-4 flex flex-wrap gap-2">
        <button
          v-for="tab in sourceTabs"
          :key="tab"
          type="button"
          class="btn text-sm"
          :class="sourceTab === tab ? 'btn-primary' : 'btn-secondary'"
          :data-testid="`skill-import-tab-${tab}`"
          @click="switchTab(tab)"
        >{{ t(`qqbot.skills.sources.${tab}`) }}</button>
      </div>

      <p v-if="error" role="alert" class="mt-3 rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950 dark:text-red-300">{{ error }}</p>

      <!-- Step 1: GitHub URL -->
      <div v-if="sourceTab === 'github'" class="mt-4 space-y-3">
        <label class="block space-y-1 text-sm">
          <span>{{ t('qqbot.skills.githubUrlLabel') }}</span>
          <input
            v-model.trim="githubUrl"
            type="url"
            class="input font-mono text-xs"
            data-testid="skill-github-url"
            placeholder="https://github.com/bbbbbbc66/speak-like-naruto-mobile-player"
          />
        </label>
        <p class="text-xs text-gray-500">{{ t('qqbot.skills.githubUrlHelp') }}</p>
        <button
          type="button"
          class="btn btn-primary"
          data-testid="skill-github-preview-btn"
          :disabled="busy || !githubUrl"
          @click="runGitHubPreview"
        >{{ t(busy ? 'qqbot.skills.previewing' : 'qqbot.skills.previewAction') }}</button>
      </div>

      <!-- Step 1: Local ZIP -->
      <div v-else-if="sourceTab === 'zip'" class="mt-4 space-y-3">
        <p class="rounded-lg bg-blue-50 p-3 text-xs text-blue-800 dark:bg-blue-950 dark:text-blue-200">{{ t('qqbot.skills.zipOfflineHelp') }}</p>
        <label class="block space-y-1 text-sm">
          <span>{{ t('qqbot.skills.zipFileLabel') }}</span>
          <input
            type="file"
            accept=".zip,application/zip"
            class="input"
            data-testid="skill-zip-input"
            @change="onZipSelected"
          />
        </label>
        <button
          type="button"
          class="btn btn-primary"
          data-testid="skill-zip-preview-btn"
          :disabled="busy || !zipFile"
          @click="runZipPreview"
        >{{ t(busy ? 'qqbot.skills.previewing' : 'qqbot.skills.previewAction') }}</button>
      </div>

      <!-- Manual SKILL.md -->
      <div v-else class="mt-4 space-y-3">
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="block space-y-1 text-sm">
            <span>{{ t('qqbot.skills.manualName') }}</span>
            <input v-model.trim="manualName" class="input" maxlength="120" data-testid="skill-manual-name" />
          </label>
          <label class="block space-y-1 text-sm">
            <span>{{ t('qqbot.skills.manualSlug') }}</span>
            <input v-model.trim="manualSlug" class="input font-mono text-xs" maxlength="80" data-testid="skill-manual-slug" />
          </label>
        </div>
        <label class="block space-y-1 text-sm">
          <span>{{ t('qqbot.skills.manualContent') }}</span>
          <textarea v-model="manualMD" rows="8" class="input font-mono text-xs" data-testid="skill-manual-md" :placeholder="t('qqbot.skills.manualPlaceholder')" />
        </label>
      </div>

      <!-- Step 2: Preview Audit Panel for GitHub / ZIP -->
      <div v-if="preview && sourceTab !== 'manual'" class="mt-5 space-y-4 rounded-xl border p-4 dark:border-dark-700" data-testid="skill-import-preview">
        <div class="flex flex-wrap items-center justify-between gap-2">
          <h4 class="font-semibold">{{ t('qqbot.skills.previewHeading') }}</h4>
          <span v-if="preview.source_commit" class="rounded bg-gray-100 px-2 py-0.5 font-mono text-xs dark:bg-dark-800">{{ preview.source_commit.slice(0, 8) }}</span>
        </div>

        <label v-if="preview.candidates.length > 1" class="block space-y-1 text-sm">
          <span>{{ t('qqbot.skills.selectCandidate') }}</span>
          <select v-model="selectedCandidateKey" class="input" data-testid="skill-candidate-select">
            <option v-for="cand in preview.candidates" :key="candidateKey(cand)" :value="candidateKey(cand)">
              {{ cand.name }} ({{ cand.subdir || '/' }}){{ cand.already_installed ? ` - ${t('qqbot.skills.alreadyInstalled')}` : '' }}
            </option>
          </select>
        </label>

        <div v-if="activeCandidate" class="space-y-3 text-sm">
          <div>
            <p class="font-medium">{{ activeCandidate.name }} <code class="ml-1 text-xs text-gray-500">{{ activeCandidate.slug }}</code></p>
            <p v-if="activeCandidate.description" class="mt-1 text-xs text-gray-600 dark:text-gray-300">{{ activeCandidate.description }}</p>
            <p class="mt-1 text-xs text-gray-500">
              {{ t('qqbot.skills.tokenPreviewSummary', { lite: activeCandidate.lite_token_estimate, full: activeCandidate.token_estimate, files: activeCandidate.files.length, kb: (activeCandidate.total_bytes / 1024).toFixed(1) }) }}
            </p>
            <p v-if="activeCandidate.already_installed" class="mt-1 text-xs text-amber-700 dark:text-amber-300">{{ t('qqbot.skills.duplicateWarning') }}</p>
          </div>

          <div v-if="activeCandidate.files.length" class="space-y-1 rounded-lg bg-gray-50 p-3 text-xs dark:bg-dark-800">
            <p class="font-medium">{{ t('qqbot.skills.includedFiles') }}</p>
            <ul class="space-y-0.5 font-mono">
              <li>SKILL.md · ~{{ activeCandidate.token_estimate }} tok</li>
              <li v-for="f in activeCandidate.files" :key="f.rel_path">
                {{ f.rel_path }} · {{ (f.byte_size / 1024).toFixed(1) }} KB · {{ f.chunk_count }} chunks
                <span v-if="f.priority_rank > 1" class="text-amber-600 dark:text-amber-400">({{ t('qqbot.skills.dedupedSecondary') }})</span>
              </li>
            </ul>
          </div>

          <div v-if="activeCandidate.ignored_files.length" class="space-y-1 rounded-lg bg-amber-50 p-3 text-xs text-amber-900 dark:bg-amber-950/60 dark:text-amber-200" data-testid="skill-preview-ignored">
            <p class="font-medium">{{ t('qqbot.skills.ignoredFilesTitle') }}</p>
            <ul class="space-y-0.5 font-mono">
              <li v-for="ig in activeCandidate.ignored_files" :key="ig.path">{{ ig.path }} — {{ ignoredReasonLabel(ig.reason) }}</li>
            </ul>
          </div>

          <div v-if="activeCandidate.security_warnings.length" class="space-y-1 rounded-lg bg-red-50 p-3 text-xs text-red-800 dark:bg-red-950/60 dark:text-red-200" data-testid="skill-preview-warnings">
            <p class="font-medium">{{ t('qqbot.skills.securityWarningsTitle') }}</p>
            <ul class="list-disc pl-4">
              <li v-for="(w, idx) in activeCandidate.security_warnings" :key="idx"><code>{{ w.path }}</code>: {{ w.message }}</li>
            </ul>
          </div>
        </div>
      </div>

      <!-- Common Install Options -->
      <div v-if="sourceTab === 'manual' || activeCandidate" class="mt-4 space-y-3 border-t pt-4 dark:border-dark-700">
        <div class="grid gap-3 sm:grid-cols-2">
          <label class="block space-y-1 text-sm">
            <span>{{ t('qqbot.skills.loadModeLabel') }}</span>
            <select v-model="loadMode" class="input" data-testid="skill-install-load-mode">
              <option value="always_lite">{{ t('qqbot.skills.loadModes.always_lite') }}</option>
              <option value="on_demand">{{ t('qqbot.skills.loadModes.on_demand') }}</option>
            </select>
          </label>
          <label class="block space-y-1 text-sm">
            <span>{{ t('qqbot.skills.groupScopeLabel') }}</span>
            <select v-model="groupScope" class="input" data-testid="skill-install-group-scope">
              <option value="all">{{ t('qqbot.skills.groupScopes.all') }}</option>
              <option value="allowlist">{{ t('qqbot.skills.groupScopes.allowlist') }}</option>
              <option value="denylist">{{ t('qqbot.skills.groupScopes.denylist') }}</option>
            </select>
          </label>
        </div>

        <QQGroupPicker
          v-if="groupScope !== 'all'"
          v-model="groupIDs"
          :groups="groups"
          :policies="policies"
          :names="names"
          :label="t('qqbot.skills.groupPickerLabel')"
        />

        <div class="flex flex-wrap gap-4 text-sm">
          <label class="flex items-center gap-2">
            <input v-model="enabled" type="checkbox" data-testid="skill-install-enabled" />
            {{ t('qqbot.skills.enableAfterInstall') }}
          </label>
          <label class="flex items-center gap-2">
            <input v-model="suppressOnSiteQA" type="checkbox" data-testid="skill-install-suppress" />
            {{ t('qqbot.skills.suppressOnSiteQA') }}
          </label>
        </div>

        <div class="flex justify-end gap-2 pt-2">
          <button type="button" class="btn btn-secondary" @click="$emit('close')">{{ t('common.cancel') }}</button>
          <button
            type="button"
            class="btn btn-primary"
            data-testid="skill-confirm-install-btn"
            :disabled="busy || !canConfirm"
            @click="confirmInstall"
          >{{ t(busy ? 'qqbot.skills.installing' : 'qqbot.skills.confirmInstall') }}</button>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  qqbotAPI,
  type QQGroupPolicy,
  type QQSkillDetail,
  type QQSkillGroupScope,
  type QQSkillImportPreview,
  type QQSkillLoadMode
} from '@/api/qqbot'
import QQGroupPicker from './QQGroupPicker.vue'

defineProps<{ groups: string[]; policies?: QQGroupPolicy[]; names?: Record<string, string> }>()
const emit = defineEmits<{ close: []; installed: [skill: QQSkillDetail] }>()
const { t, te } = useI18n()

const sourceTabs = ['github', 'zip', 'manual'] as const
const sourceTab = ref<(typeof sourceTabs)[number]>('github')
const githubUrl = ref('')
const zipFile = ref<File | null>(null)
const manualName = ref('')
const manualSlug = ref('')
const manualMD = ref('')

const preview = ref<QQSkillImportPreview | null>(null)
const selectedCandidateKey = ref('')
const loadMode = ref<QQSkillLoadMode>('always_lite')
const groupScope = ref<QQSkillGroupScope>('all')
const groupIDs = ref<string[]>([])
const enabled = ref(true)
const suppressOnSiteQA = ref(true)
const busy = ref(false)
const error = ref('')

function candidateKey(cand: { subdir: string; slug: string }) {
  return `${cand.subdir}::${cand.slug}`
}

const activeCandidate = computed(() => {
  if (!preview.value?.candidates.length) return null
  return preview.value.candidates.find(c => candidateKey(c) === selectedCandidateKey.value) ?? preview.value.candidates[0]!
})

watch(activeCandidate, cand => {
  if (cand) loadMode.value = cand.recommended_load_mode
})

const canConfirm = computed(() => {
  if (sourceTab.value === 'manual') return manualMD.value.trim().length > 0
  return !!activeCandidate.value && !activeCandidate.value.already_installed
})

function switchTab(tab: (typeof sourceTabs)[number]) {
  sourceTab.value = tab
  preview.value = null
  selectedCandidateKey.value = ''
  error.value = ''
}

function onZipSelected(event: Event) {
  const files = (event.target as HTMLInputElement).files
  zipFile.value = files && files[0] ? files[0] : null
}

function ignoredReasonLabel(reason: string) {
  const key = `qqbot.skills.ignoredReasons.${reason}`
  return te(key) ? t(key) : reason
}

function errorMessage(e: unknown) {
  return (e as { message?: string })?.message || t('common.error')
}

async function runGitHubPreview() {
  busy.value = true; error.value = ''; preview.value = null
  try {
    preview.value = await qqbotAPI.previewGitHubSkill(githubUrl.value)
    selectedCandidateKey.value = preview.value.candidates[0] ? candidateKey(preview.value.candidates[0]) : ''
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}

async function runZipPreview() {
  if (!zipFile.value) return
  busy.value = true; error.value = ''; preview.value = null
  try {
    preview.value = await qqbotAPI.previewZipSkill(zipFile.value)
    selectedCandidateKey.value = preview.value.candidates[0] ? candidateKey(preview.value.candidates[0]) : ''
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}

async function confirmInstall() {
  busy.value = true; error.value = ''
  try {
    let skill: QQSkillDetail
    if (sourceTab.value === 'manual') {
      skill = await qqbotAPI.createManualSkill({
        name: manualName.value || undefined,
        slug: manualSlug.value || undefined,
        skill_md: manualMD.value,
        enabled: enabled.value,
        load_mode: loadMode.value,
        suppress_on_site_qa: suppressOnSiteQA.value,
        group_scope: groupScope.value,
        group_ids: groupScope.value === 'all' ? [] : groupIDs.value
      })
    } else if (preview.value && activeCandidate.value) {
      const payload = {
        preview_token: preview.value.preview_token,
        slug: activeCandidate.value.slug,
        subdir: activeCandidate.value.subdir,
        enabled: enabled.value,
        load_mode: loadMode.value,
        suppress_on_site_qa: suppressOnSiteQA.value,
        group_scope: groupScope.value,
        group_ids: groupScope.value === 'all' ? [] : groupIDs.value
      }
      skill = sourceTab.value === 'github'
        ? await qqbotAPI.confirmGitHubSkill(payload)
        : await qqbotAPI.confirmZipSkill(payload)
    } else {
      return
    }
    emit('installed', skill)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busy.value = false
  }
}
</script>
