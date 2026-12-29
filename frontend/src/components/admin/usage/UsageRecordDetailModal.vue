<template>
  <BaseDialog
    :show="show && !!row"
    :title="row ? `${t('usage.recordDetailTitle')} · #${row.id}` : t('usage.recordDetailTitle')"
    width="wide"
    close-on-click-outside
    @close="$emit('close')"
  >
    <div v-if="row" class="space-y-4 text-xs" data-testid="usage-record-detail-modal">
      <!-- 1. 请求耗时分段与性能 -->
      <section class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-800/60">
        <h4 class="mb-2.5 text-xs font-semibold text-gray-500 dark:text-gray-400">
          {{ t('usage.recordDetailTimingSection') }}
        </h4>
        <div
          class="flex h-2 w-full overflow-hidden rounded-full bg-gray-200/80 dark:bg-dark-700"
          data-testid="detail-latency-segments"
        >
          <span
            v-if="segments.uploadPct > 0"
            class="h-full bg-amber-500"
            :style="{ width: `${segments.uploadPct.toFixed(1)}%` }"
          ></span>
          <span
            v-if="segments.queuePct > 0"
            class="h-full bg-violet-500"
            :style="{ width: `${segments.queuePct.toFixed(1)}%` }"
          ></span>
          <span
            v-if="segments.execPct > 0"
            class="h-full bg-emerald-500"
            :style="{ width: `${segments.execPct.toFixed(1)}%` }"
          ></span>
        </div>
        <div class="mt-2 flex flex-wrap gap-x-4 gap-y-1 text-[11.5px] text-gray-600 tabular-nums dark:text-gray-300">
          <span class="inline-flex items-center gap-1.5">
            <span class="h-2 w-2 rounded-full bg-amber-500"></span>
            {{ t('usage.latencyUpload') }} {{ uploadText }}
          </span>
          <span class="inline-flex items-center gap-1.5">
            <span class="h-2 w-2 rounded-full bg-violet-500"></span>
            {{ t('usage.latencyQueue') }} {{ queueText }}
          </span>
          <span class="inline-flex items-center gap-1.5">
            <span class="h-2 w-2 rounded-full bg-emerald-500"></span>
            {{ t('usage.recordDetailExecSegment') }} {{ execText }}
          </span>
        </div>

        <div class="mt-3 grid grid-cols-1 gap-x-6 gap-y-2 sm:grid-cols-2">
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.requestBodySize') }}</span>
            <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ bodySizeText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.latencyUpload') }}</span>
            <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ uploadText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.latencyQueue') }}</span>
            <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ queueText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.latencyRequestFirstToken') }}</span>
            <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ requestFirstTokenText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.latencyAccountFirstToken') }}</span>
            <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ accountFirstTokenText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.latencyDurationShort') }}</span>
            <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ totalDurationText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.latencyTps') }}</span>
            <span class="font-medium tabular-nums text-emerald-600 dark:text-emerald-400">{{ tpsText }}</span>
          </div>
          <div v-if="showCacheRate" class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.latencyCacheRate') }}</span>
            <span class="font-medium tabular-nums text-emerald-600 dark:text-emerald-400">{{ cacheRateText }}</span>
          </div>
        </div>
      </section>

      <!-- 2. Token 与计费汇总 -->
      <section class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-800/60">
        <h4 class="mb-2.5 text-xs font-semibold text-gray-500 dark:text-gray-400">
          {{ t('usage.recordDetailBillingSection') }}
        </h4>
        <div class="grid grid-cols-1 gap-x-6 gap-y-2 sm:grid-cols-2">
          <template v-if="isImageUsage(row)">
            <div class="flex items-baseline justify-between gap-3">
              <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageCount') }}</span>
              <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ row.image_count }}{{ t('usage.imageUnit') }}</span>
            </div>
            <div class="flex items-baseline justify-between gap-3">
              <span class="text-gray-500 dark:text-gray-400">{{ t('usage.imageBillingSize') }}</span>
              <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">{{ formatImageBillingSize(row, t) }}</span>
            </div>
          </template>
          <template v-else>
            <div class="flex items-baseline justify-between gap-3">
              <span class="text-gray-500 dark:text-gray-400">{{ t('admin.usage.inputTokens') }} / {{ t('admin.usage.outputTokens') }}</span>
              <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">
                {{ (row.input_tokens || 0).toLocaleString() }} / {{ (row.output_tokens || 0).toLocaleString() }}
              </span>
            </div>
            <div class="flex items-baseline justify-between gap-3">
              <span class="text-gray-500 dark:text-gray-400">{{ t('usage.cacheReadTokensLabel') }} / {{ t('usage.cacheCreationTokensLabel') }}</span>
              <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">
                {{ formatCacheTokens(row.cache_read_tokens || 0) }} / {{ formatCacheTokens(row.cache_creation_tokens || 0) }}
              </span>
            </div>
          </template>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.serviceTier') }}</span>
            <span class="font-medium text-gray-900 dark:text-gray-100">{{ getUsageServiceTierLabel(row.service_tier, t) }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.rate') }}</span>
            <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">
              {{ formatMultiplier(customerSnapshot?.multiplier ?? row.rate_multiplier ?? 1) }}x
            </span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.original') }}</span>
            <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">
              {{ customerCostsUnavailable ? '—' : `$${(customerSnapshot?.total_cost ?? row.total_cost ?? 0).toFixed(6)}` }}
            </span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="text-gray-500 dark:text-gray-400">{{ t('usage.userBilled') }}</span>
            <span class="font-semibold tabular-nums text-green-600 dark:text-green-400">
              ${{ (row.actual_cost ?? 0).toFixed(6) }}
            </span>
          </div>
          <template v-if="showAccountBilling && row.account_rate_multiplier != null">
            <div class="flex items-baseline justify-between gap-3" data-testid="detail-account-multiplier">
              <span class="text-gray-500 dark:text-gray-400">{{ t('usage.accountMultiplier') }}</span>
              <span class="font-medium tabular-nums text-gray-900 dark:text-gray-100">
                {{ formatMultiplier(row.account_rate_multiplier) }}x
              </span>
            </div>
            <div class="flex items-baseline justify-between gap-3" data-testid="detail-account-billed">
              <span class="text-gray-500 dark:text-gray-400">{{ t('usage.accountBilled') }}</span>
              <span class="font-semibold tabular-nums text-orange-500 dark:text-orange-400">
                ${{ accountBilledValue.toFixed(6) }}
              </span>
            </div>
          </template>
        </div>
      </section>

      <!-- 3. 请求元数据（严格区分个人与管理员权限） -->
      <section class="rounded-xl border border-gray-200/80 bg-gray-50/70 p-3.5 dark:border-dark-700 dark:bg-dark-800/60">
        <h4 class="mb-2.5 text-xs font-semibold text-gray-500 dark:text-gray-400">
          {{ t('usage.recordDetailMetaSection') }}
        </h4>
        <div class="grid grid-cols-1 gap-x-6 gap-y-2 sm:grid-cols-2">
          <div v-if="isAdmin" class="flex items-baseline justify-between gap-3" data-testid="detail-admin-user">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('admin.usage.user') }}</span>
            <span class="break-all text-right font-medium text-gray-900 dark:text-gray-100">
              {{ row.user?.email || '-' }} <span class="text-gray-400">#{{ row.user_id }}</span>
            </span>
          </div>
          <div v-if="isAdmin" class="flex items-baseline justify-between gap-3" data-testid="detail-admin-account">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('admin.usage.account') }}</span>
            <span class="break-all text-right font-mono font-medium text-gray-900 dark:text-gray-100">
              {{ row.account?.name || '-' }}
            </span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.apiKeyFilter') }}</span>
            <span class="break-all text-right font-medium text-gray-900 dark:text-gray-100">{{ row.api_key?.name || '-' }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.model') }}</span>
            <span class="break-all text-right font-medium text-gray-900 dark:text-gray-100">{{ row.model || '-' }}</span>
          </div>
          <div v-if="isAdmin && row.upstream_model" class="flex items-baseline justify-between gap-3" data-testid="detail-admin-upstream-model">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.sentUpstreamModel') }}</span>
            <span class="break-all text-right font-mono text-gray-900 dark:text-gray-100">{{ row.upstream_model }}</span>
          </div>
          <div
            v-if="isAdmin && row.upstream_response_model"
            class="flex items-baseline justify-between gap-3"
            data-testid="detail-admin-upstream-response-model"
          >
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.upstreamResponseModel') }}</span>
            <span class="break-all text-right font-mono text-gray-900 dark:text-gray-100">{{ row.upstream_response_model }}</span>
          </div>
          <div
            v-else-if="!isAdmin && userVisibleResponseModelText"
            class="flex items-baseline justify-between gap-3"
          >
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.upstreamResponseModel') }}</span>
            <span class="break-all text-right font-mono text-gray-900 dark:text-gray-100">{{ userVisibleResponseModelText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.reasoningEffort') }}</span>
            <span class="text-right font-medium text-gray-900 dark:text-gray-100">{{ reasoningEffortText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.inboundEndpoint') }}</span>
            <span class="break-all text-right font-mono text-gray-900 dark:text-gray-100">{{ row.inbound_endpoint?.trim() || '-' }}</span>
          </div>
          <div v-if="showUpstreamEndpoint" class="flex items-baseline justify-between gap-3" data-testid="detail-admin-upstream-endpoint">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.upstreamEndpoint') }}</span>
            <span class="break-all text-right font-mono text-gray-900 dark:text-gray-100">{{ row.upstream_endpoint?.trim() || '-' }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('admin.usage.group') }}</span>
            <span class="text-right font-medium text-gray-900 dark:text-gray-100">{{ row.group?.name || '-' }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.type') }}</span>
            <span class="text-right font-medium text-gray-900 dark:text-gray-100">{{ requestTypeText }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('admin.usage.billingMode') }}</span>
            <span class="text-right font-medium text-gray-900 dark:text-gray-100">
              {{ getBillingModeLabel(getDisplayBillingMode(row), t) }}
            </span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('admin.usage.ipAddress') }}</span>
            <span class="break-all text-right font-mono text-gray-900 dark:text-gray-100">{{ row.ip_address || '-' }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.time') }}</span>
            <span class="text-right tabular-nums text-gray-900 dark:text-gray-100">{{ formatDateTime(row.created_at) || '-' }}</span>
          </div>
          <div class="flex items-baseline justify-between gap-3">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('admin.usage.requestId') }}</span>
            <div class="flex min-w-0 items-center justify-end gap-1">
              <span class="break-all text-right font-mono text-gray-900 dark:text-gray-100">{{ row.request_id || '-' }}</span>
              <button
                v-if="row.request_id"
                type="button"
                class="shrink-0 rounded p-0.5 text-gray-400 hover:bg-gray-200/70 hover:text-gray-700 dark:hover:bg-dark-700 dark:hover:text-gray-200"
                :title="t('keys.copyToClipboard')"
                @click="$emit('copyRequestId', row.request_id)"
              >
                <Icon name="copy" size="xs" />
              </button>
            </div>
          </div>
          <div
            v-if="isAdmin && row.upstream_request_id"
            class="flex items-baseline justify-between gap-3"
            data-testid="detail-admin-upstream-request-id"
          >
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('admin.usage.upstreamRequestId') }}</span>
            <div class="flex min-w-0 items-center justify-end gap-1">
              <span class="break-all text-right font-mono text-gray-900 dark:text-gray-100">{{ row.upstream_request_id }}</span>
              <button
                type="button"
                class="shrink-0 rounded p-0.5 text-gray-400 hover:bg-gray-200/70 hover:text-gray-700 dark:hover:bg-dark-700 dark:hover:text-gray-200"
                :title="t('keys.copyToClipboard')"
                @click="$emit('copyUpstreamRequestId', row.upstream_request_id)"
              >
                <Icon name="copy" size="xs" />
              </button>
            </div>
          </div>
          <div class="flex items-baseline justify-between gap-3 sm:col-span-2">
            <span class="shrink-0 text-gray-500 dark:text-gray-400">{{ t('usage.userAgent') }}</span>
            <span class="break-all text-right font-mono text-gray-700 dark:text-gray-300">{{ row.user_agent || '-' }}</span>
          </div>
        </div>
      </section>
    </div>
  </BaseDialog>
