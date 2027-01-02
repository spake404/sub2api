<template>
  <section class="card space-y-4 p-6" :aria-label="t('qqbot.skills.title')">
    <div class="flex flex-wrap items-start justify-between gap-3">
      <div>
        <div class="flex items-center gap-2">
          <h2 class="text-lg font-semibold">{{ t('qqbot.skills.title') }}</h2>
          <NewFeatureBadge :notice-id="NEW_FEATURE_NOTICES.qqbotAgentSkills" :user-id="auth.user?.id" />
        </div>
        <p class="mt-1 text-sm text-gray-500">{{ t('qqbot.skills.help') }}</p>
      </div>
      <div class="flex flex-wrap gap-2">
        <button type="button" class="btn btn-secondary" :disabled="loading" @click="loadSkills">{{ t('common.refresh') }}</button>
        <button type="button" class="btn btn-primary" data-testid="skills-open-import" :disabled="!appId" @click="showImport = true">{{ t('qqbot.skills.importButton') }}</button>
      </div>
    </div>

    <p v-if="!appId" class="rounded-lg bg-amber-50 p-3 text-sm text-amber-800 dark:bg-amber-950 dark:text-amber-200">{{ t('qqbot.skills.appIdRequired') }}</p>
    <p v-if="error" role="alert" class="rounded-lg bg-red-50 p-3 text-sm text-red-700 dark:bg-red-950 dark:text-red-300">{{ error }}</p>
    <p v-if="notice" role="status" class="rounded-lg bg-green-50 p-3 text-sm text-green-700 dark:bg-green-950 dark:text-green-300">{{ notice }}</p>

    <div class="flex flex-wrap items-center gap-3 rounded-lg bg-gray-50 p-3 text-xs text-gray-600 dark:bg-dark-800 dark:text-gray-300">
      <span>{{ t('qqbot.skills.statsSummary', { installed: skills.length, enabled: enabledCount }) }}</span>
      <span>·</span>
      <span>{{ t('qqbot.skills.securityNotice') }}</span>
    </div>

    <p v-if="loading && !skills.length" class="text-sm text-gray-500">{{ t('common.loading') }}</p>
    <div v-else-if="!skills.length" class="rounded-xl border border-dashed p-6 text-center text-sm text-gray-500 dark:border-dark-700" data-testid="skills-empty">
      <p>{{ t('qqbot.skills.empty') }}</p>
      <p class="mt-2 font-mono text-xs text-gray-400">https://github.com/bbbbbbc66/speak-like-naruto-mobile-player</p>
    </div>

    <div v-else class="space-y-3">
      <article
        v-for="skill in skills"
        :key="skill.id"
        class="space-y-3 rounded-xl border p-4 dark:border-dark-700"
        :data-testid="`skill-card-${skill.slug}`"
      >
        <div class="flex flex-wrap items-start justify-between gap-3">
          <div class="min-w-0 flex-1">
            <div class="flex flex-wrap items-center gap-2">
              <h3 class="font-semibold">{{ skill.name }}</h3>
              <code class="rounded bg-gray-100 px-1.5 py-0.5 text-xs dark:bg-dark-800">{{ skill.slug }}</code>
              <span class="rounded-full bg-primary-50 px-2 py-0.5 text-xs text-primary-700 dark:bg-primary-950/50 dark:text-primary-300">
                {{ t(`qqbot.skills.loadModes.${skill.load_mode}`) }}
              </span>
              <span v-if="skill.suppress_on_site_qa" class="rounded-full bg-emerald-50 px-2 py-0.5 text-xs text-emerald-700 dark:bg-emerald-950/50 dark:text-emerald-300">
                {{ t('qqbot.skills.siteGuardBadge') }}
              </span>
            </div>
            <p v-if="skill.description" class="mt-1 text-sm text-gray-600 dark:text-gray-300">{{ skill.description }}</p>
            <p class="mt-1.5 text-xs text-gray-500">
              {{ t(`qqbot.skills.sources.${skill.source_type}`) }}
              <span v-if="skill.source_commit"> · {{ skill.source_commit.slice(0, 8) }}</span>
              · {{ t('qqbot.skills.cardTokens', { lite: skill.lite_token_estimate, full: skill.token_estimate, files: skill.file_count }) }}
              · {{ scopeLabel(skill) }}
            </p>
            <p v-if="skill.ignored_files.length" class="mt-1 text-xs text-amber-700 dark:text-amber-300">
              {{ t('qqbot.skills.ignoredCount', { count: skill.ignored_files.length }) }}
            </p>
          </div>
          <label class="flex items-center gap-2 text-sm">
            <input
              type="checkbox"
              role="switch"
              :checked="skill.enabled"
              :disabled="busyId === skill.id"
              :data-testid="`skill-toggle-${skill.slug}`"
              @change="toggleSkill(skill, $event)"
            />
            {{ t(skill.enabled ? 'common.enabled' : 'common.disabled') }}
          </label>
        </div>

        <div class="flex flex-wrap gap-2">
          <button type="button" class="btn btn-secondary text-xs" :data-testid="`skill-edit-${skill.slug}`" :disabled="busyId === skill.id" @click="openDetail(skill.id)">
            {{ t('qqbot.skills.configure') }}
          </button>
          <button
            v-if="skill.source_type === 'github'"
            type="button"
            class="btn btn-secondary text-xs"
            :data-testid="`skill-sync-${skill.slug}`"
            :disabled="busyId === skill.id"
            @click="syncSkill(skill)"
          >{{ t('qqbot.skills.sync') }}</button>
          <button type="button" class="btn btn-secondary text-xs text-red-600 dark:text-red-400" :data-testid="`skill-delete-${skill.slug}`" :disabled="busyId === skill.id" @click="removeSkill(skill)">
            {{ t('qqbot.skills.uninstall') }}
          </button>
        </div>
      </article>
    </div>

    <QQBotSkillImportModal
      v-if="showImport"
      :groups="groups"
      :policies="policies"
      :names="names"
      @close="showImport = false"
      @installed="onInstalled"
    />

    <QQBotSkillDetailDrawer
      v-if="activeDetail"
      :skill="activeDetail"
      :groups="groups"
      :policies="policies"
      :names="names"
      @close="activeDetail = null"
      @updated="onUpdated"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useAuthStore } from '@/stores/auth'
