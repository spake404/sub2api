<template>
  <!-- Match ModelOverviewView's 80rem shell, including its standalone horizontal padding. -->
  <div class="plaza-theme space-y-5" :class="isCatalog ? (embedded ? 'mx-auto max-w-7xl' : 'mx-auto max-w-[76rem]') : ''">
    <!-- 页头(独立形态下展示标题;后台形态 AppHeader 已有页面标题) -->
    <header v-if="isCatalog" class="catalog-header" :style="headerStyle">
      <div>
        <h1 v-if="!embedded" class="editorial-serif text-3xl font-semibold tracking-tight sm:text-4xl">
          {{ t('modelPlaza.title') }}
        </h1>
        <p v-if="!loading && !error" class="editorial-tabular leading-6" :class="embedded ? 'editorial-serif text-xl font-semibold' : 'mt-3 text-sm text-[var(--ed-text-secondary)]'">
          {{ t('modelPlaza.catalog.overview', { models: catalog.length, groups: populatedGroupCount }) }}
        </p>
      </div>
      <label v-if="!loading && !error" class="relative block w-full md:max-w-sm lg:max-w-md">
        <Icon name="search" class="pointer-events-none absolute left-3 top-1/2 -translate-y-1/2 text-gray-400" />
        <input
          v-model="searchQuery" type="search"
          :placeholder="t('modelPlaza.catalog.search')" :aria-label="t('modelPlaza.catalog.search')"
          class="input w-full !pl-10"
        />
      </label>
    </header>
    <div v-else-if="!embedded">
      <h1 class="text-2xl font-bold tracking-tight text-gray-900 dark:text-white sm:text-3xl">{{ t('modelPlaza.title') }}</h1>
      <p class="mt-1.5 text-sm text-gray-500 dark:text-dark-400">{{ t('modelPlaza.description') }}</p>
    </div>

    <component
      :is="isCatalog ? 'details' : 'div'" v-if="!loading && !error && response"
      :class="isCatalog ? 'plaza-currency-summary max-w-3xl text-sm text-[var(--ed-text-secondary)]' : 'rounded-2xl border border-gray-100 bg-white px-5 py-4 dark:border-dark-700 dark:bg-dark-800/50'"
      data-testid="plaza-currency"
    >
      <summary v-if="isCatalog" class="mb-2 cursor-pointer hover:text-primary-600">
        {{ t('modelPlaza.catalog.pricing', { currency: customerCurrency }) }}<span v-if="settlement"> · {{ t('modelPlaza.currency.settlementRate', { rate: settlementRateLabel }) }}</span>
      </summary>
      <div v-if="priceDisplay" class="flex flex-wrap items-center justify-between gap-3">
        <span class="text-sm font-medium text-gray-700 dark:text-dark-200">{{ settlement ? t('modelPlaza.catalog.sitePrice') + ' · ' + customerCurrency : t('modelPlaza.currency.customerLabel', { currency: customerCurrency }) }}</span>
        <span class="text-xs text-gray-500 dark:text-dark-400">{{ settlement ? t('modelPlaza.currency.settlementRate', { rate: settlementRateLabel }) : t('modelPlaza.currency.reference', { rate: exchangeRateLabel }) }}</span>
      </div>
      <p class="text-xs leading-5 text-gray-500 dark:text-dark-400" :class="{ 'mt-2': priceDisplay }">
        {{ currencyExplanation }}
      </p>
    </component>

    <div v-if="showOverview || !isAuthenticated || descriptionHtml" class="space-y-3 border-b border-[var(--ed-border-strong)] pb-5">
      <div v-if="showOverview || !isAuthenticated" class="flex flex-wrap items-center gap-x-5 gap-y-2">
        <RouterLink
          v-if="showOverview"
          :to="{ path: '/model-overview', query: embedded ? { embedded: '1' } : {} }"
          class="btn btn-secondary inline-flex text-sm"
        >
          ← {{ t('modelOverview.backToOverview') }}
        </RouterLink>
        <!-- 未登录提示 -->
        <p
          v-if="!isAuthenticated"
          class="flex items-center gap-1.5 text-xs text-gray-400 dark:text-dark-500"
        >
          <Icon name="infoCircle" size="xs" class="h-3.5 w-3.5" />
          {{ t('modelPlaza.anonymousHint') }}
        </p>
      </div>

      <!-- 全局价格说明(管理员配置,Markdown) -->
      <div
        v-if="descriptionHtml"
        class="plaza-description card px-5 py-4 text-sm"
        v-html="descriptionHtml"
      ></div>
    </div>

    <!-- 加载/错误/空 -->
    <div v-if="loading" class="flex min-h-[240px] items-center justify-center">
      <div class="h-8 w-8 animate-spin rounded-full border-2 border-primary-600/25 border-t-primary-600 dark:border-primary-400/25 dark:border-t-primary-400"></div>
    </div>
    <div
      v-else-if="error"
      class="rounded-2xl border border-red-200 bg-red-50 px-5 py-8 text-center text-sm text-red-600 dark:border-red-500/30 dark:bg-red-500/10 dark:text-red-300"
    >
      {{ t('modelPlaza.loadFailed') }}
    </div>
    <PlazaCatalog
      v-else-if="isCatalog" v-model:search="searchQuery" v-model:query="query"
      :entries="catalog" :route-group="selectedGroupId === 'all' ? '' : String(selectedGroupId)"
      :price-display="priceDisplay" :performance-enabled="response?.performance_enabled"
      :score-source="response?.score_source"
    />
    <template v-else>
      <!-- 筛选区:平台 → 大分组卡片 → 模型搜索 -->
      <PlazaFilterBar
        :platforms="platforms"
        :groups="groupOptions"
        :rates="rates"
        :platform="selectedPlatform"
        :group-id="selectedGroupId"
        :rate="selectedRate"
        :search="searchQuery"
        @update:platform="selectedPlatform = $event"
        @update:group-id="selectedGroupId = $event"
        @update:rate="selectedRate = $event"
        @update:search="searchQuery = $event"
      />

      <!-- 分组分节的模型清单(默认按生效倍率升序) -->
      <div v-if="filteredGroups.length > 0" class="plaza-theme space-y-5">
        <PlazaGroupSection v-for="g in filteredGroups" :key="g.id" :group="g" :price-display="priceDisplay" />
      </div>
      <div
        v-else
        class="rounded-2xl border border-dashed border-gray-300 px-5 py-12 text-center text-sm text-gray-500 dark:border-dark-600 dark:text-dark-400"
      >
        {{ searchActive ? t('modelPlaza.noSearchResult') : t('modelPlaza.empty') }}
      </div>
    </template>
  </div>