</template>

<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import BaseDialog from '@/components/common/BaseDialog.vue'
import Icon from '@/components/icons/Icon.vue'
import { formatBytes, formatDateTime, formatReasoningEffort, reasoningEffortValuesEqual } from '@/utils/format'
import { formatCacheTokens, formatMultiplier } from '@/utils/formatters'
import { getUsageServiceTierLabel } from '@/utils/usageServiceTier'
import { resolveUsageRequestType } from '@/utils/usageRequestType'
import { formatUsageCacheRate } from '@/utils/usageCacheRate'
import { usageOutputTps } from '@/utils/usageTps'
import { getBillingModeLabel, getDisplayBillingMode, isImageUsage } from '@/utils/billingMode'
import { formatImageBillingSize } from '@/utils/imageUsage'
import { customerCostSnapshot, customerCostsUnknown } from '@/utils/customerCostDetails'
import type { AdminUsageLog } from '@/types'

const props = withDefaults(defineProps<{
  show: boolean
  row: AdminUsageLog | null
  showAccountBilling?: boolean
  showUpstreamEndpoint?: boolean
  showCacheRate?: boolean
  isAdmin?: boolean
  userVisibleResponseModelText?: string
}>(), {
  showAccountBilling: false,
  showUpstreamEndpoint: false,
  showCacheRate: false,
  isAdmin: false,
  userVisibleResponseModelText: '',
})

