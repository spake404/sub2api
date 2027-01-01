<template>
  <div class="space-y-4">
    <header class="flex flex-col items-start gap-3 px-1">
      <div>
        <h1 class="editorial-serif text-4xl font-semibold tracking-tight sm:text-[52px] sm:leading-[1.12]">{{ t('editorial.title') }}</h1>
        <div class="mt-1.5 flex flex-wrap items-center gap-2.5">
          <p class="break-all text-base text-[var(--ed-text-secondary)]">{{ t('editorial.welcome', { name: user?.username || user?.email || '' }) }}</p>
          <span
            v-if="showHatsAndBadges"
            class="inline-flex items-center gap-1 rounded-full border border-emerald-700/20 bg-gradient-to-r from-emerald-50/90 to-rose-50/80 px-2.5 py-0.5 text-xs font-medium text-emerald-900 dark:border-emerald-400/25 dark:from-emerald-950/45 dark:to-rose-950/35 dark:text-emerald-200"
          >
            <span aria-hidden="true">🎄</span>
            <span>圣诞与冬日安康 · 愿今日灵感如雪轻盈</span>
          </span>
        </div>
      </div>
      <dl class="editorial-tabular flex flex-wrap items-end gap-x-8 gap-y-2 sm:gap-x-10">
        <div>
          <dt class="flex items-center gap-2 text-xs text-[var(--ed-text-secondary)]">
            {{ t('editorial.balance') }}
            <RouterLink v-if="rechargeLink" :to="rechargeLink" class="btn btn-secondary rounded-md px-2.5 py-0.5 text-[11px] font-medium">{{ t('editorial.recharge') }}</RouterLink>
          </dt>
          <dd class="mt-1 text-2xl font-bold tracking-tight sm:text-[28px] sm:leading-none">{{ walletSymbol ?? '$' }}{{ formatBalance(balance) }}</dd>
        </div>
        <div>
          <dt class="text-xs text-[var(--ed-text-secondary)]">{{ t('editorial.todayCost') }}</dt>
          <dd class="mt-1 text-2xl font-bold tracking-tight sm:text-[28px] sm:leading-none">{{ stats ? `${costPrefix ?? '$'}${formatBalance(stats.today_actual_cost ?? stats.today_cost ?? 0)}` : '—' }}</dd>
        </div>
      </dl>
    </header>

    <div class="mx-auto w-full max-w-[1260px] space-y-6 min-[2200px]:-mt-24">
      <CheckinJournalCard v-if="prefs.checkinEnabled" />
      <EditorialPromoRow :builtin-chat="builtinChat" :platform-quotas="platformQuotas" :plans-link="plansLink" />

      <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <section class="card flex min-h-[330px] min-w-0 flex-col p-5 sm:p-6 lg:col-span-4">
          <div class="flex items-center justify-between gap-2">
            <div class="flex items-center gap-1.5">
              <h2 class="text-[15px] font-semibold tracking-tight">{{ t('editorial.analytics.distribution') }}</h2>
              <button type="button" class="editorial-icon-btn" :disabled="loading || loadingCharts" :aria-label="t('common.refresh')" :title="t('common.refresh')" @click="emit('refresh')">
                <Icon name="refresh" size="xs" aria-hidden="true" />
              </button>
            </div>
            <p class="editorial-tabular text-xs text-[var(--ed-text-muted)]">
              {{ stats ? `${stats.total_requests.toLocaleString(locale)} / ${formatTokens(stats.total_tokens)}` : '—' }}
            </p>
          </div>
          <div v-if="loadingCharts && !models.length" class="grid flex-1 place-items-center"><LoadingSpinner size="sm" /></div>
          <div v-else-if="models.length" class="mt-5 flex flex-1 flex-col items-center justify-center gap-5">
            <div class="h-44 w-44 shrink-0">
              <Doughnut :data="modelData" :options="doughnutOptions" :aria-label="t('editorial.analytics.distribution')" role="img" />
            </div>
            <ul class="grid w-full grid-cols-2 gap-x-4 gap-y-2 text-xs">
              <li v-for="(model, index) in models.slice(0, 5)" :key="model.model" class="flex items-center gap-2">
                <span class="h-2 w-2 shrink-0 rounded-full" :style="{ backgroundColor: modelPalette[index] }" aria-hidden="true"></span>
                <span class="min-w-0 flex-1 truncate" :title="model.model">{{ model.model }}</span>
                <span class="editorial-tabular text-[var(--ed-text-muted)]">{{ formatTokens(model.total_tokens) }}</span>
              </li>
            </ul>
          </div>
          <p v-else class="grid flex-1 place-items-center text-sm text-[var(--ed-text-secondary)]">{{ t('dashboard.noDataAvailable') }}</p>
        </section>

        <section class="card flex min-h-[330px] min-w-0 flex-col p-5 sm:p-6 lg:col-span-8">
          <div class="flex flex-wrap items-center justify-between gap-2">
            <div class="flex items-center gap-1.5">
              <h2 class="text-[15px] font-semibold tracking-tight">{{ t('editorial.analytics.trend') }}</h2>
              <button type="button" class="editorial-icon-btn" :disabled="loading || loadingCharts" :aria-label="t('common.refresh')" :title="t('common.refresh')" @click="emit('refresh')">
                <Icon name="refresh" size="xs" aria-hidden="true" />
              </button>
            </div>
            <div class="flex flex-wrap items-center gap-3">
              <ul class="flex flex-wrap gap-x-2.5 gap-y-1 text-[11px] text-[var(--ed-text-muted)]">
                <li v-for="series in tokenSeries" :key="series.field" class="flex items-center gap-1">
                  <span class="h-1.5 w-1.5 rounded-full" :style="{ backgroundColor: series.color }" aria-hidden="true"></span>
                  {{ t(`editorial.analytics.${series.label}`) }}
                </li>
              </ul>
              <div class="editorial-pill inline-flex rounded-full p-0.5 text-[11px]" role="group" :aria-label="t('dashboard.granularity')">
                <button v-for="period in periods" :key="period" type="button" class="editorial-segment rounded-full px-2 py-0.5" :aria-pressed="period === granularity" :disabled="loadingCharts" @click="changeGranularity(period)">
                  {{ t(`editorial.analytics.${period}`) }}
                </button>
              </div>
            </div>
          </div>
          <div v-if="loadingCharts && !trendData.length" class="grid flex-1 place-items-center"><LoadingSpinner size="sm" /></div>
          <div v-else-if="trendData.length" class="mt-5 h-60 flex-1">
            <Bar :data="barData" :options="barOptions" :aria-label="t('editorial.analytics.trend')" role="img" />
          </div>
          <p v-else class="grid flex-1 place-items-center text-sm text-[var(--ed-text-secondary)]">{{ t('dashboard.noDataAvailable') }}</p>
          <div class="mt-3 flex justify-end">
            <DateRangePicker :start-date="startDate" :end-date="endDate"
              @update:start-date="emit('update:startDate', $event)" @update:end-date="emit('update:endDate', $event)" @change="emit('dateRangeChange')" />
          </div>
        </section>
      </div>

      <div class="grid grid-cols-1 gap-5 lg:grid-cols-12">
        <div class="min-w-0 lg:col-span-8">
          <UserDashboardRecentUsage class="h-full" :data="recentUsage" :loading="loadingUsage" />
        </div>
        <div class="min-w-0 self-start space-y-3 lg:col-span-4">
          <UserDashboardQuickActions :has-yesterday-rank="yesterdayRanks.length > 0" :rank-expanded="rankExpanded" @toggle-yesterday-rank="rankExpanded = !rankExpanded" />
          <section v-if="yesterdayRanks.length" v-show="rankExpanded" id="dashboard-yesterday-rank" :aria-label="t('usageDiscount.viewYesterday')" class="space-y-2">
            <PrivateUsageRankStrip v-for="rank in yesterdayRanks" :key="`${rank.group_id ?? 0}:${rank.day}`" :snapshot="rank" />
          </section>
        </div>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useMutationObserver } from '@vueuse/core'