import NewFeatureBadge from '@/components/common/NewFeatureBadge.vue'
import { NEW_FEATURE_NOTICES } from '@/constants/newFeatureNotices'
import { qqbotAPI, type QQGroupPolicy, type QQSkillDetail, type QQSkillSummary } from '@/api/qqbot'
import QQBotSkillImportModal from './QQBotSkillImportModal.vue'
import QQBotSkillDetailDrawer from './QQBotSkillDetailDrawer.vue'

const props = defineProps<{
  appId: string
  groups: string[]
  policies?: QQGroupPolicy[]
  names?: Record<string, string>
}>()

const { t } = useI18n()
const auth = useAuthStore()
const skills = ref<QQSkillSummary[]>([])
const loading = ref(false)
const busyId = ref('')
const error = ref('')
const notice = ref('')
const showImport = ref(false)
const activeDetail = ref<QQSkillDetail | null>(null)

const enabledCount = computed(() => skills.value.filter(s => s.enabled).length)

function scopeLabel(skill: QQSkillSummary) {
  if (skill.group_scope === 'allowlist') return t('qqbot.skills.scopeAllowlistCount', { count: skill.group_ids.length })
  if (skill.group_scope === 'denylist') return t('qqbot.skills.scopeDenylistCount', { count: skill.group_ids.length })
  return t('qqbot.skills.groupScopes.all')
}

function errorMessage(e: unknown) {
  return (e as { message?: string })?.message || t('common.error')
}

async function loadSkills() {
  if (!props.appId) { skills.value = []; return }
  loading.value = true; error.value = ''
  try {
    skills.value = (await qqbotAPI.listSkills()).items ?? []
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    loading.value = false
  }
}

async function toggleSkill(skill: QQSkillSummary, event: Event) {
  const input = event.target as HTMLInputElement
  const nextEnabled = input.checked
  busyId.value = skill.id; error.value = ''; notice.value = ''
  try {
    await qqbotAPI.updateSkill(skill.id, { enabled: nextEnabled })
    await loadSkills()
  } catch (e) {
    input.checked = skill.enabled
    error.value = errorMessage(e)
  } finally {
    busyId.value = ''
  }
}

async function openDetail(id: string) {
  busyId.value = id; error.value = ''
  try {
    activeDetail.value = await qqbotAPI.getSkill(id)
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busyId.value = ''
  }
}

async function syncSkill(skill: QQSkillSummary) {
  busyId.value = skill.id; error.value = ''; notice.value = ''
  try {
    const res = await qqbotAPI.syncSkill(skill.id)
    notice.value = res.updated ? t('qqbot.skills.syncUpdated') : t('qqbot.skills.syncUpToDate')
    await loadSkills()
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busyId.value = ''
  }
}

async function removeSkill(skill: QQSkillSummary) {
  if (!window.confirm(t('qqbot.skills.uninstallConfirm', { name: skill.name }))) return
  busyId.value = skill.id; error.value = ''; notice.value = ''
  try {
    await qqbotAPI.deleteSkill(skill.id)
    notice.value = t('qqbot.skills.uninstalled')
    await loadSkills()
  } catch (e) {
    error.value = errorMessage(e)
  } finally {
    busyId.value = ''
  }
}

async function onInstalled(skill: QQSkillDetail) {
  showImport.value = false
  notice.value = t('qqbot.skills.installedNotice', { name: skill.name })
  await loadSkills()
}

async function onUpdated(skill: QQSkillDetail) {
  activeDetail.value = skill
  notice.value = t('common.saved')
  await loadSkills()
}

watch(() => props.appId, loadSkills)
onMounted(loadSkills)
</script>
