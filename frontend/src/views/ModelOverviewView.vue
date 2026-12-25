<template>
  <component :is="isEmbedded ? AppLayout : 'div'" class="bg-[var(--ed-bg)]">
    <PlazaNavBar v-if="!isEmbedded" />
    <section class="relative mx-auto max-w-7xl space-y-6 bg-[var(--ed-bg)] text-[var(--ed-text)]" :class="{ 'min-h-screen px-4 py-6 sm:px-6 lg:px-8 lg:py-8': !isEmbedded }">
      <WinterPageAccent v-if="!isEmbedded" />
      <header class="space-y-4 border-b border-[var(--ed-border-strong)] pb-5">
        <div ref="titleRow" class="flex items-center justify-between gap-3">
          <h1 class="editorial-serif text-3xl font-semibold tracking-tight sm:text-4xl">{{ t('modelOverview.title') }}</h1>
          <button v-if="authStore.isAdmin" type="button" class="btn btn-secondary ml-auto text-sm" :disabled="!data" @click="showSettings = true">
            {{ t('modelOverview.settings') }}
          </button>
        </div>
        <div ref="descriptionRow" class="max-w-3xl">
          <p class="text-sm leading-6 text-[var(--ed-text-secondary)]">{{ t(data?.can_view_prices ? 'modelOverview.subtitle' : 'modelOverview.summaryOnly') }}</p>
          <p class="mt-2 whitespace-pre-line break-words text-sm leading-6 text-[var(--ed-text-secondary)]">
            {{ data?.model_overview?.rate_description || t('modelOverview.defaultRateDescription') }}
          </p>
        </div>
        <RouterLink v-if="data?.can_view_prices" :to="{ path: '/model-plaza', state: plazaState, query: embeddedQuery }" class="btn btn-secondary inline-flex text-sm">
          {{ t('modelOverview.openPlaza') }} →
        </RouterLink>
      </header>

      <p v-if="loading" class="py-12 text-center text-sm text-[var(--ed-text-secondary)]" role="status">{{ t('common.loading') }}</p>
      <p v-else-if="!data" class="card p-6 text-center text-sm text-red-700 dark:text-red-300" role="alert">{{ t('modelPlaza.loadFailed') }}</p>
      <template v-else>
        <div class="flex flex-col gap-3 lg:flex-row lg:items-start lg:justify-between">
          <div class="flex flex-wrap gap-2" role="group" :aria-label="t('modelOverview.platformFilter')">
            <button
              v-for="tab in platformTabs"
              :key="tab.value"
              type="button"
              class="rounded-lg border px-3 py-2 text-sm font-medium transition-colors"
              :class="selectedPlatform === tab.value ? 'border-[var(--ed-ink)] bg-[var(--ed-ink)] text-white' : 'border-[var(--ed-border)] bg-[var(--ed-surface)] hover:bg-[var(--ed-surface-muted)]'"
              :aria-pressed="selectedPlatform === tab.value"
              @click="selectedPlatform = tab.value"
            >
              {{ tab.label }} <span class="editorial-tabular ml-1 opacity-80">{{ tab.count }}</span>
            </button>
          </div>
          <div class="flex flex-col gap-2 sm:flex-row lg:shrink-0">
            <input v-model="search" type="search" class="input sm:w-52" :aria-label="t('modelOverview.search')" :placeholder="t('modelOverview.search')" />
            <select v-model="sort" class="input sm:w-auto" :aria-label="t('modelOverview.sort')">
              <option value="default">{{ t('modelOverview.defaultSort') }}</option>
              <option value="asc">{{ t('modelOverview.rateAscending') }}</option>
              <option value="desc">{{ t('modelOverview.rateDescending') }}</option>
            </select>
          </div>
        </div>

        <div v-if="filteredCards.length" class="grid grid-cols-1 gap-4 md:grid-cols-2 xl:grid-cols-3">
          <article v-for="card in filteredCards" :key="card.group.id" class="group card flex min-w-0 flex-col p-5">
            <div class="flex items-center justify-between gap-2">
              <div class="flex min-w-0 items-center gap-2 text-sm font-medium">
                <span class="flex h-8 w-8 shrink-0 items-center justify-center rounded-lg" :class="platformBadgeLightClass(card.group.platform)">
                  <PlatformIcon :platform="card.group.platform" size="md" />
                </span>
                <span class="break-all">{{ platformLabel(card.group.platform) }}</span>
              </div>
              <div class="flex shrink-0 flex-wrap items-center justify-end gap-1.5">
                <span v-if="card.config?.hidden" class="inline-flex items-center rounded-full bg-[var(--ed-surface-muted)] px-2 py-0.5 text-xs leading-4 text-[var(--ed-text-secondary)]">{{ t('modelOverview.hiddenBadge') }}</span>
                <span v-if="card.priceShare" class="group/tip editorial-tabular relative inline-flex items-center rounded-full bg-emerald-50 px-2.5 py-0.5 text-xs font-semibold leading-4 text-emerald-700 dark:bg-emerald-900/30 dark:text-emerald-300" tabindex="0" :aria-describedby="`overview-price-tip-${card.group.id}`">
                  {{ t('modelOverview.officialPriceShare', { share: card.priceShare }) }}
                  <span :id="`overview-price-tip-${card.group.id}`" role="tooltip" class="pointer-events-none invisible absolute bottom-full right-0 z-10 mb-1.5 w-60 rounded-lg bg-slate-900 px-3 py-2 text-xs font-normal leading-5 text-white shadow-lg group-hover/tip:visible group-focus/tip:visible">
                    {{ t('modelOverview.officialPriceTooltip') }}
                  </span>
                </span>
                <span class="editorial-tabular inline-flex items-center rounded-full bg-[var(--ed-surface-muted)] px-2.5 py-0.5 text-xs font-semibold leading-4 text-[var(--ed-text-secondary)]">
                  {{ t('modelOverview.rateBadge', { rate: card.rate }) }}
                </span>
              </div>
            </div>

            <div class="mt-4 flex flex-1 items-end justify-between gap-3">
              <div class="flex min-w-0 flex-1 flex-col justify-between self-stretch">
                <div>
                  <h2 class="editorial-serif break-words text-xl font-semibold">{{ card.title }}</h2>
                  <p class="mt-2 whitespace-pre-line break-words text-sm leading-6 text-[var(--ed-text-secondary)]">{{ card.description }}</p>
                </div>
                <p class="editorial-tabular mt-3 break-words text-xs text-[var(--ed-text-secondary)]">
                  {{ t('modelOverview.modelCount', { count: card.group.model_count }) }} · {{ card.tag }}
                </p>
              </div>
              <div v-if="card.mascot" class="relative flex h-28 w-24 shrink-0 items-end justify-center select-none">
                <span
                  aria-hidden="true"
                  class="pointer-events-none absolute bottom-1 h-20 w-20 rounded-full"
                  :style="{ background: card.mascot.halo }"
                />
                <img
                  :src="card.mascot.src"
                  :alt="card.mascot.alt"
                  loading="lazy"
                  decoding="async"
                  class="relative z-10 max-h-[110px] max-w-[94px] w-auto h-auto object-contain drop-shadow-[0_6px_10px_rgba(28,31,36,0.12)] transition-transform duration-200 group-hover:-translate-y-0.5"
                />
              </div>
            </div>

            <div class="mt-auto flex flex-wrap gap-2 pt-5">
              <RouterLink v-if="data.can_view_prices" :to="{ path: '/model-plaza', state: plazaState, query: { ...embeddedQuery, group_id: String(card.group.id) } }" class="btn btn-secondary flex-1 whitespace-nowrap text-sm">
                {{ t('modelOverview.viewPrices') }}
              </RouterLink>
              <button type="button" class="btn btn-primary flex-1 whitespace-nowrap text-sm" @click="useGroup(card.group)">
                {{ t('modelOverview.useNow') }}
              </button>
            </div>
          </article>
        </div>
        <p v-else class="rounded-xl border border-dashed border-[var(--ed-border-strong)] py-12 text-center text-sm text-[var(--ed-text-secondary)]">{{ t('modelOverview.empty') }}</p>
      </template>

      <ModelOverviewCreateKeyModal v-if="authStore.isAuthenticated && targetGroup" :group="targetGroup" @close="targetGroup = null" />
      <ModelOverviewSettingsModal
        v-if="authStore.isAdmin && showSettings && data"
        :groups="data.groups"
        :config="data.model_overview"
        @saved="applySettings"
        @close="showSettings = false"
      />
    </section>
  </component>