defineEmits<{
  close: []
  copyRequestId: [value: string]
  copyUpstreamRequestId: [value: string]
}>()

const { t } = useI18n()

const formatDuration = (ms: number | null | undefined): string => {
  if (ms == null || !Number.isFinite(ms)) return '-'
  if (ms < 1000) return `${Math.round(ms)}ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)}s`
  const totalSec = Math.round(ms / 1000)
  if (totalSec < 3600) return `${Math.floor(totalSec / 60)}m ${totalSec % 60}s`
  return `${Math.floor(totalSec / 3600)}h ${Math.floor((totalSec % 3600) / 60)}m`
}

const requestFirstTokenMs = computed(() => {
  const r = props.row
  if (!r) return null
  return r.queue_timing?.status === 'measured' ? r.queue_timing.server_first_token_ms : r.first_token_ms
})

const accountFirstTokenMs = computed(() => {
  const r = props.row
  if (!r || r.queue_timing?.status !== 'measured') return null
  return r.queue_timing.forward_first_token_ms
})

const totalDurationMs = computed(() => {
  const r = props.row
  if (!r) return null
  return r.queue_timing?.status === 'measured' ? r.queue_timing.server_duration_ms : r.duration_ms
})

const uploadMs = computed(() => props.row?.queue_timing?.request_body_read_ms ?? null)
const queueMs = computed(() => {
  const q = props.row?.queue_wait_ms
  return q != null && q > 0 ? q : null
})