import { ArcElement, BarElement, CategoryScale, Chart as ChartJS, LinearScale, Tooltip, type ChartOptions } from 'chart.js'
import { Bar, Doughnut } from 'vue-chartjs'
import DateRangePicker from '@/components/common/DateRangePicker.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import Icon from '@/components/icons/Icon.vue'
import CheckinJournalCard from './CheckinJournalCard.vue'
import EditorialPromoRow from './EditorialPromoRow.vue'
import PrivateUsageRankStrip from './PrivateUsageRankStrip.vue'
import UserDashboardQuickActions from './UserDashboardQuickActions.vue'
import UserDashboardRecentUsage from './UserDashboardRecentUsage.vue'
import { useCustomerSummary } from '@/composables/useCustomerSummary'
import { useWorkbenchPreferences } from '@/composables/useWorkbenchPreferences'
import { useWinterTheme } from '@/composables/useWinterTheme'
import { FeatureFlags, isFeatureFlagEnabled } from '@/utils/featureFlags'
import { formatTokensK as formatTokens } from '@/utils/format'
import type { UserWorkbenchStats } from '@/api/usage'
import type { ModelStat, PlatformQuotaItem, TrendDataPoint, UsageLog, User } from '@/types'

ChartJS.register(ArcElement, BarElement, CategoryScale, LinearScale, Tooltip)

const props = defineProps<{
  builtinChat?: boolean
  walletSymbol?: string
  costPrefix?: string
  stats: UserWorkbenchStats | null
  user: User | null
  balance: number
  isSimple: boolean
  platformQuotas: PlatformQuotaItem[] | null
  trendData: TrendDataPoint[]
  modelStats: ModelStat[]
  recentUsage: UsageLog[]
  loading: boolean
  loadingCharts: boolean
  loadingUsage: boolean
  startDate: string
  endDate: string
  granularity: 'hour' | 'day'
}>()