</template>

<script setup lang="ts">
import { computed, defineAsyncComponent, ref, watch } from 'vue'
import { useWindowSize } from '@vueuse/core'
import { useRoute } from 'vue-router'
import { useI18n } from 'vue-i18n'
import { marked } from 'marked'
import DOMPurify from 'dompurify'
import Icon from '@/components/icons/Icon.vue'
import PlazaFilterBar from './PlazaFilterBar.vue'
import PlazaGroupSection from './PlazaGroupSection.vue'
import type { ModelPlazaGroup, ModelPlazaResponse } from '@/api/modelPlaza'
import { useAuthStore } from '@/stores/auth'
import { defaultPlazaCurrencySettings, hasPlazaCurrencyRates, plazaCustomerCurrency, type PlazaPriceDisplay } from '@/utils/plazaCurrency'
import { buildCatalog } from './plazaCatalog'
import type { PlazaQuery } from './plazaQuery'
import type { ModelPlazaMode } from '@/types'

const PlazaCatalog = defineAsyncComponent(() => import('./PlazaCatalog.vue'))

const props = withDefaults(defineProps<{
  showOverview?: boolean
  mode?: ModelPlazaMode
  response: ModelPlazaResponse | null
  loading: boolean
  error?: boolean
  /** 后台内嵌形态(AppLayout 内):隐藏页头。 */
  embedded?: boolean
}>(), { showOverview: true })

const query = defineModel<PlazaQuery>('query', { default: () => ({}) })
const { t } = useI18n()
const route = useRoute()
const authStore = useAuthStore()
const { width: viewportWidth } = useWindowSize()
const headerStyle = computed(() => {
  const state = window.history.state
  const height = state?.overviewTextHeight
  if (state?.overviewWidth !== viewportWidth.value || !Number.isFinite(height) || height <= 0) return
  return { '--overview-text-height': height + 'px' }
})
const isAuthenticated = computed(() => authStore.isAuthenticated)