const segments = computed(() => {
  const total = totalDurationMs.value
  if (total == null || total <= 0) return { uploadPct: 0, queuePct: 0, execPct: 0 }
  const up = Math.max(uploadMs.value ?? 0, 0)
  const q = Math.max(queueMs.value ?? 0, 0)
  let uploadPct = up > 0 ? Math.max((up / total) * 100, 4) : 0
  let queuePct = q > 0 ? Math.max((q / total) * 100, 5) : 0
  if (uploadPct + queuePct > 85) {
    const scale = 85 / (uploadPct + queuePct)
    uploadPct *= scale
    queuePct *= scale
  }
  const execPct = Math.max(100 - uploadPct - queuePct, 0)
  return { uploadPct, queuePct, execPct }
})

const bodySizeText = computed(() => {
  const bytes = props.row?.queue_timing?.request_body_bytes
  return bytes == null ? '-' : formatBytes(bytes)
})

const uploadText = computed(() => {
  const ms = uploadMs.value
  if (ms == null) return '-'
  if (ms > 0 && ms < 1) return '<1ms'
  return formatDuration(ms)
})

const queueText = computed(() => (queueMs.value == null ? '-' : formatDuration(queueMs.value)))
const execText = computed(() => {
  const total = totalDurationMs.value
  if (total == null || total <= 0) return '-'
  const rest = Math.max(total - Math.max(uploadMs.value ?? 0, 0) - Math.max(queueMs.value ?? 0, 0), 0)
  return formatDuration(rest)
})
const requestFirstTokenText = computed(() => formatDuration(requestFirstTokenMs.value))
const accountFirstTokenText = computed(() => formatDuration(accountFirstTokenMs.value))
const totalDurationText = computed(() => formatDuration(totalDurationMs.value))
const tpsText = computed(() => {
  const tps = usageOutputTps(props.row)
  if (tps == null) return '-'
  return `${tps >= 100 ? Math.round(tps) : tps.toFixed(1)} tok/s`
})
const cacheRateText = computed(() => formatUsageCacheRate(props.row) ?? '-')

const customerSnapshot = computed(() => customerCostSnapshot(props.row))
const customerCostsUnavailable = computed(() => customerCostsUnknown(props.row))

const accountBilledValue = computed(() => {
  const r = props.row
  if (!r) return 0
  const base = r.account_stats_cost != null ? r.account_stats_cost : (r.total_cost ?? 0)
  const val = base * (r.account_rate_multiplier ?? 1)
  return Number.isNaN(val) ? 0 : val
})

const reasoningEffortText = computed(() => {
  const r = props.row
  if (!r) return '-'
  const req = formatReasoningEffort(r.reasoning_effort)
  if (props.isAdmin && r.upstream_reasoning_effort?.trim() && !reasoningEffortValuesEqual(r.reasoning_effort?.trim() || '', r.upstream_reasoning_effort.trim())) {
    return `${req} → ${formatReasoningEffort(r.upstream_reasoning_effort)}`
  }
  return req
})

const requestTypeText = computed(() => {
  const r = props.row
  if (!r) return '-'
  const rt = resolveUsageRequestType(r)
  let base = t('usage.unknown')
  if (rt === 'cyber') base = t('usage.cyber')
  else if (rt === 'live') base = t('usage.live')
  else if (rt === 'ws_v2') base = t('usage.ws')
  else if (rt === 'stream') base = t('usage.stream')
  else if (rt === 'sync') base = t('usage.sync')
  return r.native_compaction_v2 ? `${base} · ${t('usage.nativeCompactionV2')}` : base
})
</script>