const emit = defineEmits<{
  'update:startDate': [value: string]
  'update:endDate': [value: string]
  'update:granularity': [value: 'hour' | 'day']
  dateRangeChange: []
  granularityChange: []
  refresh: []
}>()

const { t, locale } = useI18n()
const { prefs } = useWorkbenchPreferences()
const { showHatsAndBadges } = useWinterTheme()
const { stats: summaryStats } = useCustomerSummary()
const rankExpanded = ref(false)
const yesterdayRanks = computed(() => (summaryStats.value?.usage_discount_ranks ?? []).filter(rank => Number.isSafeInteger(rank.rank) && rank.rank > 0))
watch(() => props.user?.id, () => { rankExpanded.value = false }, { flush: 'sync' })
const paymentEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.payment))
const subscriptionEnabled = computed(() => isFeatureFlagEnabled(FeatureFlags.subscription))
const rechargeLink = computed(() => paymentEnabled.value ? '/purchase' : props.isSimple ? null : '/redeem')
const plansLink = computed(() => {
  if (!subscriptionEnabled.value) return null
  if (paymentEnabled.value) return '/purchase?tab=subscription'
  return !props.isSimple ? '/subscriptions' : null
})
const balanceFormatter = new Intl.NumberFormat('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
const formatBalance = (value: number) => balanceFormatter.format(value)

const modelPalette = ['#b8a992', '#475b74', '#8e9aaf', '#cbd5e1', '#6b7b8c', '#d6ccc2', '#9fb1bc', '#a39582']
const models = computed(() => props.modelStats.filter(model => model.total_tokens > 0).sort((first, second) => second.total_tokens - first.total_tokens))
const modelData = computed(() => ({
  labels: models.value.map(model => model.model),
  datasets: [{
    data: models.value.map(model => model.total_tokens),
    backgroundColor: models.value.map((_, index) => modelPalette[index % modelPalette.length]),
    borderWidth: 0
  }]
}))
const doughnutOptions: ChartOptions<'doughnut'> = {
  responsive: true,
  maintainAspectRatio: false,
  cutout: '72%',
  plugins: { legend: { display: false }, tooltip: { callbacks: { label: context => `${context.label} · ${formatTokens(context.parsed)}` } } }
}

const periods = ['hour', 'day'] as const
const tokenSeries = [
  { field: 'input_tokens', label: 'input', color: '#475b74' },
  { field: 'output_tokens', label: 'output', color: '#8e9aaf' },
  { field: 'cache_read_tokens', label: 'cacheRead', color: '#b8a992' },
  { field: 'cache_creation_tokens', label: 'cacheCreate', color: '#cbd5e1' }
] as const

const barData = computed(() => ({
  labels: props.trendData.map(point => point.date),
  datasets: tokenSeries.map(series => ({
    label: t(`editorial.analytics.${series.label}`),
    data: props.trendData.map(point => point[series.field]),
    backgroundColor: series.color,
    borderRadius: 2,
    maxBarThickness: 20
  }))
}))

const root = typeof document === 'undefined' ? null : document.documentElement
const isDark = ref(root?.classList.contains('dark') ?? false)
useMutationObserver(root, () => { isDark.value = root?.classList.contains('dark') ?? false }, { attributeFilter: ['class'] })
const barOptions = computed<ChartOptions<'bar'>>(() => {
  const tickColor = isDark.value ? '#c5cad8' : '#4b5563'
  return {
    responsive: true,
    maintainAspectRatio: false,
    interaction: { mode: 'index', intersect: false },
    plugins: {
      legend: { display: false },
      tooltip: {
        callbacks: {
          label: (context) => {
            const value = Number(context.parsed.y ?? 0)
            const dataIndex = context.dataIndex
            const total = context.chart.data.datasets.reduce((sum, dataset) => {
              const raw = dataset.data[dataIndex]
              return sum + (typeof raw === 'number' ? raw : 0)
            }, 0)
            const percent = total > 0 ? ((value / total) * 100).toFixed(1) : '0.0'
            const label = context.dataset.label || ''
            return `${label}: ${value.toLocaleString(locale.value)} (${percent}%)`
          }
        }
      }
    },
    scales: {
      x: { stacked: true, grid: { display: false }, border: { display: false }, ticks: { color: tickColor, maxTicksLimit: 6, maxRotation: 0 } },
      y: {
        stacked: true, beginAtZero: true,
        grid: { color: isDark.value ? 'rgba(255,255,255,0.07)' : 'rgba(17,24,39,0.06)', drawTicks: false },
        border: { display: false, dash: [2, 3] },
        ticks: { color: tickColor, maxTicksLimit: 5, padding: 6, callback: value => formatTokens(Number(value)) }
      }
    }
  }
})

function changeGranularity(period: (typeof periods)[number]) {
  if (period === props.granularity) return
  emit('update:granularity', period)
  emit('granularityChange')
}
</script>