</template>

<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'
import { useElementSize, useWindowSize } from '@vueuse/core'
import { useRoute, useRouter } from 'vue-router'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import WinterPageAccent from '@/components/winter/WinterPageAccent.vue'
import PlatformIcon from '@/components/common/PlatformIcon.vue'
import PlazaNavBar from '@/components/modelPlaza/PlazaNavBar.vue'
import ModelOverviewCreateKeyModal from '@/components/modelOverview/ModelOverviewCreateKeyModal.vue'
import ModelOverviewSettingsModal from '@/components/modelOverview/ModelOverviewSettingsModal.vue'
import { getModelOverview, type ModelOverviewConfig, type ModelOverviewGroup, type ModelOverviewResponse } from '@/api/modelPlaza'
import { paymentAPI } from '@/api/payment'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { platformBadgeLightClass, platformLabel } from '@/utils/platformColors'
import gptChibi from '@/assets/images/mascots/gpt-chibi.png'
import deepseekChibi from '@/assets/images/mascots/deepseek-chibi.png'
import claudeChibi from '@/assets/images/mascots/claude-chibi.png'
import geminiChibi from '@/assets/images/mascots/gemini-chibi.png'
import grokChibi from '@/assets/images/mascots/grok-chibi.png'

interface PlatformMascot {
  src: string
  alt: string
  halo: string
}

