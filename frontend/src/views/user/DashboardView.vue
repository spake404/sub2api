<template>
  <AppLayout>
    <WebChatEntry ref="chatEntry" dashboard />
    <p v-if="appStore.cachedPublicSettings?.billing_settlement_currency === 'CNY'" class="text-sm text-gray-500">{{ t('usage.historyCurrencyUnknown') }}</p>
    <EditorialWorkbench
      :builtin-chat="chatEntry?.enabled" :cost-prefix="historicalAmountPrefix(appStore.cachedPublicSettings?.billing_settlement_currency)"
      v-model:start-date="startDate" v-model:end-date="endDate" v-model:granularity="granularity"
      :wallet-symbol="settlementSymbol(appStore.cachedPublicSettings?.billing_settlement_currency)"
      :stats="stats" :user="user" :balance="user?.balance || 0" :is-simple="authStore.isSimpleMode"
      :platform-quotas="platformQuotas" :trend-data="trendData" :model-stats="modelStats" :recent-usage="recentUsage"
      :loading="loading" :loading-charts="loadingCharts" :loading-usage="loadingUsage"
      @date-range-change="loadCharts" @granularity-change="loadCharts" @refresh="refreshAll"
    />
    <MyGifts />
    <MCMarketWallet :key="user.id" v-if="user" />
  </AppLayout>
</template>

<script setup lang="ts">
import { ref, computed, onMounted } from 'vue'; import { useAuthStore } from '@/stores/auth'; import { usageAPI, type UserWorkbenchStats } from '@/api/usage'
import WebChatEntry from '@/components/keys/WebChatEntry.vue'
import MyGifts from '@/components/gifts/MyGifts.vue'
import MCMarketWallet from '@/components/mc-market/MCMarketWallet.vue'
import AppLayout from '@/components/layout/AppLayout.vue'
import EditorialWorkbench from '@/components/user/dashboard/EditorialWorkbench.vue'
import type { UsageLog, TrendDataPoint, ModelStat, PlatformQuotaItem } from '@/types'
import { getMyPlatformQuotas } from '@/api/user'
import { formatDateLocalInput } from '@/utils/format'

import { historicalAmountPrefix, settlementSymbol } from '@/utils/settlementCurrency'
import { useAppStore } from '@/stores/app'
import { useI18n } from 'vue-i18n'

const { t } = useI18n()
const appStore = useAppStore()
const chatEntry = ref<InstanceType<typeof WebChatEntry>>()
const authStore = useAuthStore(); const user = computed(() => authStore.user)
const stats = ref<UserWorkbenchStats | null>(null); const loading = ref(false); const loadingUsage = ref(false); const loadingCharts = ref(false)
const trendData = ref<TrendDataPoint[]>([]); const modelStats = ref<ModelStat[]>([]); const recentUsage = ref<UsageLog[]>([])
const platformQuotas = ref<PlatformQuotaItem[] | null>(null)

const startDate = ref(formatDateLocalInput(new Date(Date.now() - 6 * 86400000))); const endDate = ref(formatDateLocalInput(new Date())); const granularity = ref<'hour' | 'day'>('day')

const loadStats = async () => {
  loading.value = true
  try {
    stats.value = await usageAPI.getWorkbenchStats()
  } catch (error) {
    console.error('Failed to load dashboard stats:', error)
  } finally {
    loading.value = false
  }
}
const loadCharts = async () => { loadingCharts.value = true; try { const res = await Promise.all([usageAPI.getDashboardTrend({ start_date: startDate.value, end_date: endDate.value, granularity: granularity.value }), usageAPI.getDashboardModels({ start_date: startDate.value, end_date: endDate.value })]); trendData.value = res[0].trend || []; modelStats.value = res[1].models || [] } catch (error) { console.error('Failed to load charts:', error) } finally { loadingCharts.value = false } }
const loadRecent = async () => { loadingUsage.value = true; try { const res = await usageAPI.getByDateRange(startDate.value, endDate.value); recentUsage.value = res.items.slice(0, 5) } catch (error) { console.error('Failed to load recent usage:', error) } finally { loadingUsage.value = false } }
const loadPlatformQuotas = async () => { try { const data = await getMyPlatformQuotas(); platformQuotas.value = data.platform_quotas ?? [] } catch (error) { console.warn('Failed to load platform quotas:', error); platformQuotas.value = [] } }
const refreshAll = () => {
  void authStore.refreshUser().catch(error => console.error('Failed to refresh dashboard user:', error))
  loadStats()
  loadCharts()
  loadRecent()
  loadPlatformQuotas()
}

onMounted(() => { refreshAll() })
</script>