const settlement = computed(() => props.response?.billing_settlement)
const priceDisplay = computed<PlazaPriceDisplay | undefined>(() => {
  const usdToCny = props.response?.usd_to_cny_rate
  const settings = props.response?.currency
  if (settlement.value) return { usdToCny: settlement.value.usd_to_cny_rate, settings: settings ?? defaultPlazaCurrencySettings(), settlement: settlement.value }
  if (!hasPlazaCurrencyRates(usdToCny, settings)) return undefined
  return { usdToCny: usdToCny!, settings: settings! }
})
const currencyExplanation = computed(() => {
  if (settlement.value) return t('modelPlaza.currency.settlementExplanation', { currency: settlement.value.currency })
  const settings = priceDisplay.value?.settings
  if (!settings) return t(isCatalog.value ? 'modelPlaza.catalog.unavailable' : 'modelPlaza.currency.unavailable')
  return t(isCatalog.value ? 'modelPlaza.catalog.explanation' : 'modelPlaza.currency.explanation', {
    value: settings.wallet_unit_value, currency: settings.wallet_currency
  })
})
const customerCurrency = computed(() => plazaCustomerCurrency(priceDisplay.value) ?? t('modelPlaza.currency.credits'))
const formatRate = (rate?: number) => rate?.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 6 })
const exchangeRateLabel = computed(() => formatRate(priceDisplay.value?.usdToCny))
const settlementRateLabel = computed(() => formatRate(settlement.value?.usd_to_cny_rate))

const selectedPlatform = ref<string>('all')
const selectedGroupId = ref<number | 'all'>('all')
const selectedRate = ref<number | 'all'>('all')
const searchQuery = ref(query.value.q ?? '')

const isCatalog = computed(() => props.mode === 'v2')
const populatedGroupCount = computed(() => props.response?.groups.filter(g => g.models.length).length ?? 0)
const catalog = computed(() => buildCatalog(props.response?.groups ?? [], props.response ?? {}))
const searchActive = computed(() => searchQuery.value.trim() !== '')

const descriptionHtml = computed(() => {
  const md = props.response?.description?.trim()
  if (!md) return ''
  return DOMPurify.sanitize(marked.parse(md) as string)
})

/** 生效倍率 = 用户专属倍率 ?? 分组默认倍率。 */
function effectiveRate(g: ModelPlazaGroup): number {
  return g.user_rate_multiplier ?? g.rate_multiplier
}

const platforms = computed(() =>
  [...new Set((props.response?.groups ?? []).map((g) => g.platform).filter(Boolean))].sort()
)

const groupOptions = computed(() =>
  (props.response?.groups ?? []).map((g) => ({
    id: g.id,
    name: g.name,
    platform: g.platform,
    rate: effectiveRate(g)
  }))
)

const rates = computed(() =>
  [...new Set(groupOptions.value.map((group) => group.rate))].sort((a, b) => a - b)
)

watch(rates, (values) => {
  if (selectedRate.value !== 'all' && !values.includes(selectedRate.value)) selectedRate.value = 'all'
})

watch([() => route?.query?.group_id, groupOptions], ([groupId]) => {
  const group = typeof groupId === 'string'
    ? groupOptions.value.find(({ id }) => String(id) === groupId)
    : undefined
  selectedPlatform.value = group?.platform ?? 'all'
  selectedGroupId.value = group?.id ?? 'all'
}, { immediate: true })

watch(() => route?.query?.group_id, () => {
  selectedRate.value = 'all'
})

/** 切换平台时若当前选中的分组不属于该平台，自动重置为全部。 */
watch(selectedPlatform, (nextPlatform) => {
  if (nextPlatform === 'all' || selectedGroupId.value === 'all') return
  const current = groupOptions.value.find((g) => g.id === selectedGroupId.value)
  if (!current || current.platform !== nextPlatform) {
    selectedGroupId.value = 'all'
  }
})

