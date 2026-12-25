<template>
  <AppLayout>
    <div class="space-y-7 pb-8">
      <!-- Editorial Hero -->
      <header class="flex flex-wrap items-end justify-between gap-4 px-1 pt-1">
        <div class="min-w-0">
          <p class="text-[11px] font-medium uppercase tracking-[0.14em] text-[var(--ed-text-muted)]">
            {{ t('editorial.affiliate.eyebrow') }}
          </p>
          <h1 class="editorial-serif mt-2 text-3xl font-semibold tracking-tight text-[var(--ed-text)] sm:text-[42px] sm:leading-[1.12]">
            {{ t('editorial.affiliate.heroTitle') }}
          </h1>
          <p class="mt-2.5 text-sm text-[var(--ed-text-secondary)]">
            {{ t('editorial.affiliate.heroSubtitle') }}
          </p>
        </div>
        <div class="hidden items-center gap-3 text-[var(--ed-text)] sm:flex" aria-hidden="true">
          <svg class="h-14 w-16 opacity-85" viewBox="0 0 88 72" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
            <rect x="8" y="20" width="52" height="38" rx="6" />
            <path d="M10 24l24 18 24-18" />
            <path d="M52 10h24a4 4 0 0 1 4 4v14a4 4 0 0 1-4 4H64l-8 6v-6h-4a4 4 0 0 1-4-4V14a4 4 0 0 1 4-4z" fill="var(--ed-surface)" />
            <circle cx="58" cy="21" r="1.2" fill="currentColor" />
            <circle cx="64" cy="21" r="1.2" fill="currentColor" />
            <circle cx="70" cy="21" r="1.2" fill="currentColor" />
          </svg>
        </div>
      </header>

      <div v-if="loading" class="flex justify-center py-12">
        <div
          class="h-8 w-8 animate-spin rounded-full border-2 border-primary-500 border-t-transparent"
        ></div>
      </div>

      <template v-else-if="detail">
        <!-- Airmail Postcard Main Card -->
        <section class="affiliate-postcard overflow-hidden rounded-2xl">
          <div class="affiliate-airmail-bar h-2 w-full" aria-hidden="true"></div>
          <div class="grid grid-cols-1 lg:grid-cols-2 lg:divide-x lg:divide-[var(--ed-border)]">
            <!-- Left Half: Invitation Letter & Steps -->
            <div v-if="showRechargeRebate" class="flex flex-col justify-between p-6 sm:p-8 lg:p-9">
              <div>
                <p class="text-[11px] font-medium uppercase tracking-[0.14em] text-[var(--ed-text-muted)]">
                  {{ t('editorial.affiliate.letterEyebrow') }}
                </p>
                <h2 class="editorial-serif mt-2.5 text-2xl font-semibold tracking-tight text-[var(--ed-text)] sm:text-[30px]">
                  {{ t('affiliate.title') }}
                </h2>
                <p class="mt-2 text-sm text-[var(--ed-text-secondary)]">
                  {{ t('affiliate.description') }}
                </p>
              </div>

              <div class="mt-8">
                <p class="text-xs font-semibold tracking-wide text-[var(--ed-text)]">
                  {{ t('affiliate.tips.title') }}
                </p>
                <ol class="mt-3 divide-y divide-dashed divide-[var(--ed-border-strong)] text-sm text-[var(--ed-text-secondary)]">
                  <li class="flex items-start gap-3 py-3">
                    <span class="affiliate-step-badge">1</span>
                    <span>{{ t('affiliate.tips.line1') }}</span>
                  </li>
                  <li class="flex items-start gap-3 py-3">
                    <span class="affiliate-step-badge">2</span>
                    <span>{{ t('affiliate.tips.line2', { rate: `${formattedRebateRate}%` }) }}</span>
                  </li>
                  <li class="flex items-start gap-3 py-3">
                    <span class="affiliate-step-badge">3</span>
                    <span>{{ t('affiliate.tips.line3') }}</span>
                  </li>
                  <li v-if="detail.aff_frozen_quota > 0" class="flex items-start gap-3 py-3">
                    <span class="affiliate-step-badge">4</span>
                    <span>{{ t('affiliate.tips.line4') }}</span>
                  </li>
                </ol>
              </div>
            </div>

            <!-- Right Half: Rebate Postage Stamp + Code & Link -->
            <div class="flex flex-col justify-between gap-8 border-t border-[var(--ed-border)] p-6 sm:p-8 lg:border-t-0 lg:p-9" :class="{ 'lg:col-span-2': !showRechargeRebate }">
              <div v-if="showRechargeRebate" class="flex flex-col items-end text-right">
                <div class="affiliate-stamp">
                  <div class="affiliate-stamp-inner">
                    <p class="text-[10px] font-medium tracking-wider opacity-85">
                      {{ t('affiliate.stats.rebateRate') }}
                    </p>
                    <p class="editorial-serif editorial-tabular my-2 text-3xl font-bold leading-none">
                      {{ formattedRebateRate }}<span class="ml-0.5 text-base font-semibold">%</span>
                    </p>
                    <p class="truncate text-[10px] tracking-wide opacity-75">
                      {{ siteBrand }}
                    </p>
                  </div>
                </div>
                <p class="mt-2.5 max-w-[240px] text-[11px] leading-relaxed text-[var(--ed-text-muted)]">
                  {{ t('affiliate.stats.rebateRateHint') }}
                </p>
              </div>

              <div class="space-y-5">
                <div class="space-y-1.5">
                  <p class="text-xs font-medium text-[var(--ed-text-muted)]">{{ t('affiliate.yourCode') }}</p>
                  <div class="flex flex-col items-stretch gap-2 border-b border-[var(--ed-border-strong)] pb-2.5 sm:flex-row sm:items-center">
                    <code class="min-w-0 break-all font-mono text-sm font-semibold tracking-wider text-[var(--ed-text)] sm:flex-1 sm:truncate">{{ detail.aff_code }}</code>
                    <button
                      type="button"
                      class="inline-flex w-full items-center justify-center gap-1.5 rounded-full border border-[var(--ed-border-strong)] bg-[var(--ed-surface)] px-3.5 py-1.5 text-xs font-medium text-[var(--ed-text)] transition-colors hover:bg-[var(--ed-surface-subtle)] sm:w-auto sm:shrink-0"
                      @click="copyCode"
                    >
                      <Icon name="copy" size="xs" />
                      <span>{{ t('affiliate.copyCode') }}</span>
                    </button>
                  </div>
                </div>

                <div class="space-y-1.5">
                  <p class="text-xs font-medium text-[var(--ed-text-muted)]">{{ t('affiliate.inviteLink') }}</p>
                  <div class="flex flex-col items-stretch gap-2 border-b border-[var(--ed-border-strong)] pb-2.5 sm:flex-row sm:items-center">
                    <code class="min-w-0 break-all font-mono text-sm text-[var(--ed-text-secondary)] sm:flex-1 sm:truncate">{{ inviteLink }}</code>
                    <button
                      type="button"
                      class="inline-flex w-full items-center justify-center gap-1.5 rounded-full bg-[#18181b] px-4 py-1.5 text-xs font-medium text-white transition-colors hover:bg-[#27272a] dark:bg-white dark:text-[#18181b] dark:hover:bg-gray-200 sm:w-auto sm:shrink-0"
                      @click="copyInviteLink"
                    >
                      <Icon name="copy" size="xs" />
                      <span>{{ t('affiliate.copyLink') }}</span>
                    </button>
                  </div>
                </div>
              </div>
            </div>
          </div>
        </section>

        <!-- 4-Column Horizontal Stats & Transfer Strip -->
        <section v-if="showRechargeRebate || (detail.aff_quota ?? 0) !== 0 || (detail.aff_frozen_quota ?? 0) > 0" class="affiliate-stats-strip grid grid-cols-1 divide-y divide-dashed divide-[var(--ed-border-strong)] sm:grid-cols-2 lg:grid-cols-4 lg:divide-x lg:divide-y-0">
          <div class="px-2 py-5 sm:px-5">
            <p class="text-xs font-medium text-[var(--ed-text-muted)]">{{ t('affiliate.stats.invitedUsers') }}</p>
            <p class="editorial-serif editorial-tabular mt-3 text-3xl font-medium text-[var(--ed-text)]">
              {{ formatCount(detail.aff_count) }}
            </p>
          </div>
          <div class="px-2 py-5 sm:px-5">
            <p class="text-xs font-medium text-[var(--ed-text-muted)]">{{ t('affiliate.stats.availableQuota') }}</p>
            <p class="editorial-serif editorial-tabular mt-3 text-3xl font-medium text-[var(--ed-text)]">
              {{ formatCurrency(detail.aff_quota) }}
            </p>
            <p v-if="detail.aff_frozen_quota > 0" class="mt-1.5 text-xs text-amber-600 dark:text-amber-400">
              {{ t('affiliate.stats.frozenQuota') }}: {{ formatCurrency(detail.aff_frozen_quota) }}
            </p>
          </div>
          <div class="px-2 py-5 sm:px-5">
            <p class="text-xs font-medium text-[var(--ed-text-muted)]">{{ t('affiliate.stats.totalQuota') }}</p>
            <p class="editorial-serif editorial-tabular mt-3 text-3xl font-medium text-[var(--ed-text)]">
              {{ formatCurrency(detail.aff_history_quota) }}
            </p>
          </div>
          <div class="flex flex-col justify-between px-2 py-5 sm:px-5">
            <div>
              <h3 class="text-xs font-semibold text-[var(--ed-text)]">{{ t('affiliate.transfer.title') }}</h3>
              <p class="mt-1 text-[11px] leading-relaxed text-[var(--ed-text-muted)]">
                {{ t('affiliate.transfer.description') }}
              </p>
            </div>
            <button
              type="button"
              class="mt-3 inline-flex w-full items-center justify-center gap-1.5 rounded-full px-4 py-2 text-sm font-medium transition-colors"
              :class="
                detail.aff_quota > 0 && !transferring
                  ? 'bg-[#18181b] text-white hover:bg-[#27272a] dark:bg-white dark:text-[#18181b] dark:hover:bg-gray-200'
                  : 'cursor-not-allowed bg-gray-400/70 text-white dark:bg-dark-700 dark:text-dark-400'
              "
              :disabled="transferring || detail.aff_quota <= 0"
              @click="transferQuota"
            >
              <Icon v-if="transferring" name="refresh" size="sm" class="animate-spin" />
              <span>{{ transferring ? t('affiliate.transfer.transferring') : t('affiliate.transfer.button') }}</span>
            </button>
            <p v-if="detail.aff_quota <= 0" class="mt-2 text-[11px]" :class="detail.aff_quota < 0 ? 'text-amber-600 dark:text-amber-400' : 'text-[var(--ed-text-muted)]'">
              {{ detail.aff_quota < 0 ? t('affiliate.transfer.debt', { amount: formatCurrency(-detail.aff_quota) }) : t('affiliate.transfer.empty') }}
            </p>
          </div>
        </section>

        <!-- Invited Users Card -->
        <section class="card rounded-2xl p-6">
          <div class="flex items-center justify-between gap-3">
            <h3 class="text-[15px] font-semibold tracking-tight text-[var(--ed-text)]">
              {{ t('affiliate.invitees.title') }}
            </h3>
            <span v-if="detail.invitees.length > 0" class="editorial-pill rounded-full px-2.5 py-0.5 text-xs">
              {{ detail.invitees.length }}
            </span>
          </div>
          <div v-if="detail.invitees.length === 0" class="mt-4 rounded-xl border border-dashed border-[var(--ed-border-strong)] p-8 text-center text-sm text-[var(--ed-text-muted)]">
            {{ t('affiliate.invitees.empty') }}
          </div>
          <div v-else class="mt-4 overflow-x-auto">
            <table class="w-full min-w-[560px] text-left text-sm">
              <thead>
                <tr class="border-b border-[var(--ed-border)] text-xs text-[var(--ed-text-muted)]">
                  <th class="px-3 py-2.5 font-medium">{{ t('affiliate.invitees.columns.email') }}</th>
                  <th class="px-3 py-2.5 font-medium">{{ t('affiliate.invitees.columns.username') }}</th>
                  <th v-if="showRechargeRebate" class="px-3 py-2.5 text-right font-medium">{{ t('affiliate.invitees.columns.rebate') }}</th>
                  <th class="px-3 py-2.5 font-medium">{{ t('affiliate.invitees.columns.joinedAt') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr
                  v-for="item in detail.invitees"
                  :key="item.user_id"
                  class="border-b border-[var(--ed-border)] last:border-b-0"
                >
                  <td class="px-3 py-3.5 text-[var(--ed-text)]">{{ item.email || '-' }}</td>
                  <td class="px-3 py-3.5 text-[var(--ed-text-secondary)]">{{ item.username || '-' }}</td>
                  <td v-if="showRechargeRebate" class="editorial-tabular px-3 py-3.5 text-right font-semibold text-emerald-600 dark:text-emerald-400">{{ formatCurrency(item.total_rebate) }}</td>
                  <td class="editorial-tabular px-3 py-3.5 text-[var(--ed-text-secondary)]">{{ formatDateTime(item.created_at) || '-' }}</td>
                </tr>
              </tbody>
            </table>
          </div>
        </section>

        <section v-if="showAgentPanel" class="card space-y-5 rounded-2xl p-6">
          <div class="flex flex-wrap items-end justify-between gap-3">
            <div>
              <h3 class="text-base font-semibold text-[var(--ed-text)]">{{ t('agentReseller.title') }}</h3>
              <p class="mt-1 text-sm text-[var(--ed-text-secondary)]">{{ t('agentReseller.description') }}</p>
            </div>
            <div class="flex flex-wrap gap-4 text-sm">
              <span>{{ t('agentReseller.total') }} <b>{{ formatCurrency(agentTotals.commission) }}</b></span>
              <span>{{ t('agentReseller.pending') }} <b>{{ formatCurrency(agentTotals.pending) }}</b></span>
              <span>{{ t('agentReseller.settled') }} <b>{{ formatCurrency(agentTotals.settled) }}</b></span>
            </div>
          </div>
          <div class="overflow-x-auto rounded-xl border border-[var(--ed-border)]">
            <table class="min-w-[690px] w-full text-sm">
              <thead><tr class="bg-[var(--ed-surface-subtle)] text-left text-xs text-[var(--ed-text-muted)]"><th class="p-3">{{ t('agentReseller.group') }}</th><th class="p-3">{{ t('agentReseller.purchase') }}</th><th class="p-3">{{ t('agentReseller.sell') }}</th><th class="p-3">{{ t('agentReseller.customerCharge') }}</th><th class="p-3">{{ t('agentReseller.profit') }}</th><th class="p-3"></th></tr></thead>
              <tbody>
                <tr v-for="rate in agentRates" :key="rate.group_id" class="border-t border-[var(--ed-border)]">
                  <td class="p-3">{{ rate.group_name }}</td><td class="p-3">{{ rate.purchase_multiplier }}</td>
                  <td class="p-3"><input v-model.number="sellDrafts[rate.group_id]" class="input w-32" type="number" min="0" max="100" step="0.000001" /></td>
                  <td class="p-3">{{ Number(sellDrafts[rate.group_id] ?? rate.sell_multiplier) }} × B</td>
                  <td class="p-3 text-emerald-600">{{ Number((Number(sellDrafts[rate.group_id] ?? rate.sell_multiplier) - rate.purchase_multiplier).toFixed(6)) }} × B</td>
                  <td class="p-3"><button class="btn btn-secondary btn-sm" :disabled="savingAgent || !rate.enabled || !agentEditingEnabled" @click="saveAgentRate(rate.group_id)">{{ savingAgent ? t('common.saving') : t('common.save') }}</button></td>
                </tr>
                <tr v-if="agentRates.length === 0"><td colspan="6" class="p-6 text-center text-[var(--ed-text-muted)]">{{ t('agentReseller.noGroups') }}</td></tr>
              </tbody>
            </table>
          </div>
          <p class="text-xs text-[var(--ed-text-muted)]">{{ t('agentReseller.formula') }}</p>
          <div class="overflow-x-auto rounded-xl border border-[var(--ed-border)]">
            <table class="min-w-[720px] w-full text-sm">
              <thead><tr class="bg-[var(--ed-surface-subtle)] text-left text-xs text-[var(--ed-text-muted)]"><th class="p-3">{{ t('agentReseller.time') }}</th><th class="p-3">{{ t('agentReseller.customer') }}</th><th class="p-3">{{ t('agentReseller.group') }}</th><th class="p-3">{{ t('agentReseller.customerCharge') }}</th><th class="p-3">{{ t('agentReseller.profit') }}</th><th class="p-3">{{ t('agentReseller.status') }}</th></tr></thead>
              <tbody>
                <tr v-for="entry in agentLedger" :key="entry.id" class="border-t border-[var(--ed-border)]">
                  <td class="whitespace-nowrap p-3">{{ formatDateTime(entry.created_at) }}</td><td class="p-3">{{ entry.user_email || `#${entry.user_id}` }}</td><td class="p-3">{{ entry.group_name }}</td><td class="p-3">{{ formatCurrency(entry.actual_cost) }}</td>
                  <td class="p-3" :class="entry.commission_amount < 0 ? 'text-red-600' : 'text-emerald-600'">{{ formatCurrency(entry.commission_amount) }}</td>
                  <td class="p-3">{{ entry.kind === 'refund' ? t('agentReseller.reversal') : entry.settlement_status === 'settled' ? t('agentReseller.settled') : t('agentReseller.pending') }}</td>
                </tr>
                <tr v-if="agentLedger.length === 0"><td colspan="6" class="p-6 text-center text-[var(--ed-text-muted)]">{{ t('agentReseller.noLedger') }}</td></tr>
              </tbody>
            </table>
          </div>
          <button class="btn btn-secondary" :disabled="savingAgent || !agentLedger.length" @click="loadMoreLedger">{{ t('agentReseller.loadMore') }}</button>
        </section>
      </template>
    </div>
  </AppLayout>
</template>

<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import AppLayout from '@/components/layout/AppLayout.vue'
import Icon from '@/components/icons/Icon.vue'
import userAPI from '@/api/user'
import type { UserAffiliateDetail } from '@/types'
import { useAppStore } from '@/stores/app'
import { useAuthStore } from '@/stores/auth'
import { useClipboard } from '@/composables/useClipboard'
import { formatCurrency, formatDateTime } from '@/utils/format'
import { extractApiErrorMessage } from '@/utils/apiError'
import type { AgentGroupRate, AgentUsageSettlement } from '@/api/user'

const { t } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { copyToClipboard } = useClipboard()

const loading = ref(true)
const transferring = ref(false)
const detail = ref<UserAffiliateDetail | null>(null)
const siteBrand = computed(() => appStore.siteName || 'Sub2API')
const showRechargeRebate = computed(() => appStore.cachedPublicSettings?.affiliate_enabled !== false)
const showAgentPanel = computed(() => detail.value?.is_agent === true)
const agentEditingEnabled = computed(() => appStore.cachedPublicSettings?.agent_reseller_enabled === true)
const agentRates = ref<AgentGroupRate[]>([])
const agentLedger = ref<AgentUsageSettlement[]>([])
const agentTotals = ref({ commission: 0, pending: 0, settled: 0 })
const sellDrafts = reactive<Record<number, number>>({})
const savingAgent = ref(false)

const inviteLink = computed(() => {
  if (!detail.value) return ''
  if (typeof window === 'undefined') return `/register?aff=${encodeURIComponent(detail.value.aff_code)}`
  return `${window.location.origin}/register?aff=${encodeURIComponent(detail.value.aff_code)}`
})

// Rebate rate is a percentage in the range [0, 100]; backend already clamps it.
// We trim trailing zeros (e.g. 20.00 → "20", 12.50 → "12.5") for a cleaner UI.
const formattedRebateRate = computed(() => {
  const v = detail.value?.effective_rebate_rate_percent ?? 0
  const rounded = Math.round(v * 100) / 100
  return Number.isInteger(rounded) ? String(rounded) : rounded.toString()
})

function formatCount(value: number): string {
  return value.toLocaleString()
}

async function loadAffiliateDetail(silent = false): Promise<void> {
  if (!silent) {
    loading.value = true
  }
  try {
    detail.value = await userAPI.getAffiliateDetail()
    if (detail.value.is_agent) await loadAgentData()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.loadFailed')))
  } finally {
    if (!silent) {
      loading.value = false
    }
  }
}

async function loadAgentData(): Promise<void> {
  try {
    const [rates, ledger, totals] = await Promise.all([
      userAPI.getMyAgentGroupRates(),
      userAPI.getMyAgentSettlements(),
      userAPI.getMyAgentTotals(),
    ])
    agentRates.value = rates
    agentLedger.value = ledger
    agentTotals.value = totals
    for (const rate of rates) sellDrafts[rate.group_id] = rate.sell_multiplier
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('agentReseller.loadFailed')))
  }
}

