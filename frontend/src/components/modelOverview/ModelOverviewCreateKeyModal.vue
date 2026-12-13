<template>
  <BaseDialog
    :show="true"
    :title="t(createdKey ? 'keys.keyCreatedSuccess' : 'keys.createKey')"
    :close-on-escape="!saving"
    :show-close-button="!saving"
    @close="emit('close')"
  >
    <div v-if="createdKey" class="space-y-4">
      <div class="flex items-start gap-2 rounded-xl border border-[var(--ed-border)] bg-[var(--ed-surface-muted)] p-3">
        <code class="min-w-0 flex-1 break-all py-2 text-sm">{{ createdKey.key }}</code>
        <button type="button" class="btn btn-secondary shrink-0 text-sm" @click="copyToClipboard(createdKey.key, t('keys.copied'))">
          {{ t(copied ? 'keys.copied' : 'common.copy') }}
        </button>
      </div>
      <div class="flex flex-wrap gap-2">
        <RouterLink to="/keys" class="btn btn-secondary text-sm">{{ t('modelOverview.manageKeys') }}</RouterLink>
        <a :href="`/chat/?group_id=${createdKey.groupId}`" class="btn btn-primary text-sm">{{ t('modelOverview.tryChat') }}</a>
      </div>
    </div>

    <form v-else id="overview-key-form" class="space-y-5" @submit.prevent="createKey">
      <label class="block">
        <span class="input-label">{{ t('keys.nameLabel') }}</span>
        <input v-model="name" class="input" type="text" required :disabled="saving" :placeholder="t('keys.namePlaceholder')" />
      </label>

      <fieldset :disabled="saving">
        <legend class="input-label">{{ t('keys.providerLabel') }}</legend>
        <div class="grid grid-cols-2 gap-2 sm:grid-cols-4">
          <label v-for="option in providers" :key="option.value" class="relative min-w-0" :class="option.available ? 'cursor-pointer' : 'cursor-not-allowed'">
            <input
              type="radio"
              name="overview-key-provider"
              :value="option.value"
              :checked="provider === option.value"
              :disabled="!option.available || loading"
              class="peer sr-only"
              @change="selectProvider(option.value)"
            />
            <span class="flex h-full flex-col items-center gap-2 rounded-xl border border-gray-200 bg-white px-2 py-3 text-center transition-colors peer-checked:border-primary-500 peer-checked:bg-primary-50/60 peer-checked:ring-1 peer-checked:ring-primary-500 peer-focus-visible:outline peer-focus-visible:outline-2 peer-focus-visible:outline-offset-2 peer-focus-visible:outline-primary-500 peer-disabled:opacity-40 dark:border-dark-600 dark:bg-dark-800 dark:peer-checked:border-primary-500 dark:peer-checked:bg-primary-500/10">
              <span class="flex h-8 items-center gap-1.5" aria-hidden="true">
                <span v-for="platform in KEY_GROUP_PROVIDER_ICONS[option.value]" :key="platform" class="flex h-8 w-8 items-center justify-center rounded-lg" :class="platformBadgeLightClass(platform)">
                  <PlatformIcon :platform="platform" size="lg" />
                </span>
              </span>
              <span class="text-sm font-semibold text-gray-800 dark:text-gray-100">{{ t(`keys.providers.${option.value}`) }}</span>
            </span>
            <span v-if="provider === option.value" class="absolute right-1.5 top-1.5 flex h-4 w-4 items-center justify-center rounded-full bg-primary-500 text-white" aria-hidden="true">
              <Icon name="check" size="xs" :stroke-width="3" />
            </span>
          </label>
        </div>
        <p class="input-hint" aria-live="polite">{{ loading ? t('common.loading') : t(`keys.providerHints.${provider}`) }}</p>
      </fieldset>

      <div>
        <label for="overview-key-group" class="input-label">{{ t('keys.groupLabel') }}</label>
        <Select
          id="overview-key-group"
          :key="provider"
          v-model="groupId"
          :options="groupOptions"
          :placeholder="t('keys.selectGroup')"
          :empty-text="t('common.noGroupsAvailable')"
          :search-placeholder="t('keys.searchGroup')"
          :disabled="loading || saving"
          :aria-label="t('keys.groupLabel')"
          searchable
          match-trigger-width
        >
          <template #option="{ option, selected }">
            <GroupOptionItem v-if="option.group" v-bind="option.group as GroupOptionProps" :selected="selected" />
          </template>
        </Select>
        <p v-if="targetUnavailable" class="input-hint" role="status">{{ t('modelOverview.groupUnavailable') }}</p>
        <p v-if="loadFailed" class="mt-2 text-sm text-red-700 dark:text-red-300" role="alert">{{ t('modelOverview.groupsLoadFailed') }}</p>
        <p v-if="saveError" class="mt-2 text-sm text-red-700 dark:text-red-300" role="alert">{{ saveError }}</p>
      </div>
    </form>

    <template v-if="!createdKey" #footer>
      <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button type="submit" form="overview-key-form" class="btn btn-primary" :disabled="!canCreate">
        {{ t(saving ? 'common.loading' : 'keys.createKey') }}
      </button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { keysAPI, userGroupsAPI } from '@/api'