const filteredGroups = computed(() => {
  let groups = (props.response?.groups ?? []).flatMap(group => {
    if (!group.models.some(model => model.profile?.status === 'hidden')) return [group]
    const models = group.models.filter(model => model.profile?.status !== 'hidden')
    return models.length ? [{ ...group, models }] : []
  })
  if (selectedPlatform.value !== 'all') {
    groups = groups.filter((g) => g.platform === selectedPlatform.value)
  }
  if (selectedGroupId.value !== 'all') {
    groups = groups.filter((g) => g.id === selectedGroupId.value)
  }
  if (selectedRate.value !== 'all') {
    groups = groups.filter((g) => effectiveRate(g) === selectedRate.value)
  }
  // 模型名搜索:分组内只留命中的模型,整组无命中则隐藏该分组。
  const q = searchQuery.value.trim().toLowerCase()
  if (q) {
    groups = groups
      .map((g) => ({ ...g, models: g.models.filter((m) => [m.name, m.profile?.display_name || '', m.provider || '', ...(m.profile?.tags || []), ...(m.profile?.endpoints || [])].some(value => value.toLowerCase().includes(q))) }))
      .filter((g) => g.models.length > 0)
  }
  // 专属倍率会改变生效值,不能只依赖后端按默认倍率的排序。
  return [...groups].sort(
    (a, b) => effectiveRate(a) - effectiveRate(b) || a.name.localeCompare(b.name)
  )
})
</script>

<style>
/* The drawers teleport to body, so apply the plaza palette to their roots too. */
.plaza-theme {
  color: var(--ed-text);
  --c-primary-50: 241 244 247;
  --c-primary-100: 226 232 240;
  --c-primary-200: 199 211 225;
  --c-primary-300: 172 192 216;
  --c-primary-400: 134 158 187;
  --c-primary-500: 100 124 153;
  --c-primary-600: 71 91 116;
  --c-primary-700: 56 73 95;
  --c-primary-800: 43 58 78;
  --c-primary-900: 33 46 64;
}
.plaza-theme.modal-content {
  background: var(--ed-surface);
}
</style>

<style scoped>
/* Overview has two 1rem gaps. Reserve 8 + 16 + 12px for the closed
   currency summary and its margins. Let expanded content grow normally. */
.catalog-header {
  min-height: calc(var(--overview-text-height, 7.5rem) + 2rem - 36px);
  display: flex;
  flex-direction: column;
  justify-content: center;
  gap: 1rem;
}

@media (min-width: 768px) {
  .catalog-header {
    flex-direction: row;
    justify-content: space-between;
    align-items: center;
  }
}

@media (max-width: 639px) {
  .catalog-header { --overview-text-height: 11.75rem; }
}
.catalog-header + .plaza-currency-summary {
  margin-top: 8px;
}
.catalog-header + .plaza-currency-summary > summary {
  line-height: 16px;
}
.catalog-header + .plaza-currency-summary[open] > summary {
  margin-bottom: 8px;
}
.catalog-header + .plaza-currency-summary + div {
  margin-top: 12px;
}

.plaza-description {
  line-height: 1.7;
  overflow-wrap: anywhere;
}

.plaza-description :deep(h1),
.plaza-description :deep(h2),
.plaza-description :deep(h3) {
  @apply mb-2 mt-3 font-semibold text-gray-900 first:mt-0 dark:text-white;
}

.plaza-description :deep(p) {
  @apply mb-2 text-gray-700 last:mb-0 dark:text-dark-200;
}

.plaza-description :deep(a) {
  @apply text-primary-600 underline underline-offset-4 hover:text-primary-700 dark:text-primary-300;
}

.plaza-description :deep(ul) {
  @apply mb-2 list-disc pl-5;
}

.plaza-description :deep(ol) {
  @apply mb-2 list-decimal pl-5;
}

.plaza-description :deep(li) {
  @apply mb-0.5 text-gray-700 dark:text-dark-200;
}

.plaza-description :deep(code) {
  @apply rounded bg-gray-100 px-1.5 py-0.5 font-mono text-xs dark:bg-dark-800;
}

.plaza-description :deep(blockquote) {
  @apply my-2 border-l-4 border-gray-300 pl-3 text-gray-600 dark:border-dark-600 dark:text-dark-300;
}
</style>