const PLATFORM_MASCOTS: Record<string, PlatformMascot> = {
  openai: {
    src: gptChibi,
    alt: 'GPT Q版形象',
    halo: 'radial-gradient(circle at 50% 45%, rgba(167, 139, 250, 0.16), rgba(16, 185, 129, 0.08) 65%, transparent 100%)'
  },
  deepseek: {
    src: deepseekChibi,
    alt: 'DeepSeek Q版形象',
    halo: 'radial-gradient(circle at 50% 45%, rgba(59, 130, 246, 0.18), rgba(14, 165, 233, 0.07) 65%, transparent 100%)'
  },
  anthropic: {
    src: claudeChibi,
    alt: 'Claude Q版形象',
    halo: 'radial-gradient(circle at 50% 45%, rgba(249, 115, 22, 0.18), rgba(245, 158, 11, 0.07) 65%, transparent 100%)'
  },
  gemini: {
    src: geminiChibi,
    alt: 'Gemini Q版形象',
    halo: 'radial-gradient(circle at 50% 45%, rgba(99, 102, 241, 0.18), rgba(56, 189, 248, 0.08) 65%, transparent 100%)'
  },
  grok: {
    src: grokChibi,
    alt: 'Grok Q版形象',
    halo: 'radial-gradient(circle at 50% 45%, rgba(113, 113, 122, 0.18), rgba(245, 158, 11, 0.08) 65%, transparent 100%)'
  }
}

function resolveMascot(platform: string): PlatformMascot | undefined {
  return PLATFORM_MASCOTS[platform.toLowerCase()]
}

const { t } = useI18n()
const route = useRoute()
const router = useRouter()
const appStore = useAppStore()
const authStore = useAuthStore()
const isEmbedded = computed(() => route.query.embedded === '1' && authStore.isAuthenticated)
// Keep the button at the same height even when the configured rate note wraps.
const titleRow = ref<HTMLElement>()
const descriptionRow = ref<HTMLElement>()
const { height: titleHeight } = useElementSize(titleRow)
const { height: descriptionHeight } = useElementSize(descriptionRow)
const { width: overviewWidth } = useWindowSize()
const plazaState = computed(() => ({
  overviewWidth: overviewWidth.value,
  overviewTextHeight: titleHeight.value + descriptionHeight.value
}))
const embeddedQuery = computed(() => isEmbedded.value ? { embedded: '1' } : {})

const data = ref<ModelOverviewResponse | null>(null)
const baseRecharge = ref<{ currency: string; creditsPerPaymentUnit: number }>({ currency: 'CNY', creditsPerPaymentUnit: 1 })
const loading = ref(true)
const showSettings = ref(false)
const targetGroup = ref<ModelOverviewGroup | null>(null)
const selectedPlatform = ref('')
const search = ref('')
const sort = ref<'default' | 'asc' | 'desc'>('default')
const percentFormat = new Intl.NumberFormat(undefined, { style: 'percent', maximumFractionDigits: 2 })

