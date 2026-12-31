<template>
  <fieldset class="space-y-3 border-t border-gray-100 pt-4 dark:border-dark-700" :disabled="saving">
    <legend class="text-sm font-medium text-gray-900 dark:text-white">{{ t('admin.settings.features.modelPlaza.orderTitle') }}</legend>
    <p class="text-xs text-gray-500 dark:text-gray-400">{{ t('admin.settings.features.modelPlaza.orderHint') }}</p>
    <p v-if="loadFailed" role="alert" class="text-sm text-red-600 dark:text-red-300">
      {{ t('admin.settings.features.modelPlaza.orderLoadFailed') }}
      <button type="button" class="btn btn-secondary" @click="load">{{ t('common.retry') }}</button>
    </p>
    <p v-else-if="!rules" role="status" class="text-xs">{{ t('common.loading') }}</p>
    <template v-else>
      <div v-for="(rule, index) in rules" :key="index" class="grid items-end gap-2 sm:grid-cols-[1fr_1fr_auto]">
        <label v-for="field in fields" :key="field.key" class="min-w-0 text-sm">
          {{ t(field.label) }}
          <select v-model="rule[field.key]" class="input mt-1">
            <option :value="0" disabled>{{ t('admin.settings.features.modelPlaza.orderChoose') }}</option>
            <option v-if="rule[field.key] && !names.has(rule[field.key])" :value="rule[field.key]">#{{ rule[field.key] }}</option>
            <option v-for="[id, name] in names" :key="id" :value="id">{{ name }} · #{{ id }}</option>
          </select>
        </label>
        <button type="button" class="btn btn-secondary text-red-600" @click="rules.splice(index, 1)">
          {{ t('admin.settings.features.modelPlaza.orderRemove') }}
        </button>
      </div>
      <div class="flex flex-wrap items-center gap-3">
        <button type="button" class="btn btn-secondary" :disabled="rules.length >= maxPlazaOrderRules || names.size < 2" @click="rules.push({ group_id: 0, after_group_id: 0 })">
          {{ t('admin.settings.features.modelPlaza.orderAdd') }}
        </button>
        <button type="button" class="btn btn-primary" :disabled="invalid" @click="save">
          {{ saving ? t('common.saving') : t('admin.settings.features.modelPlaza.orderSave') }}
        </button>
        <span v-if="invalid" class="text-xs text-amber-700 dark:text-amber-300">{{ t('admin.settings.features.modelPlaza.orderInvalid') }}</span>
        <span v-else-if="saved" role="status" class="text-xs text-green-600 dark:text-green-300">{{ t('admin.settings.features.modelPlaza.orderSaved') }}</span>
        <span v-else-if="saveFailed" role="alert" class="text-xs text-red-600 dark:text-red-300">{{ t('admin.settings.features.modelPlaza.orderSaveFailed') }}</span>
      </div>
    </template>
  </fieldset>
</template>

<script setup lang="ts">
import { computed, onMounted, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getModelPlazaDisplay, updateModelPlazaDisplay } from '@/api/admin/modelPlazaDisplay'
import type { PlazaGroupInsertAfter } from '@/api/modelPlaza'
import { maxPlazaOrderRules, validPlazaOrderRules } from '@/components/modelPlaza/orderPlazaGroups'

const props = defineProps<{ groups: { id: number; name: string }[] }>()
const { t } = useI18n()
const fields = [
  { key: 'group_id', label: 'admin.settings.features.modelPlaza.orderMove' },
  { key: 'after_group_id', label: 'admin.settings.features.modelPlaza.orderAfter' }
] as const
const names = computed(() => new Map(props.groups.map(group => [group.id, group.name])))
const rules = ref<PlazaGroupInsertAfter[]>()
const loadFailed = ref(false)
const saving = ref(false)
const saved = ref(false)
const saveFailed = ref(false)
const invalid = computed(() => !validPlazaOrderRules(rules.value ?? []))
watch(rules, () => { saved.value = saveFailed.value = false }, { deep: true })

async function load() {
  loadFailed.value = false
  try {
    rules.value = (await getModelPlazaDisplay()).insert_after
  } catch {
    loadFailed.value = true
  }
}
onMounted(load)

async function save() {
  if (!rules.value || invalid.value || saving.value) return
  saving.value = true
  saved.value = saveFailed.value = false
  try {
    await updateModelPlazaDisplay({ insert_after: rules.value })
    saved.value = true
  } catch {
    saveFailed.value = true
  } finally {
    saving.value = false
  }
}
</script>
