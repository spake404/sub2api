<template>
  <div class="catalog-layout grid gap-5 lg:grid-cols-[15rem_minmax(0,1fr)] xl:grid-cols-[16rem_minmax(0,1fr)]">
    <aside
      v-if="desktop" ref="sidebar"
      class="card self-start p-4"
      :class="{ 'sticky top-20': sidebarHeight <= stickyLimit }"
    >
      <div class="mb-4 flex items-center gap-2 border-b border-[var(--ed-border)] pb-4 editorial-serif text-lg font-semibold">
        <Icon name="filter" size="sm" />
        {{ t('common.filter') }}
        <button v-if="active" type="button" class="reset ml-auto" @click="reset">{{ t('common.reset') }}</button>
      </div>
      <PlazaCatalogFilters v-model="filters" :entries="entries" />
    </aside>
    <BaseDialog v-else :show="showFilters" :title="t('common.filter')" placement="right" content-class="plaza-theme" close-on-click-outside @close="showFilters = false">
      <PlazaCatalogFilters v-model="filters" :entries="entries" />
      <template #footer>
        <button type="button" class="btn btn-secondary" @click="reset">{{ t('common.reset') }}</button>
        <button type="button" class="btn btn-primary" @click="showFilters = false">
          {{ t('modelPlaza.catalog.show', { count: filtered.length }) }}
        </button>
      </template>
    </BaseDialog>

    <div
      ref="results" class="min-w-0 self-start scroll-mt-20 space-y-4"
      :class="{ 'sticky top-20': desktop && resultsHeight <= stickyLimit }"
    >
      <div class="flex flex-wrap items-center gap-2 text-sm text-gray-600 dark:text-dark-300">
        <button v-if="!desktop" type="button" class="btn btn-secondary btn-sm" @click="showFilters = true">
          <Icon name="filter" size="sm" />
          {{ t('common.filter') }} {{ filterCount || '' }}
        </button>
        <span class="mr-auto editorial-tabular text-[var(--ed-text-secondary)]" aria-live="polite">
          {{ t('modelPlaza.catalog.results', { count: filtered.length, total: entries.length }) }}
        </span>
        <select v-model="sort" class="input !w-auto max-w-[7rem] text-sm sm:max-w-none" :aria-label="t('modelPlaza.catalog.sort')">
          <option value="default">{{ t('modelPlaza.catalog.default') }}</option>
          <option value="name">{{ t('modelPlaza.catalog.byName') }}</option>
          <option value="groups">{{ t('modelPlaza.catalog.byGroups') }}</option>
        </select>
        <div class="switcher">
          <button v-for="choice in units" :key="choice" type="button" :aria-pressed="unit === choice" @click="unit = choice">
            {{ choice }}
          </button>
        </div>
        <div class="switcher">
          <button
            v-for="layout in layouts" :key="layout" type="button"
            :aria-label="t('modelPlaza.catalog.' + layout)" :title="t('modelPlaza.catalog.' + layout)"
            :aria-pressed="view === layout" @click="view = layout"
          >
            <Icon :name="layout === 'grid' ? 'grid' : 'menu'" size="sm" />
          </button>
        </div>
      </div>

      <PlazaCatalogResults
        v-if="filtered.length" :entries="visible" :view="view" :unit="unit"
        :price-display="priceDisplay" :performance-enabled="performanceEnabled" @open="openDetails"
      />
      <div v-else class="rounded-2xl border border-dashed border-gray-300 py-16 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-dark-300">
        <Icon name="search" size="lg" class="mx-auto mb-3" />
        <p>{{ t(entries.length ? 'modelPlaza.noSearchResult' : 'modelPlaza.catalog.empty') }}</p>
        <button v-if="active" type="button" class="reset mt-3" @click="reset">{{ t('common.reset') }}</button>
      </div>
      <Pagination
        v-if="filtered.length > pageSize" class="plaza-pagination overflow-x-auto rounded-xl"
        :page="page" :page-size="pageSize" :total="filtered.length" :show-page-size-selector="false"
        @update:page="changePage"
      />
    </div>

    <BaseDialog
      :show="!!selected" :title="selected?.name ?? ''" placement="right" width="extra-wide"
      close-on-click-outside content-class="plaza-theme [overflow-wrap:anywhere]" body-class="flex min-h-0 flex-col !overflow-hidden !p-0" @close="selected = null"
    >
      <PlazaModelDetails
        v-if="selected" :key="selected.key" :entry="selected" :initial-group="focusGroup"
        :performance-enabled="performanceEnabled" :price-display="priceDisplay" :token-unit="unit"
      />
    </BaseDialog>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useElementSize, useMediaQuery, useWindowSize } from '@vueuse/core'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Pagination from '@/components/common/Pagination.vue'