function priceShare(group: ModelOverviewGroup, rate: number, overview: ModelOverviewResponse): string | undefined {
  const { usd_to_cny_rate: fx } = overview
  if (group.subscription_type === 'subscription' || !(rate > 0 && fx && fx > 0)) return

  const { currency: payCurrency, creditsPerPaymentUnit } = baseRecharge.value
  if (!(creditsPerPaymentUnit > 0)) return
  const cnyPerPaymentUnit = payCurrency === 'USD' ? fx : 1
  const officialCurrency = overview.official_platform_currencies[group.platform] ?? overview.official_currency
  const cnyCostPerOfficialUnit = (rate / creditsPerPaymentUnit) * cnyPerPaymentUnit
  const share = officialCurrency === 'CNY' ? cnyCostPerOfficialUnit : cnyCostPerOfficialUnit / fx
  return percentFormat.format(share)
}

const visibleCards = computed(() => {
  const overview = data.value
  if (!overview) return []
  const configs = new Map(overview.model_overview?.cards?.map((card) => [card.group_id, card]))
  return overview.groups.filter((group) => authStore.isAdmin || !configs.get(group.id)?.hidden).map((group) => {
    const config = configs.get(group.id)
    const rate = group.user_rate_multiplier ?? group.rate_multiplier
    return {
      group, config, rate,
      title: config?.title || group.name,
      description: config?.description || group.description || t('modelOverview.defaultDescription', { count: group.model_count }),
      tag: config?.tag || t(group.subscription_type === 'subscription' ? 'modelOverview.subscription' : 'modelOverview.payAsYouGo'),
      priceShare: priceShare(group, rate, overview),
      mascot: resolveMascot(group.platform)
    }
  })
})

const platformTabs = computed(() => {
  const counts = new Map<string, number>()
  for (const { group } of visibleCards.value) {
    counts.set(group.platform, (counts.get(group.platform) ?? 0) + 1)
  }
  return [
    { value: '', label: t('modelOverview.all'), count: visibleCards.value.length },
    ...[...counts].map(([value, count]) => ({ value, label: platformLabel(value), count }))
      .sort((a, b) => a.label.localeCompare(b.label))
  ]
})

const filteredCards = computed(() => {
  const query = search.value.trim().toLowerCase()
  return visibleCards.value.filter(({ group, title, description, tag }) => {
    return (!selectedPlatform.value || group.platform === selectedPlatform.value) &&
      (!query || [title, group.name, description, tag].some((text) => text.toLowerCase().includes(query)))
  }).sort((a, b) => {
    if (sort.value === 'default') {
      const order = (a.config?.sort_order ?? Infinity) - (b.config?.sort_order ?? Infinity)
      if (order) return order
    }
    const rate = sort.value === 'desc' ? b.rate - a.rate : a.rate - b.rate
    return rate || a.title.localeCompare(b.title)
  })
})

function useGroup(group: ModelOverviewGroup) {
  if (!authStore.isAuthenticated) {
    void router.push({ path: '/login', query: { redirect: route.fullPath } })
    return
  }
  targetGroup.value = group
}

function applySettings(config: ModelOverviewConfig) {
  if (data.value) data.value.model_overview = config
  showSettings.value = false
}

onMounted(async () => {
  void appStore.fetchPublicSettings()
  try {
    const [overview, checkoutRes] = await Promise.all([
      getModelOverview(),
      authStore.isAuthenticated ? paymentAPI.getCheckoutInfo().catch(() => null) : Promise.resolve(null)
    ])
    const checkout = checkoutRes?.data
    if (checkout) {
      const multiplier = Number(checkout.balance_recharge_multiplier)
      const firstMethod = Object.values(checkout.methods ?? {}).find((m) => m && typeof m === 'object') as { currency?: string } | undefined
      const methodCurrency = (firstMethod?.currency || 'CNY').toUpperCase()
      baseRecharge.value = {
        currency: methodCurrency === 'USD' ? 'USD' : 'CNY',
        creditsPerPaymentUnit: Number.isFinite(multiplier) && multiplier > 0 ? multiplier : 1
      }
    }
    data.value = overview
  } catch {
    data.value = null
  } finally {
    loading.value = false
  }
})
</script>
