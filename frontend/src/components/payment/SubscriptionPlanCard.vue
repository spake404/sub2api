<template>
  <div
    :class="[
      'plan-card group relative flex flex-col overflow-hidden rounded-2xl border transition-all duration-200 hover:-translate-y-0.5 hover:shadow-lg',
      featured ? 'plan-card-featured' : 'plan-card-regular',
    ]"
  >
    <div class="flex flex-1 flex-col p-6">
      <!-- Header: title + top-right badge -->
      <div class="flex items-start justify-between gap-3">
        <div class="min-w-0 flex-1">
          <h3
            :title="plan.name"
            class="min-w-0 break-words [overflow-wrap:anywhere] text-lg font-bold leading-snug text-[var(--ed-text)] line-clamp-2"
          >
            {{ plan.name }}
          </h3>
        </div>
        <span
          v-if="featured"
          class="shrink-0 rounded-full bg-[#365068] px-3 py-1 text-[11px] font-semibold text-white"
        >
          {{ t('editorial.payment.recommended') }}
        </span>
        <span
          v-else
          class="shrink-0 rounded-md bg-sky-50 px-2.5 py-1 text-[11px] font-semibold text-sky-700 dark:bg-sky-900/30 dark:text-sky-300"
        >
          {{ pLabel }}
        </span>
      </div>

      <!-- Description -->
      <p v-if="plan.description" class="mt-2.5 min-h-[2.5rem] text-xs leading-relaxed text-[var(--ed-text-secondary)] line-clamp-2">
        {{ plan.description }}
      </p>
      <div v-else class="mt-2.5 min-h-[1rem]" />

      <!-- Price Block -->
      <div class="mt-4">
        <div class="editorial-tabular flex flex-wrap items-baseline gap-x-2 gap-y-1">
          <span
            v-if="plan.original_price"
            class="text-sm text-[var(--ed-text-muted)] line-through"
          >
            {{ planCurrencySymbol }}{{ plan.original_price }}<template v-if="plan.currency"> {{ plan.currency }}</template>
          </span>
          <span class="flex items-baseline gap-0.5 text-[var(--ed-text)]">
            <span class="text-lg font-bold">{{ planCurrencySymbol }}</span>
            <span class="text-3xl font-extrabold tracking-tight">{{ plan.price }}</span>
            <span v-if="plan.currency" class="ml-0.5 text-xs font-medium text-[var(--ed-text-muted)]">{{ plan.currency }}</span>
          </span>
          <span class="text-xs text-[var(--ed-text-muted)]">/ {{ validitySuffix }}</span>
        </div>

        <div class="mt-2 flex flex-wrap items-center gap-1.5">
          <span
            v-if="discountPercent > 0"
            class="rounded-md px-2 py-0.5 text-[11px] font-semibold"
            :class="featured ? 'bg-[#365068]/12 text-[#365068] dark:bg-sky-900/30 dark:text-sky-200' : 'bg-amber-50 text-amber-800 dark:bg-amber-900/30 dark:text-amber-200'"
          >
            {{ t('editorial.payment.savePercent', { percent: discountPercent }) }}
          </span>
          <span
            v-if="featured"
            class="rounded-md bg-white/80 px-2 py-0.5 text-[11px] font-medium text-[var(--ed-text-secondary)] ring-1 ring-inset ring-black/5 dark:bg-dark-700/70 dark:ring-white/10"
          >
            {{ pLabel }}
          </span>
          <span class="editorial-tabular rounded-md bg-[var(--ed-surface-muted)] px-2 py-0.5 text-[11px] font-medium text-[var(--ed-text-secondary)]">
            {{ t('payment.planCard.rate') }} {{ rateDisplay }}
          </span>
        </div>
      </div>

      <!-- Subscribe CTA Button -->
      <button
        type="button"
        class="plan-cta-btn mt-5 w-full rounded-xl py-2.5 text-sm font-semibold text-white transition-all active:scale-[0.98]"
        @click="emit('select', plan)"
      >
        {{ isRenewal ? t('payment.renewNow') : t('payment.subscribeNow') }}
      </button>

      <!-- Divider -->
      <div class="my-5 border-t border-[var(--ed-border)]" />

      <!-- Features & Quota Checklist -->
      <div class="flex-1">
        <p class="mb-3 text-xs font-medium text-[var(--ed-text-muted)]">{{ t('editorial.payment.featuresTitle') }}</p>
        <ul class="space-y-2.5 text-xs text-[var(--ed-text-secondary)]">
          <li v-if="plan.daily_limit_usd != null" class="flex items-start gap-2.5">
            <span class="plan-check-icon" :class="featured ? 'plan-check-featured' : 'plan-check-regular'" aria-hidden="true">✓</span>
            <span class="editorial-tabular">{{ t('payment.planCard.dailyLimit') }} ${{ plan.daily_limit_usd }}</span>
          </li>
          <li v-if="plan.weekly_limit_usd != null" class="flex items-start gap-2.5">
            <span class="plan-check-icon" :class="featured ? 'plan-check-featured' : 'plan-check-regular'" aria-hidden="true">✓</span>
            <span class="editorial-tabular">{{ t('payment.planCard.weeklyLimit') }} ${{ plan.weekly_limit_usd }}</span>
          </li>
          <li v-if="plan.monthly_limit_usd != null" class="flex items-start gap-2.5">
            <span class="plan-check-icon" :class="featured ? 'plan-check-featured' : 'plan-check-regular'" aria-hidden="true">✓</span>
            <span class="editorial-tabular">{{ t('payment.planCard.monthlyLimit') }} ${{ plan.monthly_limit_usd }}</span>
          </li>
          <li v-if="plan.daily_limit_usd == null && plan.weekly_limit_usd == null && plan.monthly_limit_usd == null" class="flex items-start gap-2.5">
            <span class="plan-check-icon" :class="featured ? 'plan-check-featured' : 'plan-check-regular'" aria-hidden="true">✓</span>
            <span>{{ t('payment.planCard.quota') }} · {{ t('payment.planCard.unlimited') }}</span>
          </li>
          <li v-if="hasPeakRate" class="flex items-start gap-2.5">
            <span class="plan-check-icon" :class="featured ? 'plan-check-featured' : 'plan-check-regular'" aria-hidden="true">✓</span>
            <span>{{ t('payment.planCard.peakRate') }} {{ peakRateDisplay }}</span>
          </li>
          <li v-if="modelScopeLabels.length > 0" class="flex items-start gap-2.5">
            <span class="plan-check-icon" :class="featured ? 'plan-check-featured' : 'plan-check-regular'" aria-hidden="true">✓</span>
            <span>{{ t('payment.planCard.models') }}: {{ modelScopeLabels.join(' · ') }}</span>
          </li>
          <li v-for="feature in plan.features || []" :key="feature" class="flex items-start gap-2.5">
            <span class="plan-check-icon" :class="featured ? 'plan-check-featured' : 'plan-check-regular'" aria-hidden="true">✓</span>
            <span class="leading-relaxed">{{ feature }}</span>
          </li>
        </ul>
      </div>
    </div>
  </div>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { SubscriptionPlan } from '@/types/payment'