async function loadMoreLedger(): Promise<void> {
  const last = agentLedger.value.at(-1)
  if (!last || savingAgent.value) return
  savingAgent.value = true
  try {
    agentLedger.value.push(...await userAPI.getMyAgentSettlements(100, last.id))
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('agentReseller.loadFailed')))
  } finally {
    savingAgent.value = false
  }
}

async function saveAgentRate(groupId: number): Promise<void> {
  if (savingAgent.value) return
  savingAgent.value = true
  try {
    await userAPI.updateMyAgentSellMultiplier(groupId, Number(sellDrafts[groupId]))
    appStore.showSuccess(t('agentReseller.saved'))
    await loadAgentData()
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('agentReseller.saveFailed')))
  } finally {
    savingAgent.value = false
  }
}

async function copyCode(): Promise<void> {
  if (!detail.value?.aff_code) return
  await copyToClipboard(detail.value.aff_code, t('affiliate.codeCopied'))
}

async function copyInviteLink(): Promise<void> {
  if (!inviteLink.value) return
  await copyToClipboard(inviteLink.value, t('affiliate.linkCopied'))
}

async function transferQuota(): Promise<void> {
  if (!detail.value || detail.value.aff_quota <= 0 || transferring.value) return
  transferring.value = true
  try {
    const resp = await userAPI.transferAffiliateQuota()
    appStore.showSuccess(t('affiliate.transfer.success', { amount: formatCurrency(resp.transferred_quota) }))
    await Promise.all([
      loadAffiliateDetail(true),
      authStore.refreshUser().catch(() => undefined),
    ])
  } catch (error) {
    appStore.showError(extractApiErrorMessage(error, t('affiliate.transferFailed')))
  } finally {
    transferring.value = false
  }
}

