<template>
  <BaseDialog
    :show="true"
    :title="t('modelOverview.settingsTitle')"
    width="wide"
    :close-on-escape="!saving"
    :show-close-button="!saving"
    @close="emit('close')"
  >
    <form id="overview-settings-form" @submit.prevent="save">
      <fieldset :disabled="saving" class="space-y-4">
        <label class="block">
          <span class="input-label">{{ t('modelOverview.rateDescription') }}</span>
          <textarea v-model="rateDescription" class="input" rows="3" :placeholder="t('modelOverview.defaultRateDescription')" />
        </label>

        <ol class="space-y-3">
          <li v-for="(row, index) in rows" :key="row.group.id" class="card space-y-3 p-4">
            <div class="flex flex-wrap items-center justify-between gap-2">
              <span class="min-w-0 break-words text-sm font-semibold">{{ row.group.name }}</span>
              <div class="flex shrink-0 items-center gap-2">
                <button type="button" class="btn btn-secondary px-2 py-1" :aria-label="t('modelOverview.moveUp', { group: row.group.name })" :disabled="index === 0" @click="move(index, -1)">↑</button>
                <button type="button" class="btn btn-secondary px-2 py-1" :aria-label="t('modelOverview.moveDown', { group: row.group.name })" :disabled="index === rows.length - 1" @click="move(index, 1)">↓</button>
                <button
                  type="button"
                  class="btn btn-secondary px-2 py-1"
                  :aria-label="t('modelOverview.visibility', { group: row.group.name })"
                  :aria-pressed="row.hidden"
                  @click="row.hidden = !row.hidden"
                >{{ t(row.hidden ? 'modelOverview.hide' : 'modelOverview.show') }}</button>
              </div>
            </div>
            <div class="grid gap-3 sm:grid-cols-2">
              <label class="block">
                <span class="input-label">{{ t('modelOverview.customTitle') }}</span>
                <input v-model="row.title" type="text" class="input" :placeholder="row.group.name" />
              </label>
              <label class="block">
                <span class="input-label">{{ t('modelOverview.customTag') }}</span>
                <input v-model="row.tag" type="text" class="input" :placeholder="t('modelOverview.tagPlaceholder')" />
              </label>
            </div>
            <label class="block">
              <span class="input-label">{{ t('modelOverview.cardDescription') }}</span>
              <textarea v-model="row.description" class="input" rows="2" :placeholder="row.group.description" />
            </label>
          </li>
        </ol>
        <p v-if="saveError" class="text-sm text-red-700 dark:text-red-300" role="alert">{{ saveError }}</p>
      </fieldset>
    </form>

    <template #footer>
      <button type="button" class="btn btn-secondary" :disabled="saving" @click="emit('close')">{{ t('common.cancel') }}</button>
      <button type="submit" form="overview-settings-form" class="btn btn-primary" :disabled="saving">{{ t(saving ? 'common.loading' : 'common.save') }}</button>
    </template>
  </BaseDialog>
</template>

<script setup lang="ts">
import { ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { adminAPI } from '@/api/admin'
import type { ModelOverviewConfig, ModelOverviewGroup } from '@/api/modelPlaza'
import BaseDialog from '@/components/common/BaseDialog.vue'
import { useAppStore } from '@/stores/app'

const props = defineProps<{ groups: ModelOverviewGroup[]; config?: ModelOverviewConfig }>()
const emit = defineEmits<{ close: []; saved: [config: ModelOverviewConfig] }>()
const { t } = useI18n()
const appStore = useAppStore()
const rateDescription = ref(props.config?.rate_description ?? '')
const saving = ref(false)
const saveError = ref('')

const configs = new Map(props.config?.cards?.map((card) => [card.group_id, card]))
const rows = ref(props.groups.map((group) => {
  const card = configs.get(group.id)
  return {
    group,
    rate: group.user_rate_multiplier ?? group.rate_multiplier,
    sortOrder: card?.sort_order ?? Infinity,
    title: card?.title ?? '',
    description: card?.description ?? '',
    tag: card?.tag ?? '',
    hidden: card?.hidden ?? false
  }
}).sort((a, b) => (a.sortOrder - b.sortOrder) || (a.rate - b.rate) ||
  (a.title || a.group.name).localeCompare(b.title || b.group.name)))

function move(index: number, direction: -1 | 1) {
  const next = index + direction
  if (next < 0 || next >= rows.value.length) return
  const row = rows.value[index]
  rows.value[index] = rows.value[next]
  rows.value[next] = row
}

async function save() {
  if (saving.value) return
  saving.value = true
  saveError.value = ''
  const listedGroups = new Set(props.groups.map(({ id }) => id))
  const otherCards = (props.config?.cards ?? []).filter(({ group_id }) => !listedGroups.has(group_id))
  try {
    const config = await adminAPI.settings.updateModelOverviewConfig({
      rate_description: rateDescription.value.trim(),
      cards: [
        ...rows.value.map((row, index) => ({
          group_id: row.group.id,
          title: row.title.trim(),
          description: row.description.trim(),
          tag: row.tag.trim(),
          sort_order: index,
          hidden: row.hidden
        })),
        ...otherCards
      ]
    })
    appStore.showSuccess(t('modelOverview.settingsSaved'))
    emit('saved', config)
  } catch (error) {
    saveError.value = (error as { message?: string })?.message || t('modelOverview.settingsFailed')
  } finally {
    saving.value = false
  }
}
</script>