import Icon from '@/components/icons/Icon.vue'
import { platformLabel } from '@/utils/platformColors'
import type { PlazaPriceDisplay } from '@/utils/plazaCurrency'
import PlazaCatalogFilters from './PlazaCatalogFilters.vue'
import PlazaCatalogResults from './PlazaCatalogResults.vue'
import PlazaModelDetails from './PlazaModelDetails.vue'
import { offerMode, type CatalogEntry, type CatalogFilters } from './plazaCatalog'

const props = defineProps<{ entries: CatalogEntry[]; routeGroup?: string; priceDisplay?: PlazaPriceDisplay; performanceEnabled?: boolean }>()
const search = defineModel<string>('search', { required: true })
const { t } = useI18n()
const units = ['1K', '1M'] as const
const layouts = ['grid', 'table'] as const
const unit = ref<typeof units[number]>('1M')
const view = ref<typeof layouts[number]>('grid')
const desktop = useMediaQuery('(min-width: 1024px)')

// Long columns scroll with the page. Keep a short column in view while
// browsing the other one, leaving 80px above and 16px below it.
const sidebar = ref<HTMLElement>()
const results = ref<HTMLElement>()
const { height: sidebarHeight } = useElementSize(sidebar, undefined, { box: 'border-box' })
const { height: resultsHeight } = useElementSize(results, undefined, { box: 'border-box' })
const { height: viewportHeight } = useWindowSize()
const stickyLimit = computed(() => viewportHeight.value - 96)

const showFilters = ref(false)
const sort = ref('default')
const selected = shallowRef<CatalogEntry | null>(null)
const focusGroup = ref<number>()

function openDetails(entry: CatalogEntry, groupId?: number) {
  focusGroup.value = groupId
  selected.value = entry
}

const pageSize = 21
const page = ref(1)
const defaults: CatalogFilters = { platform: '', group: '', billing: '' }
const filters = ref({ ...defaults })
// Use only a visible group with actual offers. Clearing or changing the filter remains local.
const routeGroup = computed(() => {
  const id = props.routeGroup
  return id && props.entries.some(entry => entry.offers.some(({ group }) => String(group.id) === id)) ? id : ''
})
watch(routeGroup, group => {
  filters.value = { ...defaults, group }
}, { immediate: true })
const filterCount = computed(() => Object.values(filters.value).filter(Boolean).length)
const active = computed(() => filterCount.value > 0 || !!search.value.trim())

function reset() {
  filters.value = { ...defaults }
  search.value = ''
}

const filtered = computed(() => {
  const q = search.value.trim().toLowerCase()
  const { platform, group, billing } = filters.value
  const matches: CatalogEntry[] = []
  for (const entry of props.entries) {
    if (platform && entry.platform !== platform) continue
    const matchesModel = !q || [entry.name, entry.platform, platformLabel(entry.platform)]
      .some(value => value.toLowerCase().includes(q))
    const offers = entry.offers.filter(offer =>
      (!group || String(offer.group.id) === group) &&
      (!billing || offerMode(offer) === billing) &&
      (matchesModel || offer.group.name.toLowerCase().includes(q))
    )
    if (offers.length) matches.push({ ...entry, offers })
  }
  if (sort.value === 'name') matches.sort((a, b) => a.name.localeCompare(b.name))
  if (sort.value === 'groups') matches.sort((a, b) => b.offers.length - a.offers.length)
  return matches
})

const visible = computed(() => filtered.value.slice((page.value - 1) * pageSize, page.value * pageSize))
watch(filtered, () => {
  page.value = 1
  selected.value = null
})
// Both columns can exceed one screen on sites with many groups.
watch(filters, () => {
  if (!desktop.value || !results.value) return
  const rect = results.value.getBoundingClientRect()
  if (rect.height > stickyLimit.value && rect.bottom <= 80) {
    results.value.scrollIntoView({ block: 'start' })
  }
}, { flush: 'post' })
watch(desktop, () => { showFilters.value = false })

function changePage(next: number) {
  page.value = next
  results.value?.scrollIntoView({ block: 'start' })
}
</script>

<style scoped>
/* Extend the grid into the left gutter without moving the centered model column.
   With less room, use only the available gutter. Phones use the filter drawer. */
@media (min-width: 1024px) {
  .catalog-layout {
    margin-left: clamp(-17.25rem, 50% - 50cqw, 0px);
  }
}

.switcher {
  @apply inline-flex rounded-lg border p-0.5;
  border-color: var(--ed-border-strong);
  background: var(--ed-surface);
  color: var(--ed-text-secondary);
}
.switcher button {
  @apply flex h-8 items-center rounded-md px-2 text-xs sm:px-2.5 font-medium transition hover:bg-[var(--ed-surface-muted)];
}
.switcher button[aria-pressed='true'] {
  background: var(--ed-ink);
  color: white;
}
.plaza-pagination :deep([aria-current="page"]) {
  background: var(--ed-ink);
  border-color: var(--ed-ink);
  color: white;
}
.reset {
  @apply text-sm font-medium text-primary-700 hover:underline dark:text-primary-300;
}
</style>