onMounted(() => {
  void loadAffiliateDetail()
})
</script>

<style scoped>
.affiliate-postcard {
  background: var(--ed-surface);
  border: 1.5px solid #1f2937;
  box-shadow: var(--ed-card-shadow);
}
.affiliate-airmail-bar {
  background: repeating-linear-gradient(
    -55deg,
    #c96442 0 12px,
    transparent 12px 22px,
    #5f7d6e 22px 34px,
    transparent 34px 44px
  );
  border-bottom: 1px solid var(--ed-border);
}
.affiliate-step-badge {
  display: inline-flex;
  height: 1.25rem;
  width: 1.25rem;
  flex-shrink: 0;
  align-items: center;
  justify-content: center;
  border-radius: 9999px;
  border: 1px solid var(--ed-border-strong);
  font-size: 0.6875rem;
  font-weight: 600;
  color: var(--ed-text-secondary);
  margin-top: 0.1rem;
}
.affiliate-stamp {
  padding: 5px;
  background: #fdf9f4;
  border: 2px dashed #c96442;
  border-radius: 6px;
  transform: rotate(2deg);
  box-shadow: 0 4px 12px rgba(201, 100, 66, 0.12);
  color: #b4532a;
}
.affiliate-stamp-inner {
  min-width: 112px;
  padding: 10px 14px;
  border: 1px solid rgba(201, 100, 66, 0.45);
  border-radius: 3px;
  text-align: center;
}
.affiliate-stats-strip {
  border-top: 1px solid var(--ed-border-strong);
  border-bottom: 1px solid var(--ed-border-strong);
}
</style>

<style>
html.dark .affiliate-postcard {
  border-color: rgba(255, 255, 255, 0.22);
}
html.dark .affiliate-stamp {
  background: rgba(201, 100, 66, 0.12);
  border-color: rgba(224, 128, 92, 0.7);
  color: #f4a27e;
}
</style>