import type { ModelOverviewGroup } from '@/api/modelPlaza'
import BaseDialog from '@/components/common/BaseDialog.vue'
import GroupOptionItem from '@/components/common/GroupOptionItem.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import Select from '@/components/common/Select.vue'
import Icon from '@/components/icons/Icon.vue'
import { useClipboard } from '@/composables/useClipboard'
import type { Group } from '@/types'
import { KEY_GROUP_PROVIDERS, KEY_GROUP_PROVIDER_ICONS, getKeyGroupProvider, type KeyGroupProvider } from '@/utils/keyGroupProviders'
import { platformBadgeLightClass } from '@/utils/platformColors'

type GroupOptionProps = InstanceType<typeof GroupOptionItem>['$props']
const props = defineProps<{ group: ModelOverviewGroup }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const { copied, copyToClipboard } = useClipboard()
const name = ref(props.group.name)
const provider = ref(getKeyGroupProvider(props.group.platform))
const groupId = ref<number | null>(props.group.id)
const groups = ref<Group[]>([])
const userRates = ref<Record<number, number>>({})
const loading = ref(true)
const loadFailed = ref(false)
const targetUnavailable = ref(false)
const saving = ref(false)
const saveError = ref('')
const createdKey = ref<{ key: string; groupId: number } | null>(null)

const providers = computed(() => KEY_GROUP_PROVIDERS.map((value) => ({
  value,
  available: groups.value.some((group) => getKeyGroupProvider(group.platform) === value)
})))

const groupOptions = computed(() => groups.value.filter((group) => getKeyGroupProvider(group.platform) === provider.value).map((group) => ({
  value: group.id,
  label: group.name,
  group: {
    name: group.name,
    description: group.description,
    platform: group.platform,
    subscriptionType: group.subscription_type,
    rateMultiplier: group.rate_multiplier,
    userRateMultiplier: userRates.value[group.id],
    peakRateEnabled: group.peak_rate_enabled,
    peakStart: group.peak_start,
    peakEnd: group.peak_end,
    peakRateMultiplier: group.peak_rate_multiplier
  } satisfies GroupOptionProps
})))

const canCreate = computed(() => !loading.value && !saving.value && name.value.trim() !== '' &&
  groupOptions.value.some((option) => option.value === groupId.value))

function selectProvider(value: KeyGroupProvider) {
  provider.value = value
  groupId.value = null
}

onMounted(async () => {
  try {
    const [availableGroups, rates] = await Promise.all([
      userGroupsAPI.getAvailable(),
      userGroupsAPI.getUserGroupRates().catch(() => ({}))
    ])
    groups.value = availableGroups
    userRates.value = rates
    if (props.group.user_rate_multiplier !== undefined) {
      userRates.value[props.group.id] ??= props.group.user_rate_multiplier
    }
    const target = availableGroups.find((group) => group.id === props.group.id)
    if (target) {
      provider.value = getKeyGroupProvider(target.platform)
    } else {
      targetUnavailable.value = true
      const firstAvailable = providers.value.find((option) => option.available)
      selectProvider(firstAvailable?.value ?? provider.value)
    }
  } catch {
    loadFailed.value = true
  } finally {
    loading.value = false
  }
})

async function createKey() {
  const selectedId = groupId.value
  if (!canCreate.value || selectedId === null) return
  saving.value = true
  saveError.value = ''
  try {
    const key = await keysAPI.create(name.value.trim(), selectedId)
    createdKey.value = { key: key.key, groupId: selectedId }
  } catch (error) {
    saveError.value = (error as { message?: string })?.message || t('keys.failedToSave')
  } finally {
    saving.value = false
  }
}
</script>