import type { UserSubscription } from '@/types'
import { useAppStore } from '@/stores/app'
import { hasPeakRate as groupHasPeakRate, formatPeakRateWindow, serverTimezoneLabel } from '@/utils/peak-rate'
import { planValiditySuffix } from './validity'
import { currencySymbol } from '@/components/payment/currency'
import { platformLabel } from '@/utils/platformColors'

const props = withDefaults(
  defineProps<{
    plan: SubscriptionPlan
    activeSubscriptions?: UserSubscription[]
    featured?: boolean
  }>(),
  { featured: false }
)
const emit = defineEmits<{ select: [plan: SubscriptionPlan] }>()
const { t } = useI18n()

const platform = computed(() => props.plan.group_platform || '')
const isRenewal = computed(() =>
  props.activeSubscriptions?.some(s => s.group_id === props.plan.group_id && s.status === 'active') ?? false
)

const pLabel = computed(() => platformLabel(platform.value))

const discountPercent = computed(() => {
  if (!props.plan.original_price || props.plan.original_price <= 0) return 0
  const pct = Math.round((1 - props.plan.price / props.plan.original_price) * 100)
  return pct > 0 ? pct : 0
})

const rateDisplay = computed(() => {
  const rate = props.plan.rate_multiplier ?? 1
  return `×${Number(rate.toPrecision(10))}`
})

const appStore = useAppStore()
const planCurrencySymbol = computed(() => currencySymbol(props.plan.currency || 'USD'))

const hasPeakRate = computed(() => groupHasPeakRate(props.plan))

const peakRateDisplay = computed(() => {
  return formatPeakRateWindow(props.plan, serverTimezoneLabel(appStore.cachedPublicSettings?.server_utc_offset))
})

const MODEL_SCOPE_LABELS: Record<string, string> = {
  claude: 'Claude',
  gemini_text: 'Gemini',
  gemini_image: 'Imagen',
}

const modelScopeLabels = computed(() => {
  if (platform.value !== 'antigravity') return []
  const scopes = props.plan.supported_model_scopes
  if (!scopes || scopes.length === 0) return []
  return scopes.map(s => MODEL_SCOPE_LABELS[s] || s)
})

const validitySuffix = computed(() => planValiditySuffix(props.plan, t))
</script>

<style scoped>
.plan-card-regular {
  background: var(--ed-surface);
  border-color: var(--ed-border);
  box-shadow: var(--ed-card-shadow);
}
.plan-card-featured {
  background: linear-gradient(180deg, rgba(132, 160, 188, 0.22) 0%, rgba(255, 255, 255, 0.96) 44%, #ffffff 100%);
  border-color: rgba(114, 144, 174, 0.55);
  box-shadow: 0 8px 28px rgba(54, 80, 104, 0.09);
}
.plan-cta-btn {
  background: #147189;
}
.plan-cta-btn:hover {
  background: #105e73;
}
.plan-check-icon {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 1.05rem;
  height: 1.05rem;
  margin-top: 0.1rem;
  flex-shrink: 0;
  border-radius: 9999px;
  font-size: 0.65rem;
  font-weight: 700;
  line-height: 1;
}
.plan-check-regular {
  background: rgba(20, 113, 137, 0.12);
  color: #147189;
}
.plan-check-featured {
  background: #365068;
  color: #ffffff;
}
</style>

<style>
html.dark .plan-card-featured {
  background: linear-gradient(180deg, rgba(100, 124, 153, 0.24) 0%, rgba(32, 34, 40, 0.96) 46%, #202228 100%);
  border-color: rgba(132, 160, 188, 0.45);
}
html.dark .plan-check-regular {
  background: rgba(56, 189, 248, 0.16);
  color: #7dd3fc;
}
</style>
