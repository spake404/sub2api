<template>
  <div class="usage-table-shell" :class="[flat ? 'usage-table-flat' : 'md:card md:overflow-hidden', isMobile ? 'usage-table-mobile' : 'usage-table-desktop']">
    <div
      v-if="showIpGeoToolbar"
      class="hidden items-center justify-end gap-2 border-b border-gray-200 px-4 py-2 dark:border-dark-700 md:flex"
    >
      <span v-if="pendingIpCount > 0" class="text-xs text-gray-500 dark:text-gray-400">
        {{ t('usage.ipGeo.pending', { count: pendingIpCount }) }}
      </span>
      <button
        type="button"
        class="inline-flex items-center gap-1 rounded px-2 py-1 text-xs font-medium text-primary-600 transition-colors hover:bg-primary-50 disabled:cursor-not-allowed disabled:opacity-50 dark:text-primary-400 dark:hover:bg-primary-900/30"
        :disabled="ipGeoBatchLoading || pendingIpCount === 0"
        @click="handleBatchFetchIpGeo"
      >
        {{ ipGeoBatchLoading ? t('usage.ipGeo.batchFetching') : t('usage.ipGeo.batchFetch') }}
      </button>
    </div>
    <div class="overflow-x-auto">
      <DataTable
        :columns="columns"
        :data="data"
        :loading="loading"
        :server-side-sort="serverSideSort"
        :default-sort-key="defaultSortKey"
        :default-sort-order="defaultSortOrder"
        :sticky-first-column="false"
        @sort="(key, order) => $emit('sort', key, order)"
      >
        <template #cell-user="{ row }">
          <div :class="isMobile ? 'text-right text-sm' : 'flex max-w-[144px] flex-col items-start gap-0.5 text-left'">
            <span
              v-if="observerMode"
              class="font-medium text-gray-900 dark:text-white"
              :class="isMobile ? '' : 'block max-w-full truncate text-[12.5px]'"
              :title="row.user?.email || undefined"
            >{{ row.user?.email || "-" }}</span>
            <button
              v-else-if="row.user?.email"
              type="button"
              class="font-medium text-primary-600 underline decoration-dashed underline-offset-2 transition-colors hover:text-primary-700 dark:text-primary-400 dark:hover:text-primary-300"
              :class="isMobile ? 'break-all text-right text-sm' : 'block max-w-full truncate text-left text-[12.5px]'"
              @click="$emit('userClick', row.user_id, row.user?.email)"
              :title="`${row.user.email} (${t('admin.usage.clickToViewBalance')})`"
            >
              {{ row.user.email }}
            </button>
            <span v-else class="font-medium text-gray-900 dark:text-white">-</span>
            <span :class="isMobile ? 'ml-1 inline-flex items-center gap-1' : 'inline-flex items-center gap-1'">
              <span v-if="row.user?.deleted_at" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30">
                {{ t('admin.usage.userDeletedBadge') }}
              </span>
              <span class="text-[11px] tabular-nums text-gray-500 dark:text-gray-400">#{{ row.user_id }}</span>
            </span>
          </div>
        </template>

        <template #cell-username="{ row }">
          <span v-if="row.user?.username?.trim()" class="text-[13px] text-gray-900 dark:text-white">{{ row.user.username.trim() }}</span>
          <span v-else class="text-[13px] text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-api_key="{ row }">
          <UsageApiKeyName :name="row.api_key?.name" />
        </template>

        <template #cell-account="{ row }">
          <span class="text-[12.5px] font-mono text-gray-900 dark:text-white">{{ row.account?.name || '-' }}</span>
        </template>

        <template #cell-model="{ row }">
          <div class="space-y-0.5 text-xs" :class="isMobile ? 'text-right' : 'max-w-[172px] text-left'">
            <div v-if="row.model_mapping_chain && row.model_mapping_chain.includes('→')" class="space-y-0.5">
              <div v-for="(step, i) in row.model_mapping_chain.split('→')" :key="i"
                   :class="[
                     isMobile ? 'break-all' : 'truncate',
                     i === 0 ? 'text-[12.5px] font-medium text-gray-900 dark:text-white' : 'text-[11px] text-gray-500 dark:text-gray-400',
                   ]"
                   :title="step"
                   :style="!isMobile && i > 0 ? `padding-left: ${i * 0.5}rem` : ''">
                <span v-if="i > 0" class="mr-0.5">↳</span>{{ step }}
              </div>
            </div>
            <div v-else-if="row.upstream_model && row.upstream_model !== row.model" class="space-y-0.5">
              <div :class="isMobile ? 'break-all text-[13.5px]' : 'truncate text-[12.5px]'" class="font-medium text-gray-900 dark:text-white" :title="row.model">
                {{ row.model }}
              </div>
              <div :class="isMobile ? 'break-all' : 'truncate'" class="text-[11px] text-gray-500 dark:text-gray-400" :title="row.upstream_model">
                <span class="mr-0.5">↳</span>{{ row.upstream_model }}
              </div>
            </div>
            <div v-else-if="row.response_model && row.response_model !== row.model && !userVisibleResponseModel(row)" class="space-y-0.5">
              <div :class="isMobile ? 'break-all text-[13.5px]' : 'truncate text-[12.5px]'" class="font-medium text-gray-900 dark:text-white" :title="row.model">
                {{ row.model }}
              </div>
              <div :class="isMobile ? 'break-all' : 'truncate'" class="text-[11px] text-gray-500 dark:text-gray-400" :title="`${t('usage.responseModel')}: ${row.response_model}`">
                <span class="mr-0.5">↳</span>{{ row.response_model }}
              </div>
            </div>
            <span v-else :class="isMobile ? 'break-all text-[13.5px]' : 'block truncate text-[12.5px]'" class="font-medium text-gray-900 dark:text-white" :title="row.model">{{ row.model }}</span>
            <div
              v-if="userVisibleResponseModel(row)"
              :class="isMobile ? 'break-all' : 'truncate'"
              class="text-[11px] text-gray-500 dark:text-gray-400"
              :title="userVisibleResponseModel(row)"
              data-testid="user-upstream-response-model"
            >
              <span class="mr-0.5">↳</span>{{ t('usage.upstreamResponseModel') }}: {{ userVisibleResponseModel(row) }}
            </div>
            <div
              v-if="row.upstream_model_mismatch === true && row.upstream_response_model"
              :class="[
                isMobile ? 'break-all' : 'truncate pl-2',
                'text-[11px]',
                isLikelyModelVariant(row) ? 'text-amber-600 dark:text-amber-400' : 'text-orange-600 dark:text-orange-400',
              ]"
              :title="modelAuditTitle(row)"
            >
              <span class="mr-1">↳ {{ t('usage.upstreamResponseModel') }}:</span>{{ row.upstream_response_model }}
              <span
                class="ml-1 inline-flex rounded px-1 py-px text-[10px] font-medium ring-1 ring-inset"
                :class="isLikelyModelVariant(row)
                  ? 'bg-amber-50 text-amber-700 ring-amber-200 dark:bg-amber-500/10 dark:text-amber-300 dark:ring-amber-500/30'
                  : 'bg-orange-50 text-orange-700 ring-orange-200 dark:bg-orange-500/10 dark:text-orange-300 dark:ring-orange-500/30'"
              >
                {{ isLikelyModelVariant(row) ? t('usage.modelVariant') : t('usage.modelMismatch') }}
              </span>
            </div>
          </div>
        </template>

        <template #cell-reasoning_effort="{ row }">
          <div v-if="hasReasoningEffortMapping(row)" data-testid="reasoning-effort-cell" class="space-y-0.5 text-xs">
            <div class="font-medium text-gray-900 dark:text-white">
              {{ formatReasoningEffort(row.reasoning_effort) }}
            </div>
            <div class="text-[11px] text-gray-500 dark:text-gray-400">
              <span class="mr-0.5">↳</span>{{ formatReasoningEffort(row.upstream_reasoning_effort) }}
            </div>
          </div>
          <span v-else data-testid="reasoning-effort-cell" class="text-[13px] text-gray-700 dark:text-gray-200">
            {{ formatReasoningEffort(row.reasoning_effort) }}
          </span>
        </template>

        <template #cell-endpoint="{ row }">
          <div :class="isMobile ? 'space-y-0.5 text-right text-[13px]' : 'max-w-[178px] space-y-0.5 text-left text-[11.5px] leading-[1.45]'">
            <div :class="isMobile ? 'break-all' : 'truncate'" class="text-gray-700 dark:text-gray-300" :title="`${t('usage.inbound')}: ${row.inbound_endpoint?.trim() || '-'}`">
              <span class="font-normal text-gray-400 dark:text-gray-500">{{ t('usage.inbound') }}:</span>
              <span class="ml-1">{{ row.inbound_endpoint?.trim() || '-' }}</span>
            </div>
            <div v-if="showUpstreamEndpoint" :class="isMobile ? 'break-all' : 'truncate'" class="text-gray-700 dark:text-gray-300" :title="`${t('usage.upstream')}: ${row.upstream_endpoint?.trim() || '-'}`">
              <span class="font-normal text-gray-400 dark:text-gray-500">{{ t('usage.upstream') }}:</span>
              <span class="ml-1">{{ row.upstream_endpoint?.trim() || '-' }}</span>
            </div>
          </div>
        </template>

        <template #cell-group="{ row }">
          <span v-if="row.group" class="inline-flex items-center rounded-[6px] bg-[#e3e8ff] px-2.5 py-0.5 text-xs font-medium text-[#4338ca] dark:bg-indigo-500/20 dark:text-indigo-200">
            {{ row.group.name }}
          </span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-stream="{ row }">
          <div class="flex flex-wrap items-center gap-1" :class="isMobile ? 'justify-end' : ''">
            <span data-testid="request-type-badge" class="inline-flex items-center rounded-[6px] px-2 py-0.5 text-xs font-medium" :class="getRequestTypeBadgeClass(row)">
              {{ getRequestTypeLabel(row) }}
            </span>
            <span
              v-if="row.native_compaction_v2"
              data-testid="native-compaction-badge"
              class="inline-flex items-center rounded-[6px] bg-teal-100 px-2 py-0.5 text-xs font-medium text-teal-800 dark:bg-teal-900/50 dark:text-teal-200"
            >
              {{ t('usage.nativeCompactionV2') }}
            </span>
          </div>
        </template>

        <template #cell-billing_mode="{ row }">
          <span class="inline-flex items-center rounded-[6px] px-2 py-0.5 text-xs font-medium" :class="getBillingModeBadgeClass(getDisplayBillingMode(row))">
            {{ getBillingModeLabel(getDisplayBillingMode(row), t) }}
          </span>
        </template>

        <template #cell-tokens="{ row }">
          <!-- 图片生成请求（仅按次计费时显示图片格式） -->
          <div v-if="isImageUsage(row)" class="flex items-center gap-1.5" :class="isMobile ? 'justify-end' : ''">
            <svg class="h-4 w-4 text-indigo-500" fill="none" stroke="currentColor" viewBox="0 0 24 24">
              <path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" />
            </svg>
            <span class="font-medium text-gray-900 dark:text-white">{{ row.image_count }}{{ t('usage.imageUnit') }}</span>
            <span class="text-gray-400">({{ formatImageBillingSize(row, t) }})</span>
          </div>
          <!-- Token 请求 -->
          <button v-else type="button" class="group relative inline-flex items-center gap-1.5 focus-visible:outline focus-visible:outline-primary-500"
            :class="isMobile ? 'justify-end text-right' : 'text-left'"
            :aria-label="t('usage.tokenDetails')" :aria-expanded="tokenTooltipVisible && tokenTooltipData === row"
            @mouseenter="!isMobile && showTokenTooltip($event, row)"
            @mouseleave="!isMobile && scheduleHide(hideTokenTooltip)"
            @click="showTokenTooltip($event, row)">
            <div class="space-y-0.5 text-[13px] tabular-nums" :class="isMobile ? 'flex flex-col items-end' : ''">
              <div class="flex items-center gap-2">
                <div class="inline-flex items-center gap-1">
                  <Icon name="arrowDown" size="sm" class="h-3.5 w-3.5 text-emerald-500" />
                  <span class="font-medium text-gray-900 dark:text-white">{{ row.input_tokens?.toLocaleString() || 0 }}</span>
                </div>
                <div class="inline-flex items-center gap-1">
                  <Icon name="arrowUp" size="sm" class="h-3.5 w-3.5 text-violet-500" />
                  <span class="font-medium text-gray-900 dark:text-white">{{ row.output_tokens?.toLocaleString() || 0 }}</span>
                </div>
              </div>
              <div v-if="row.cache_read_tokens > 0 || row.cache_creation_tokens > 0" class="flex items-center gap-2">
                <div v-if="row.cache_read_tokens > 0" class="inline-flex items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-sky-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M5 8h14M5 8a2 2 0 110-4h14a2 2 0 110 4M5 8v10a2 2 0 002 2h10a2 2 0 002-2V8m-9 4h4" /></svg>
                  <span class="font-medium text-sky-600 dark:text-sky-400">{{ formatCacheTokens(row.cache_read_tokens) }}</span>
                </div>
                <div v-if="row.cache_creation_tokens > 0" class="inline-flex items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-amber-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M11 5H6a2 2 0 00-2 2v11a2 2 0 002 2h11a2 2 0 002-2v-5m-1.414-9.414a2 2 0 112.828 2.828L11.828 15H9v-2.828l8.586-8.586z" /></svg>
                  <span class="font-medium text-amber-600 dark:text-amber-400">{{ formatCacheTokens(row.cache_creation_tokens) }}</span>
                  <span v-if="row.cache_creation_1h_tokens > 0" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-100 text-orange-600 ring-1 ring-inset ring-orange-200 dark:bg-orange-500/20 dark:text-orange-400 dark:ring-orange-500/30">1h</span>
                  <span v-if="(row.cache_creation_12h_tokens ?? 0) > 0" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-100 text-orange-600 ring-1 ring-inset ring-orange-200 dark:bg-orange-500/20 dark:text-orange-400 dark:ring-orange-500/30">12h</span>
                  <span v-if="row.cache_ttl_overridden" :title="t('usage.cacheTtlOverriddenHint')" class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-100 text-rose-600 ring-1 ring-inset ring-rose-200 dark:bg-rose-500/20 dark:text-rose-400 dark:ring-rose-500/30 cursor-help">R</span>
                </div>
              </div>
              <div v-if="hasImageInputTokens(row)" class="flex items-center gap-2">
                <div class="inline-flex items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-fuchsia-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" /></svg>
                  <span class="font-medium text-fuchsia-600 dark:text-fuchsia-400">{{ row.image_input_tokens.toLocaleString() }}</span>
                </div>
              </div>
              <div v-if="hasImageOutputTokens(row)" class="flex items-center gap-2">
                <div class="inline-flex items-center gap-1">
                  <svg class="h-3.5 w-3.5 text-pink-500" fill="none" stroke="currentColor" viewBox="0 0 24 24"><path stroke-linecap="round" stroke-linejoin="round" stroke-width="2" d="M4 16l4.586-4.586a2 2 0 012.828 0L16 16m-2-2l1.586-1.586a2 2 0 012.828 0L20 14m-6-6h.01M6 20h12a2 2 0 002-2V6a2 2 0 00-2-2H6a2 2 0 00-2 2v12a2 2 0 002 2z" /></svg>
                  <span class="font-medium text-pink-600 dark:text-pink-400">{{ row.image_output_tokens.toLocaleString() }}</span>
                </div>
              </div>
            </div>
            <!-- Token Detail Tooltip -->
            <span class="flex h-4 w-4 shrink-0 items-center justify-center rounded-full border border-gray-200 bg-gray-100 dark:border-dark-600 dark:bg-dark-700" aria-hidden="true">
              <Icon name="infoCircle" size="xs" class="text-gray-400" />
            </span>
          </button>
        </template>

        <template #cell-cost="{ row }">
          <span v-if="row.image_failure_reason" data-testid="image-failure-status"
            class="mb-1 block text-xs font-medium text-red-600 dark:text-red-400">
            {{ t(row.image_failure_reason === 'safety_rejected' ? 'usage.imageSafetyRejected' : 'usage.imageGenerationFailed') }}
          </span>
          <button type="button" class="group relative inline-flex flex-col gap-0.5 text-sm focus-visible:outline focus-visible:outline-primary-500"
            :class="isMobile ? 'items-end text-right' : 'items-start text-left'"
            :aria-label="t('usage.costDetails')" :aria-expanded="tooltipVisible && tooltipData === row"
            @mouseenter="!isMobile && showTooltip($event, row)"
            @mouseleave="!isMobile && scheduleHide(hideTooltip)"
            @click="showTooltip($event, row)">
            <span class="flex items-center gap-1.5">
              <span class="font-semibold tabular-nums text-green-600 dark:text-green-400">{{ costPrefix }}{{ row.actual_cost?.toFixed(6) || '0.000000' }}</span>
              <span v-if="row.discount_original_rate != null" data-testid="usage-discount-marker" class="ml-1 inline-flex rounded bg-emerald-100 px-1 py-px text-[10px] font-semibold text-emerald-700 dark:bg-emerald-500/20 dark:text-emerald-300">{{ t('usage.discountApplied', { actual: formatMultiplier(row.rate_multiplier), original: formatMultiplier(row.discount_original_rate) }) }}</span>
              <span
                v-if="showLongContextBadge && row.long_context_billing_applied"
                data-testid="long-context-billing-marker"
                :title="t('admin.usage.longContextPricingTooltip')"
                class="inline-flex items-center rounded px-1 py-px text-[10px] font-semibold leading-tight bg-amber-100 text-amber-700 ring-1 ring-inset ring-amber-200 dark:bg-amber-500/20 dark:text-amber-300 dark:ring-amber-500/30"
              >{{ t('admin.usage.longContext') }}</span>
              <!-- Cost Detail Tooltip -->
              <span class="flex h-4 w-4 shrink-0 items-center justify-center rounded-full border border-gray-200 bg-gray-100 dark:border-dark-600 dark:bg-dark-700" aria-hidden="true">
                <Icon name="infoCircle" size="xs" class="text-gray-400" />
              </span>
            </span>
            <span v-if="row.discount_original_rate != null" data-testid="usage-discount-saved" class="mt-0.5 block text-[11px] text-emerald-600 dark:text-emerald-400">{{ t(costPrefix ? 'usage.discountSaved' : 'usage.discountSavedCredits', { amount: discountSaved(row).toFixed(8) }) }}</span>
            <span v-if="showAccountBilling && row.account_rate_multiplier != null" class="mt-0.5 block text-[11px] font-medium tabular-nums text-orange-500 dark:text-orange-400">
              A ${{ accountBilled(row).toFixed(6) }}
            </span>
            <span
              v-if="showCostCacheRatePill(row)"
              data-testid="latency-cache-rate"
              class="mt-0.5 inline-flex items-center rounded-[6px] border border-emerald-200 bg-emerald-50 px-2 py-px text-[11px] font-medium tabular-nums text-emerald-600 dark:border-emerald-500/30 dark:bg-emerald-500/15 dark:text-emerald-400"
              :title="cacheRateTitle(row)"
            >
              {{ t('usage.latencyCacheRate') }} {{ formatUsageCacheRate(row) }}
            </span>
          </button>
        </template>

        <!-- 延迟双列：左侧健康竖线 + 左列（请求体大小/请求上传/累计排队/三色分段条）+ 右列（请求首字/账号首字/总耗时/TPS） -->
        <template #cell-latency="{ row }">
          <div class="usage-latency-block" :class="isMobile ? 'usage-latency-mobile' : 'usage-latency-desktop'">
            <span
              data-testid="latency-bar"
              class="w-[2.5px] shrink-0 self-stretch rounded-full"
              :class="latencyBarClasses(row)"
              aria-hidden="true"
            ></span>
            <div class="usage-latency-cols">
              <div class="usage-latency-col-left">
                <div class="usage-latency-row">
                  <span class="usage-latency-k" :title="t('usage.requestSizeScale')">{{ t('usage.requestBodySize') }}</span>
                  <span class="usage-latency-v tabular-nums" :class="bodySizeClass(row)" :title="t('usage.requestSizeScale')">{{ bodySizeText(row) }}</span>
                </div>
                <div class="usage-latency-row">
                  <span class="usage-latency-k" :title="uploadHint">{{ t('usage.latencyUpload') }}</span>
                  <span class="usage-latency-v tabular-nums" :class="uploadClass(row)" :title="uploadHint">{{ uploadText(row) }}</span>
                </div>
                <div class="usage-latency-row">
                  <span class="usage-latency-k">{{ t('usage.latencyQueue') }}</span>
                  <span class="usage-latency-v tabular-nums" :class="queueClass(row)">{{ queueText(row) }}</span>
                </div>
                <div
                  data-testid="latency-segments"
                  class="mt-0.5 flex h-[4.5px] w-full overflow-hidden rounded-full bg-gray-100 dark:bg-dark-700"
                  :title="segmentBarTitle(row)"
                >
                  <span
                    v-if="latencySegments(row).uploadPct > 0"
                    class="h-full bg-amber-500"
                    :style="{ width: `${latencySegments(row).uploadPct.toFixed(1)}%` }"
                  ></span>
                  <span
                    v-if="latencySegments(row).queuePct > 0"
                    class="h-full bg-violet-500"
                    :style="{ width: `${latencySegments(row).queuePct.toFixed(1)}%` }"
                  ></span>
                  <span
                    v-if="latencySegments(row).execPct > 0"
                    class="h-full bg-emerald-500"
                    :style="{ width: `${latencySegments(row).execPct.toFixed(1)}%` }"
                  ></span>
                </div>
              </div>
              <div class="usage-latency-col-right">
                <div class="usage-latency-row">
                  <span class="usage-latency-k">{{ t('usage.latencyRequestFirstToken') }}</span>
                  <span
                    v-if="firstTokenQueueInclusive(row) != null"
                    data-testid="latency-first-token"
                    class="usage-latency-v tabular-nums"
                    :class="LATENCY_TEXT_CLASSES[firstTokenSeverity(firstTokenQueueInclusive(row) ?? 0)]"
                    :title="row.queue_timing?.status === 'measured' ? t('usage.latencyFirstTokenHint') : undefined"
                  >{{ formatDuration(firstTokenQueueInclusive(row)) }}</span>
                  <span v-else data-testid="latency-first-token" class="usage-latency-v text-gray-400 dark:text-gray-500">-</span>
                </div>
                <div class="usage-latency-row">
                  <span class="usage-latency-k">{{ t('usage.latencyAccountFirstToken') }}</span>
                  <span
                    v-if="accountFirstTokenMs(row) != null"
                    data-testid="latency-account-first-token"
                    class="usage-latency-v tabular-nums"
                    :class="LATENCY_TEXT_CLASSES[firstTokenSeverity(accountFirstTokenMs(row) ?? 0)]"
                  >{{ formatDuration(accountFirstTokenMs(row)) }}</span>
                  <span v-else data-testid="latency-account-first-token" class="usage-latency-v text-gray-400 dark:text-gray-500">-</span>
                </div>
                <div class="usage-latency-row">
                  <span class="usage-latency-k">{{ t('usage.latencyDurationShort') }}</span>
                  <span
                    v-if="durationQueueInclusive(row) != null"
                    data-testid="latency-duration"
                    class="usage-latency-v tabular-nums"
                    :class="LATENCY_TEXT_CLASSES[durationSeverity(durationQueueInclusive(row) ?? 0)]"
                    :title="row.queue_timing?.status === 'measured' ? t('usage.latencyDurationHint') : undefined"
                  >{{ formatDuration(durationQueueInclusive(row)) }}</span>
                  <span v-else data-testid="latency-duration" class="usage-latency-v text-gray-400 dark:text-gray-500">-</span>
                </div>
                <div class="usage-latency-row">
                  <span class="usage-latency-k">{{ t('usage.latencyTpsShort') }}</span>
                  <span
                    v-if="formatTpsDisplay(row)"
                    data-testid="latency-tps"
                    class="inline-flex items-center gap-1 font-semibold tabular-nums"
                    :class="LATENCY_TEXT_CLASSES[tpsSeverity(usageOutputTps(row) ?? 0)]"
                    :title="t('usage.latencyTpsHint')"
                  >
                    <span class="underline decoration-current/75 underline-offset-2">{{ formatTpsDisplay(row) }}</span>
                    <svg class="h-[11px] w-[11px] shrink-0 fill-current" viewBox="0 0 24 24" aria-hidden="true">
                      <path d="M12.7 2.4c.3 2.5-.6 4.5-2.1 6.1-.8.8-1.4 1.6-1.6 2.6-.3-1-.5-2-.2-3.2C6.4 9.7 5 12.2 5 14.9 5 18.9 8.1 22 12 22s7-3.1 7-7.1c0-4.4-2.8-8.9-6.3-12.5zm-.7 17.1c-1.9 0-3.4-1.5-3.4-3.4 0-1.6 1-2.9 2.3-3.9.2 1.2.9 2.1 1.8 2.6.6-.9.9-1.9.8-3 1.2 1.1 2 2.6 2 4.3 0 1.9-1.6 3.4-3.5 3.4z" />
                    </svg>
                  </span>
                  <span v-else data-testid="latency-tps" class="usage-latency-v text-gray-400 dark:text-gray-500">-</span>
                </div>
              </div>
            </div>
          </div>
        </template>

        <template #cell-created_at="{ row, value }">
          <div class="inline-flex items-center gap-2 whitespace-nowrap" :class="isMobile ? 'justify-end' : ''">
            <span class="tabular-nums text-gray-600 dark:text-gray-400" :class="isMobile ? 'text-[13px]' : 'text-xs'">
              {{ formatDateTime(value) }}
            </span>
            <button
              type="button"
              data-testid="usage-row-detail-btn"
              class="rounded-[6px] border border-gray-300 bg-white px-2 py-0.5 text-[11.5px] font-medium leading-[1.45] text-gray-600 transition-colors hover:bg-gray-50 hover:text-gray-900 dark:border-dark-600 dark:bg-dark-800 dark:text-gray-300 dark:hover:bg-dark-700 dark:hover:text-white"
              @click.stop="openDetailModal(row)"
            >
              {{ t('usage.details') }}
            </button>
          </div>
        </template>

        <template #cell-request_id="{ row }">
          <div v-if="row.request_id" class="flex max-w-[160px] items-center gap-1.5">
            <span class="truncate font-mono text-xs text-gray-500 dark:text-gray-400" :title="row.request_id">
              {{ row.request_id }}
            </span>
            <button
              type="button"
              class="shrink-0 rounded p-0.5 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-300"
              :class="copiedRequestId === row.request_id ? 'text-green-500 hover:text-green-500' : ''"
              :title="copiedRequestId === row.request_id ? t('keys.copied') : t('keys.copyToClipboard')"
              @click="copyRequestId(row.request_id)"
            >
              <Icon :name="copiedRequestId === row.request_id ? 'check' : 'copy'" size="sm" class="h-3.5 w-3.5" />
            </button>
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-upstream_request_id="{ row }">
          <div v-if="row.upstream_request_id" class="flex max-w-[160px] items-center gap-1.5">
            <span class="truncate font-mono text-xs text-gray-500 dark:text-gray-400" :title="row.upstream_request_id">
              {{ row.upstream_request_id }}
            </span>
            <button
              type="button"
              class="shrink-0 rounded p-0.5 text-gray-400 transition-colors hover:bg-gray-100 hover:text-gray-600 dark:hover:bg-dark-700 dark:hover:text-gray-300"
              :class="copiedRequestId === row.upstream_request_id ? 'text-green-500 hover:text-green-500' : ''"
              :title="copiedRequestId === row.upstream_request_id ? t('keys.copied') : t('keys.copyToClipboard')"
              @click="copyUpstreamRequestId(row.upstream_request_id)"
            >
              <Icon :name="copiedRequestId === row.upstream_request_id ? 'check' : 'copy'" size="sm" class="h-3.5 w-3.5" />
            </button>
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-user_agent="{ row }">
          <span v-if="row.user_agent" class="text-sm text-gray-600 dark:text-gray-400 block max-w-[320px] truncate" :title="row.user_agent">{{ formatUserAgent(row.user_agent) }}</span>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #cell-ip_address="{ row }">
          <div v-if="row.ip_address">
            <span class="text-sm font-mono text-gray-600 dark:text-gray-400">{{ row.ip_address }}</span>
            <IpGeoCell :ip="row.ip_address" />
          </div>
          <span v-else class="text-sm text-gray-400 dark:text-gray-500">-</span>
        </template>

        <template #empty><EmptyState :message="t('usage.noRecords')" /></template>
      </DataTable>
    </div>
  </div>

  <!-- Token Tooltip Portal -->
  <UsageDetailPopover :show="tokenTooltipVisible" :anchor="tokenTooltipAnchor" :title="t('usage.tokenDetails')"
    @close="hideTokenTooltip" @mouseenter="cancelHide" @mouseleave="scheduleHide(hideTokenTooltip)">
      <div class="max-w-[calc(100vw-1rem)] whitespace-normal rounded-lg border border-gray-700 bg-gray-900 px-3 py-2.5 text-xs text-white shadow-xl dark:border-gray-600 dark:bg-gray-800">
        <div class="space-y-1.5">
          <div>
            <div class="text-xs font-semibold text-gray-300 mb-1">{{ t('usage.tokenDetails') }}</div>
            <div v-if="tokenTooltipData && tokenTooltipData.input_tokens > 0 && !hasImageInputTokens(tokenTooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.inputTokens') }}</span>
              <span class="font-medium text-white">{{ tokenTooltipData.input_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && hasImageInputTokens(tokenTooltipData) && textInputTokens(tokenTooltipData) > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.inputTokens') }}</span>
              <span class="font-medium text-white">{{ textInputTokens(tokenTooltipData).toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && hasImageInputTokens(tokenTooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.imageInputTokens') }}</span>
              <span class="font-medium text-fuchsia-300">{{ tokenTooltipData.image_input_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && tokenTooltipData.output_tokens > 0 && !hasImageOutputTokens(tokenTooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.outputTokens') }}</span>
              <span class="font-medium text-white">{{ tokenTooltipData.output_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && hasImageOutputTokens(tokenTooltipData) && textOutputTokens(tokenTooltipData) > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.outputTokens') }}</span>
              <span class="font-medium text-white">{{ textOutputTokens(tokenTooltipData).toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && hasImageOutputTokens(tokenTooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.imageOutputTokens') }}</span>
              <span class="font-medium text-pink-300">{{ tokenTooltipData.image_output_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="tokenTooltipData && tokenTooltipData.cache_creation_tokens > 0">
              <!-- Expand only the lifetimes reported by the upstream. -->
              <template v-if="tokenTooltipData.cache_creation_5m_tokens > 0 || tokenTooltipData.cache_creation_1h_tokens > 0 || (tokenTooltipData.cache_creation_30m_tokens ?? 0) > 0 || (tokenTooltipData.cache_creation_12h_tokens ?? 0) > 0">
                <div v-if="tokenTooltipData.cache_creation_5m_tokens > 0" class="flex items-center justify-between gap-4">
                  <span class="text-gray-400 flex items-center gap-1.5">
                    {{ t('admin.usage.cacheCreation5mTokens') }}
                    <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-400 ring-1 ring-inset ring-amber-500/30">5m</span>
                  </span>
                  <span class="font-medium text-white">{{ tokenTooltipData.cache_creation_5m_tokens.toLocaleString() }}</span>
                </div>
                <div v-if="tokenTooltipData.cache_creation_1h_tokens > 0" class="flex items-center justify-between gap-4">
                  <span class="text-gray-400 flex items-center gap-1.5">
                    {{ t('admin.usage.cacheCreation1hTokens') }}
                    <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-orange-500/20 text-orange-400 ring-1 ring-inset ring-orange-500/30">1h</span>
                  </span>
                  <span class="font-medium text-white">{{ tokenTooltipData.cache_creation_1h_tokens.toLocaleString() }}</span>
                </div>
                <template v-for="bucket in [{ ttl: '30m', tokens: tokenTooltipData.cache_creation_30m_tokens ?? 0 }, { ttl: '12h', tokens: tokenTooltipData.cache_creation_12h_tokens ?? 0 }]" :key="bucket.ttl">
                  <div v-if="bucket.tokens > 0" class="flex items-center justify-between gap-4">
                    <span class="text-gray-400 flex items-center gap-1.5">
                      {{ t('admin.usage.cacheCreationTokens') }}
                      <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-amber-500/20 text-amber-400 ring-1 ring-inset ring-amber-500/30">{{ bucket.ttl }}</span>
                    </span>
                    <span class="font-medium text-white">{{ bucket.tokens.toLocaleString() }}</span>
                  </div>
                </template>
              </template>
              <!-- 无明细时，只显示聚合值 -->
              <div v-else class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('admin.usage.cacheCreationTokens') }}</span>
                <span class="font-medium text-white">{{ tokenTooltipData.cache_creation_tokens.toLocaleString() }}</span>
              </div>
            </div>
            <div v-if="tokenTooltipData && tokenTooltipData.cache_ttl_overridden" class="flex items-center justify-between gap-4">
              <span class="text-gray-400 flex items-center gap-1.5">
                {{ t('usage.cacheTtlOverriddenLabel') }}
                <span class="inline-flex items-center rounded px-1 py-px text-[10px] font-medium leading-tight bg-rose-500/20 text-rose-400 ring-1 ring-inset ring-rose-500/30">R-{{ tokenTooltipData.cache_creation_1h_tokens > 0 ? '1H' : '5m' }}</span>
              </span>
              <span class="font-medium text-rose-400">{{ tokenTooltipData.cache_creation_1h_tokens > 0 ? t('usage.cacheTtlOverridden1h') : t('usage.cacheTtlOverridden5m') }}</span>
            </div>
            <div v-if="tokenTooltipData && tokenTooltipData.cache_read_tokens > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.cacheReadTokens') }}</span>
              <span class="font-medium text-white">{{ tokenTooltipData.cache_read_tokens.toLocaleString() }}</span>
            </div>
            <div v-if="showCacheRate && tokenTooltipData && formatUsageCacheRate(tokenTooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.latencyCacheRate') }}</span>
              <span class="font-medium text-emerald-400" :title="cacheRateTitle(tokenTooltipData)">{{ formatUsageCacheRate(tokenTooltipData) }}</span>
            </div>
          </div>
          <div class="flex items-center justify-between gap-6 border-t border-gray-700 pt-1.5">
            <span class="text-gray-400">{{ t('usage.totalTokens') }}</span>
            <span class="font-semibold text-blue-400">{{ ((tokenTooltipData?.input_tokens || 0) + (tokenTooltipData?.output_tokens || 0) + (tokenTooltipData?.cache_creation_tokens || 0) + (tokenTooltipData?.cache_read_tokens || 0)).toLocaleString() }}</span>
          </div>
        </div>
      </div>
  </UsageDetailPopover>

  <!-- Cost Tooltip Portal -->
  <UsageDetailPopover :show="tooltipVisible" :anchor="tooltipAnchor" :title="t('usage.costDetails')"
    @close="hideTooltip" @mouseenter="cancelHide" @mouseleave="scheduleHide(hideTooltip)">
      <div class="max-w-[calc(100vw-1rem)] whitespace-normal rounded-lg border border-gray-700 bg-gray-900 px-3 py-2.5 text-xs text-white shadow-xl dark:border-gray-600 dark:bg-gray-800">
        <div class="space-y-1.5">
          <!-- Cost Breakdown -->
          <div class="mb-2 border-b border-gray-700 pb-1.5">
            <div class="text-xs font-semibold text-gray-300 mb-1">{{ t('usage.costDetails') }}</div>
            <div v-if="tooltipData?.customer_cost_details?.probe_penalty" class="flex items-center justify-between gap-4" data-testid="probe-penalty-adjustment">
              <span class="text-gray-400">{{ t('admin.accounts.probePenalty.adjustment') }}</span>
              <span class="font-medium text-amber-300">{{ costPrefix }}{{ tooltipData.customer_cost_details.probe_penalty.adjustment.toFixed(8) }}</span>
            </div>
            <div v-if="tooltipData && tooltipData.input_cost > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.inputCost') }}</span>
              <span class="font-medium text-white">{{ customerAmount('input_cost') }}</span>
            </div>
            <div v-if="tooltipData && hasImageInputCost(tooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.imageInputCost') }}</span>
              <span class="font-medium text-fuchsia-300">{{ customerAmount('image_input_cost') }}</span>
            </div>
            <div v-if="tooltipData && tooltipData.output_cost > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.outputCost') }}</span>
              <span class="font-medium text-white">{{ customerAmount('output_cost') }}</span>
            </div>
            <div v-if="tooltipData && hasImageOutputCost(tooltipData)" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.imageOutputCost') }}</span>
              <span class="font-medium text-pink-300">{{ customerAmount('image_output_cost') }}</span>
            </div>
            <!-- Token billing: show unit prices per 1M tokens -->
            <template v-if="tooltipData && !isImageUsage(tooltipData) && (!tooltipData.billing_mode || tooltipData.billing_mode === BILLING_MODE_TOKEN)">
              <div v-if="tooltipData && textInputTokens(tooltipData) > 0" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.inputTokenPrice') }}</span>
                <span class="font-medium text-sky-300">{{ customerUnitPrice('input_cost', textInputTokens(tooltipData)) }} {{ t('usage.perMillionTokens') }}</span>
              </div>
              <div v-if="tooltipData && hasImageInputTokens(tooltipData)" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageInputTokenPrice') }}</span>
                <span class="font-medium text-fuchsia-300">{{ customerUnitPrice('image_input_cost', tooltipData.image_input_tokens) }} {{ t('usage.perMillionTokens') }}</span>
              </div>
              <div v-if="tooltipData && tooltipData.output_cost > 0 && textOutputTokens(tooltipData) > 0" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.outputTokenPrice') }}</span>
                <span class="font-medium text-violet-300">{{ customerUnitPrice('output_cost', textOutputTokens(tooltipData)) }} {{ t('usage.perMillionTokens') }}</span>
              </div>
              <div v-if="tooltipData && hasImageOutputTokens(tooltipData)" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageOutputTokenPrice') }}</span>
                <span class="font-medium text-pink-300">{{ customerUnitPrice('image_output_cost', tooltipData.image_output_tokens) }} {{ t('usage.perMillionTokens') }}</span>
              </div>
            </template>
            <template v-else-if="tooltipData && isImageUsage(tooltipData)">
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageCount') }}</span>
                <span class="font-medium text-white">{{ tooltipData.image_count }}{{ t('usage.imageUnit') }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageBillingSize') }}</span>
                <span class="font-medium text-white">{{ formatImageBillingSize(tooltipData, t) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageSizeSource') }}</span>
                <span class="font-medium text-white">{{ formatImageSizeSource(tooltipData, t) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageInputSize') }}</span>
                <span class="font-medium text-white">{{ formatImageInputSize(tooltipData, t) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageOutputSize') }}</span>
                <span class="font-medium text-white">{{ formatImageOutputSize(tooltipData, t) }}</span>
              </div>
              <div v-if="formatImageSizeBreakdown(tooltipData)" class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageSizeBreakdown') }}</span>
                <span class="font-medium text-white">{{ formatImageSizeBreakdown(tooltipData) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageUnitPrice') }}</span>
                <span class="font-medium text-sky-300">{{ costPrefix }}{{ imageUnitPrice(tooltipData).toFixed(8) }}</span>
              </div>
              <div class="flex items-center justify-between gap-4">
                <span class="text-gray-400">{{ t('usage.imageTotalPrice') }}</span>
                <span class="font-medium text-white">{{ costPrefix }}{{ tooltipData.total_cost?.toFixed(8) || '0.00000000' }}</span>
              </div>
            </template>
            <div v-else class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('usage.unitPrice') }}</span>
              <span class="font-medium text-sky-300">{{ costPrefix }}{{ tooltipData?.total_cost?.toFixed(8) || '0.00000000' }}</span>
            </div>
            <div v-for="price in cachePrices" :key="price.kind" :data-testid="'cache-unit-' + price.kind" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ cachePriceLabel(price.kind) }}</span>
              <span class="font-medium text-sky-300">{{ price.unit_price === null ? '—' : formatTokenPricePerMillion(price.unit_price, 1, { withCurrencySymbol: !!costPrefix }) }} {{ t('usage.perMillionTokens') }}</span>
            </div>
            <div v-if="tooltipData && tooltipData.cache_creation_cost > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.cacheCreationCost') }}</span>
              <span class="font-medium text-white">{{ customerAmount('cache_creation_cost') }}</span>
            </div>
            <div v-if="tooltipData && tooltipData.cache_read_cost > 0" class="flex items-center justify-between gap-4">
              <span class="text-gray-400">{{ t('admin.usage.cacheReadCost') }}</span>
              <span class="font-medium text-white">{{ customerAmount('cache_read_cost') }}</span>
            </div>
            <div v-if="otherCost > 0" class="flex items-center justify-between gap-4" data-testid="usage-other-cost">
              <span class="text-gray-400">{{ t('usage.otherCost') }}</span>
              <span class="font-medium text-white">{{ costPrefix }}{{ otherCost.toFixed(8) }}</span>
            </div>
          </div>
          <!-- Rate and Summary -->
          <div class="flex items-center justify-between gap-6">
            <span class="text-gray-400">{{ t('usage.serviceTier') }}</span>
            <span class="font-semibold text-cyan-300">{{ getUsageServiceTierLabel(tooltipData?.service_tier, t) }}</span>
          </div>
          <div v-if="tooltipData?.price_rules" class="flex items-start justify-between gap-6" data-testid="usage-price-rules">
            <span class="shrink-0 text-gray-400">{{ t('usage.priceRules') }}</span>
            <span class="text-right font-medium text-white">{{ tooltipData.price_rules }}</span>
          </div>
          <div class="flex items-center justify-between gap-6">
            <span class="text-gray-400">{{ t('usage.rate') }}</span>
            <span class="font-semibold text-blue-400">{{ formatMultiplier(customerSnapshot?.multiplier ?? tooltipData?.rate_multiplier ?? 1) }}x</span>
          </div>
          <div class="flex items-center justify-between gap-6">
            <span class="text-gray-400">{{ t('usage.original') }}</span>
            <span class="font-medium text-white">{{ customerCostsUnavailable ? '—' : costPrefix + (customerSnapshot?.total_cost ?? tooltipData?.total_cost ?? 0).toFixed(8) }}</span>
          </div>
          <div class="flex items-center justify-between gap-6">
            <span class="text-gray-400">{{ t('usage.userBilled') }}</span>
            <span class="font-semibold text-green-400">{{ costPrefix }}{{ tooltipData?.actual_cost?.toFixed(8) || '0.00000000' }}</span>
          </div>
          <!-- Account billing (separated from user billing) -->
          <template v-if="showAccountBilling">
            <div class="flex items-center justify-between gap-6 border-t border-gray-700 pt-1.5">
              <span class="text-gray-400">{{ t('usage.accountMultiplier') }}</span>
              <span class="font-semibold text-blue-400">{{ formatMultiplier(tooltipData?.account_rate_multiplier ?? 1) }}x</span>
            </div>
            <div class="flex items-center justify-between gap-6">
              <span class="text-gray-400">{{ t('usage.accountBilled') }}</span>
              <span class="font-semibold text-green-400">
                ${{ accountBilled({
                  total_cost: tooltipData?.total_cost,
                  account_stats_cost: tooltipData?.account_stats_cost,
                  account_rate_multiplier: tooltipData?.account_rate_multiplier,
                }).toFixed(8) }}
              </span>
            </div>
          </template>
        </div>
      </div>
  </UsageDetailPopover>

  <UsageRecordDetailModal
    :show="detailModalVisible"
    :row="detailModalRow"
    :show-account-billing="showAccountBilling"
    :show-upstream-endpoint="showUpstreamEndpoint"
    :show-cache-rate="showCacheRate"
    :is-admin="isAdminView"
    :user-visible-response-model-text="detailModalRow ? userVisibleResponseModel(detailModalRow) : ''"
    @close="closeDetailModal"
    @copy-request-id="copyRequestId"
    @copy-upstream-request-id="copyUpstreamRequestId"
  />
</template>

<script setup lang="ts">
import { computed, ref, inject, onUnmounted } from 'vue'
import { useWindowSize } from '@vueuse/core'
import UsageDetailPopover from './UsageDetailPopover.vue'
import UsageRecordDetailModal from './UsageRecordDetailModal.vue'
import UsageApiKeyName from './UsageApiKeyName.vue'
import { observerUsageContext } from './observerUsageContext'
import { useI18n } from 'vue-i18n'
import { useAppStore } from '@/stores/app'
import { formatBytes, formatDateTime, formatReasoningEffort, reasoningEffortValuesEqual } from '@/utils/format'
import { formatCacheTokens, formatMultiplier } from '@/utils/formatters'
import { formatTokenPricePerMillion } from '@/utils/usagePricing'
import { getUsageServiceTierLabel } from '@/utils/usageServiceTier'
import { resolveUsageRequestType } from '@/utils/usageRequestType'
import {
  LATENCY_BAR_FROM_CLASSES,
  LATENCY_BAR_TO_CLASSES,
  LATENCY_BAR_VIA_CLASSES,
  LATENCY_TEXT_CLASSES,
  durationSeverity,
  firstTokenSeverity,
  tpsSeverity,
} from '@/utils/latencyHealth'
import { usageOutputTps } from '@/utils/usageTps'
import { formatUsageCacheRate, showUsageCacheRate, usageCacheRateParts } from '@/utils/usageCacheRate'
import {
  BILLING_MODE_TOKEN,
  getBillingModeLabel,
  getBillingModeBadgeClass,
  isImageUsage,
  getDisplayBillingMode,
  imageUnitPrice,
} from '@/utils/billingMode'
import {
  formatImageBillingSize,
  formatImageInputSize,
  formatImageOutputSize,
  formatImageSizeBreakdown,
  formatImageSizeSource,
  hasImageOutputTokens,
  textOutputTokens,
  hasImageOutputCost,
  hasImageInputTokens,
  textInputTokens,
  hasImageInputCost,
} from '@/utils/imageUsage'

function discountSaved(row: { total_cost?: number | null; discount_original_rate?: number | null; rate_multiplier?: number | null }): number {
  if (row.discount_original_rate == null) return 0
  return Math.max(0, (row.discount_original_rate - (row.rate_multiplier ?? 0)) * (row.total_cost ?? 0))
}

/** Compute the account-billed cost for display: (account_stats_cost ?? total_cost) * rate_multiplier */
function accountBilled(row: { total_cost?: number | null; account_stats_cost?: number | null; account_rate_multiplier?: number | null }): number {
  const base = row.account_stats_cost != null ? row.account_stats_cost : (row.total_cost ?? 0)
  const result = base * (row.account_rate_multiplier ?? 1)
  return Number.isNaN(result) ? 0 : result
}


import DataTable from '@/components/common/DataTable.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import IpGeoCell from '@/components/common/IpGeoCell.vue'
import Icon from '@/components/icons/Icon.vue'
import { fetchBatch, getEntry } from '@/utils/ipGeoLookup'
import { userVisibleUpstreamResponseModel } from '@/utils/upstreamResponseModel'
import { historicalAmountPrefix } from '@/utils/settlementCurrency'
import type { AdminUsageLog, CustomerCacheCostKind } from '@/types'
import { customerCostSnapshot, customerCostsUnknown, customerCachePrices, type CostComponent } from '@/utils/customerCostDetails'
import type { Column } from '@/components/common/types'

interface Props {
  data: AdminUsageLog[]
  loading?: boolean
  columns: Column[]
  serverSideSort?: boolean
  defaultSortKey?: string
  defaultSortOrder?: 'asc' | 'desc'
  showAccountBilling?: boolean
  showUpstreamEndpoint?: boolean
  /** 嵌入统一卡片内使用：去掉自身卡片外观 */
  flat?: boolean
  /** 管理端默认可见；用户端还要打开「向用户展示」。 */
  cacheRateAudience?: 'admin' | 'user'
}

const observerMode = inject(observerUsageContext, false)


const props = withDefaults(defineProps<Props>(), {
  loading: false,
  serverSideSort: false,
  defaultSortKey: '',
  defaultSortOrder: 'asc',
  showAccountBilling: true,
  showUpstreamEndpoint: true,
  flat: false,
  cacheRateAudience: 'admin'
})
const emit = defineEmits<{
  userClick: [userID: number, email?: string]
  sort: [key: string, order: 'asc' | 'desc']
  ipGeoBatchFailed: []
}>()
const { t } = useI18n()
const { width: viewportWidth } = useWindowSize()
const isMobile = computed(() => viewportWidth.value < 768)
const appStore = useAppStore()
const costPrefix = computed(() => props.cacheRateAudience === 'user' ? historicalAmountPrefix(appStore.cachedPublicSettings?.billing_settlement_currency) : '$')
const copiedRequestId = ref<string | null>(null)
const showAccountBilling = props.showAccountBilling
const showUpstreamEndpoint = props.showUpstreamEndpoint
const isAdminView = computed(() => showAccountBilling && !observerMode)
const ipGeoBatchLoading = ref(false)

// Detail modal state
const detailModalVisible = ref(false)
const detailModalRow = ref<AdminUsageLog | null>(null)
const openDetailModal = (row: AdminUsageLog) => {
  hideTooltip()
  hideTokenTooltip()
  detailModalRow.value = row
  detailModalVisible.value = true
}
const closeDetailModal = () => {
  detailModalVisible.value = false
  detailModalRow.value = null
}

// 长上下文计费 x2 徽标展示开关（公开设置，默认开启；未加载/缺失时按开启处理）
const showLongContextBadge = computed(() => appStore.cachedPublicSettings?.usage_show_long_context_badge !== false)
const showCacheRate = computed(() => showUsageCacheRate(appStore.cachedPublicSettings, props.cacheRateAudience))
const userVisibleResponseModel = (row: AdminUsageLog): string => (
  props.cacheRateAudience === 'user'
    ? userVisibleUpstreamResponseModel(appStore.cachedPublicSettings, row)
    : ''
)

const showIpGeoToolbar = computed(() => props.columns.some((col) => col.key === 'ip_address'))

const hasReasoningEffortMapping = (row: AdminUsageLog): boolean => {
  const requested = row.reasoning_effort?.trim() || ''
  const forwarded = row.upstream_reasoning_effort?.trim() || ''
  return requested !== '' && forwarded !== '' && !reasoningEffortValuesEqual(requested, forwarded)
}

const sentUpstreamModel = (row: AdminUsageLog): string => row.upstream_model?.trim() || row.model?.trim() || ''

const normalizeModelVariant = (model: string): string => model
  .trim()
  .toLowerCase()
  .replace(/-latest$/, '')
  .replace(/-\d{4}-\d{2}-\d{2}$/, '')
  .replace(/-\d{8}$/, '')

const GEMINI_THINKING_TIER_SUFFIX = /-(minimal|low|medium|high|xhigh|max|tiered)$/

const normalizeAuditModelName = (model: string): string => model.trim().toLowerCase().replace(/^models\//, '')

// Antigravity reports the base Gemini model (gemini-4-neon) for tier IDs such as
// gemini-4-neon-high. The backend no longer flags this pair; this keeps rows recorded
// before that fix classified as a variant rather than a different model.
const isGeminiThinkingTierBaseResponse = (sent: string, response: string): boolean => {
  const sentName = normalizeAuditModelName(sent)
  if (!sentName.startsWith('gemini-') || !GEMINI_THINKING_TIER_SUFFIX.test(sentName)) return false
  const base = sentName.replace(GEMINI_THINKING_TIER_SUFFIX, '')
  return base !== 'gemini' && base === normalizeAuditModelName(response)
}

const isLikelyModelVariant = (row: AdminUsageLog): boolean => {
  const sent = sentUpstreamModel(row)
  const response = row.upstream_response_model?.trim() || ''
  if (sent === '' || response === '') return false
  return normalizeModelVariant(sent) === normalizeModelVariant(response) ||
    isGeminiThinkingTierBaseResponse(sent, response)
}

const modelAuditTitle = (row: AdminUsageLog): string => [
  `${t('usage.requestedModel')}: ${row.model || '-'}`,
  `${t('usage.sentUpstreamModel')}: ${sentUpstreamModel(row) || '-'}`,
  `${t('usage.upstreamResponseModel')}: ${row.upstream_response_model || '-'}`,
].join('\n')

const currentPageIps = computed(() =>
  Array.from(new Set(props.data.map((row) => row.ip_address).filter((ip): ip is string => Boolean(ip))))
)

const pendingIpCount = computed(() => {
  if (!showIpGeoToolbar.value) return 0
  return currentPageIps.value.filter((ip) => {
    const status = getEntry(ip).status
    return status === 'idle' || status === 'error'
  }).length
})

const handleBatchFetchIpGeo = async () => {
  ipGeoBatchLoading.value = true
  try {
    const ok = await fetchBatch(currentPageIps.value)
    if (!ok) emit('ipGeoBatchFailed')
  } finally {
    ipGeoBatchLoading.value = false
  }
}

const copyIdentifier = async (value: string, copiedMessage: string) => {
  try {
    await navigator.clipboard.writeText(value)
    copiedRequestId.value = value
    appStore.showSuccess(copiedMessage)
    window.setTimeout(() => {
      if (copiedRequestId.value === value) copiedRequestId.value = null
    }, 2000)
  } catch {
    appStore.showError(t('common.copyFailed'))
  }
}

const copyRequestId = (requestId: string) => copyIdentifier(requestId, t('admin.usage.requestIdCopied'))
const copyUpstreamRequestId = (upstreamRequestId: string) =>
  copyIdentifier(upstreamRequestId, t('admin.usage.upstreamRequestIdCopied'))

// Tooltip state - cost
const tooltipVisible = ref(false)
const tooltipAnchor = ref<DOMRect | null>(null)
const tooltipData = ref<AdminUsageLog | null>(null)
const customerSnapshot = computed(() => customerCostSnapshot(tooltipData.value))
const customerCostsUnavailable = computed(() => customerCostsUnknown(tooltipData.value))
const cachePrices = computed(() => customerCachePrices(tooltipData.value))
function cachePriceLabel(kind: CustomerCacheCostKind): string {
  if (kind === 'read') return t('usage.cacheReadTokenPrice')
  if (kind === 'read_image') return t('usage.imageCacheReadTokenPrice')
  if (kind === 'write') return t('usage.cacheWriteTokenPrice')
  return t('usage.cacheWriteTTLTokenPrice', { ttl: kind.slice(6) })
}
function customerAmount(component: CostComponent): string {
  if (customerCostsUnavailable.value) return '—'
  const detail = customerSnapshot.value
  const amount = detail ? detail[component] : (tooltipData.value?.[component] ?? 0)
  return costPrefix.value + amount.toFixed(8)
}
// Fees and minimum charges of price rules belong to the request, not to its tokens.
const otherCost = computed(() => {
  const row = tooltipData.value
  if (!row || customerCostsUnavailable.value || (row.billing_mode && row.billing_mode !== BILLING_MODE_TOKEN) || isImageUsage(row)) return 0
  const { total_cost: total, ...costs } = customerSnapshot.value ?? row
  const rest = (total ?? 0) - (costs.input_cost ?? 0) - (costs.image_input_cost ?? 0) - (costs.output_cost ?? 0) - (costs.image_output_cost ?? 0)
    - (costs.cache_creation_cost ?? 0) - (costs.cache_read_cost ?? 0)
  return rest > 1e-8 ? rest : 0
})
function customerUnitPrice(component: CostComponent, tokens: number): string {
  if (customerCostsUnavailable.value) return '—'
  return formatTokenPricePerMillion(customerSnapshot.value?.[component] ?? tooltipData.value?.[component] ?? 0, tokens, { withCurrencySymbol: !!costPrefix.value })
}

// Tooltip state - token
const tokenTooltipVisible = ref(false)
const tokenTooltipAnchor = ref<DOMRect | null>(null)
const tokenTooltipData = ref<AdminUsageLog | null>(null)

const getRequestTypeLabel = (row: AdminUsageLog): string => {
  const requestType = resolveUsageRequestType(row)
  if (requestType === 'cyber') return t('usage.cyber')
  if (requestType === 'live') return t('usage.live')
  if (requestType === 'ws_v2') return t('usage.ws')
  if (requestType === 'stream') return t('usage.stream')
  if (requestType === 'sync') return t('usage.sync')
  return t('usage.unknown')
}

const getRequestTypeBadgeClass = (row: AdminUsageLog): string => {
  const requestType = resolveUsageRequestType(row)
  if (requestType === 'cyber') return 'bg-red-100 text-red-800 dark:bg-red-900 dark:text-red-200'
  if (requestType === 'live') return 'bg-emerald-100 text-emerald-800 dark:bg-emerald-900 dark:text-emerald-200'
  if (requestType === 'ws_v2') return 'bg-[#ede9fe] text-[#7c3aed] dark:bg-violet-500/20 dark:text-violet-300'
  if (requestType === 'stream') return 'bg-[#e0f0ff] text-[#2563eb] dark:bg-blue-500/20 dark:text-blue-300'
  if (requestType === 'sync') return 'bg-slate-100 text-slate-600 dark:bg-slate-700/60 dark:text-slate-200'
  return 'bg-amber-100 text-amber-800 dark:bg-amber-900 dark:text-amber-200'
}



const formatUserAgent = (ua: string): string => {
  return ua
}

// 超过 1 分钟简化为 "Xm Ys"，免去人工换算（超过 1 小时再进位为 "Xh Ym"）
const formatDuration = (ms: number | null | undefined): string => {
  if (ms == null) return '-'
  if (ms < 1000) return `${Math.round(ms)}ms`
  if (ms < 60_000) return `${(ms / 1000).toFixed(2)}s`
  const totalSec = Math.round(ms / 1000)
  if (totalSec < 3600) return `${Math.floor(totalSec / 60)}m ${totalSec % 60}s`
  return `${Math.floor(totalSec / 3600)}h ${Math.floor((totalSec % 3600) / 60)}m`
}

const uploadHint = computed(() => `${t('usage.requestBodyHint')} ${t('usage.requestUploadScale')}`)

const bodySizeText = (row: AdminUsageLog): string => {
  const bytes = row.queue_timing?.request_body_bytes
  return bytes == null ? '-' : formatBytes(bytes)
}

const bodySizeClass = (row: AdminUsageLog): string => {
  const bytes = row.queue_timing?.request_body_bytes
  if (bytes == null) return 'text-gray-400 dark:text-gray-500'
  if (bytes >= 1024 * 1024) return 'text-gray-900 dark:text-gray-100'
  return 'text-gray-900 dark:text-gray-100'
}

const uploadText = (row: AdminUsageLog): string => {
  const ms = row.queue_timing?.request_body_read_ms
  if (ms == null) return '-'
  if (ms > 0 && ms < 1) return '<1ms'
  return formatDuration(Math.round(ms))
}

const uploadClass = (row: AdminUsageLog): string => {
  const ms = row.queue_timing?.request_body_read_ms
  if (ms == null) return 'text-gray-400 dark:text-gray-500'
  if (ms >= 1000) return LATENCY_TEXT_CLASSES.critical
  return LATENCY_TEXT_CLASSES.good
}

const queueMsValue = (row: AdminUsageLog): number | null => {
  const q = row.queue_wait_ms
  return q != null && q > 0 ? q : null
}

const queueText = (row: AdminUsageLog): string => {
  const q = queueMsValue(row)
  return q == null ? '-' : formatDuration(q)
}

const queueClass = (row: AdminUsageLog): string => {
  const q = queueMsValue(row)
  if (q == null) return 'text-gray-400 dark:text-gray-500'
  if (q >= 1500) return LATENCY_TEXT_CLASSES.warn
  return 'text-gray-900 dark:text-gray-100'
}

const accountFirstTokenMs = (row: AdminUsageLog): number | null =>
  row.queue_timing?.status === 'measured' ? row.queue_timing.forward_first_token_ms : null

const formatTpsDisplay = (row: AdminUsageLog): string | null => {
  const tps = usageOutputTps(row)
  if (tps == null) return null
  return `${tps >= 100 ? Math.round(tps) : tps.toFixed(1)} tok/s`
}

const showCostCacheRatePill = (row: AdminUsageLog): boolean => {
  if (!showCacheRate.value) return false
  if (!formatUsageCacheRate(row)) return false
  // 手机端个人卡片保持精简（仅在 Token 行显示缓存量），桌面端与管理员端均展示费用下方缓存率徽标
  if (isMobile.value && props.cacheRateAudience === 'user') return false
  return true
}

const latencySegments = (row: AdminUsageLog): { uploadPct: number; queuePct: number; execPct: number } => {
  const total = durationQueueInclusive(row)
  if (total == null || total <= 0) return { uploadPct: 0, queuePct: 0, execPct: 0 }
  const up = Math.max(row.queue_timing?.request_body_read_ms ?? 0, 0)
  const q = Math.max(queueMsValue(row) ?? 0, 0)
  let uploadPct = up > 0 ? Math.max((up / total) * 100, 4) : 0
  let queuePct = q > 0 ? Math.max((q / total) * 100, 5) : 0
  if (uploadPct + queuePct > 85) {
    const scale = 85 / (uploadPct + queuePct)
    uploadPct *= scale
    queuePct *= scale
  }
  const execPct = Math.max(100 - uploadPct - queuePct, 0)
  return { uploadPct, queuePct, execPct }
}

const segmentBarTitle = (row: AdminUsageLog): string | undefined => {
  const total = durationQueueInclusive(row)
  if (total == null || total <= 0) return undefined
  const up = row.queue_timing?.request_body_read_ms
  const q = queueMsValue(row)
  const exec = Math.max(total - Math.max(up ?? 0, 0) - Math.max(q ?? 0, 0), 0)
  return `${t('usage.latencyUpload')} ${uploadText(row)} · ${t('usage.latencyQueue')} ${queueText(row)} · ${t('usage.recordDetailExecSegment')} ${formatDuration(exec)}`
}

const cacheRateTitle = (row: AdminUsageLog): string | undefined => {
  const parts = usageCacheRateParts(row)
  if (!parts) return undefined
  return t('usage.latencyCacheRateHint', {
    input: parts.input.toLocaleString(),
    read: parts.read.toLocaleString(),
    write: parts.write.toLocaleString(),
  })
}

// Persisted boundary observations account for protocol-specific legacy overlap.
// Historical rows retain their legacy values and are not claimed as measured.
const firstTokenQueueInclusive = (row: AdminUsageLog): number | null =>
  row.queue_timing?.status === 'measured' ? row.queue_timing.server_first_token_ms : row.first_token_ms
const durationQueueInclusive = (row: AdminUsageLog): number | null =>
  row.queue_timing?.status === 'measured' ? row.queue_timing.server_duration_ms : row.duration_ms

const latencySeverities = (row: AdminUsageLog) => {
  const duration = durationSeverity(durationQueueInclusive(row) ?? 0)
  const tps = usageOutputTps(row)
  const firstToken = firstTokenQueueInclusive(row)
  return {
    first: firstToken != null ? firstTokenSeverity(firstToken) : duration,
    duration,
    tps: tps != null ? tpsSeverity(tps) : duration,
  }
}

// 延迟色条三段依次对应首字/总耗时/TPS；无首字或无 TPS 的段沿用总耗时档。
const latencyBarClasses = (row: AdminUsageLog): string[] => {
  const severity = latencySeverities(row)
  return [
    'bg-gradient-to-b from-30% via-50% to-70%',
    LATENCY_BAR_FROM_CLASSES[severity.first],
    LATENCY_BAR_VIA_CLASSES[severity.duration],
    LATENCY_BAR_TO_CLASSES[severity.tps],
  ]
}

// Leave a small bridge between the trigger and the scrollable desktop popover.
let hideTimer: ReturnType<typeof setTimeout> | undefined
const cancelHide = () => { clearTimeout(hideTimer) }
const scheduleHide = (hide: () => void) => { cancelHide(); hideTimer = setTimeout(hide, 120) }
onUnmounted(cancelHide)

const hideTooltip = () => { tooltipVisible.value = false; tooltipData.value = null }
const hideTokenTooltip = () => { tokenTooltipVisible.value = false; tokenTooltipData.value = null }
const showTooltip = (event: Event, row: AdminUsageLog) => {
  cancelHide()
  hideTokenTooltip()
  tooltipAnchor.value = (event.currentTarget as HTMLElement).getBoundingClientRect()
  tooltipData.value = row
  tooltipVisible.value = true
}
const showTokenTooltip = (event: Event, row: AdminUsageLog) => {
  cancelHide()
  hideTooltip()
  tokenTooltipAnchor.value = (event.currentTarget as HTMLElement).getBoundingClientRect()
  tokenTooltipData.value = row
  tokenTooltipVisible.value = true
}
</script>

<style scoped>
/* 桌面端横向多行表格：紧凑列宽、垂直居中、避免左截断 */
.usage-table-desktop :deep(.table-wrapper th) {
  padding-top: 0.5rem;
  padding-bottom: 0.5rem;
  padding-left: 0.5rem;
  padding-right: 0.5rem;
  font-size: 11.5px;
  font-weight: 500;
  text-transform: none;
  letter-spacing: normal;
}

.usage-table-desktop :deep(.table-wrapper td) {
  padding-top: 0.6rem;
  padding-bottom: 0.6rem;
  padding-left: 0.5rem;
  padding-right: 0.5rem;
  vertical-align: middle;
}

.usage-table-desktop :deep(.table-wrapper th:first-child),
.usage-table-desktop :deep(.table-wrapper td:first-child) {
  padding-left: 0.875rem;
}

.usage-table-desktop :deep(.table-wrapper th:last-child),
.usage-table-desktop :deep(.table-wrapper td:last-child) {
  padding-right: 0.875rem;
}

/* 延迟双列（桌面 & 手机共用结构） */
.usage-latency-block {
  display: inline-flex;
  align-items: stretch;
  gap: 8px;
  text-align: left;
}

.usage-latency-desktop .usage-latency-cols {
  display: grid;
  grid-template-columns: minmax(122px, auto) minmax(118px, auto);
  column-gap: 12px;
  align-items: stretch;
}

.usage-latency-col-left,
.usage-latency-col-right {
  display: flex;
  flex-direction: column;
  justify-content: space-between;
  gap: 1.5px;
  min-width: 0;
}

.usage-latency-row {
  display: flex;
  align-items: baseline;
  justify-content: space-between;
  gap: 8px;
  line-height: 1.32;
}

.usage-latency-k {
  font-size: 11px;
  color: #9ca3af;
  white-space: nowrap;
}

:global(.dark) .usage-latency-k {
  color: #7c8496;
}

.usage-latency-v {
  font-size: 11.5px;
  font-weight: 500;
  white-space: nowrap;
  text-align: right;
}

/* 手机端独立浅边框卡片与排序栏（严格对齐参考图与 v3 预览） */
.usage-table-mobile.usage-table-flat {
  padding: 0.625rem;
  background: var(--ed-bg, #f6f5f2);
}

.usage-table-mobile :deep(.mobile-data-table) {
  display: flex;
  flex-direction: column;
  gap: 0.75rem;
}

.usage-table-mobile :deep([data-test="mobile-sort-controls"]) {
  border-radius: 14px;
  border-color: rgba(17, 24, 39, 0.10);
  padding: 0.5625rem 0.75rem;
  gap: 0.625rem;
  box-shadow: 0 1px 2px rgba(17, 24, 39, 0.03);
}

:global(.dark) .usage-table-mobile :deep([data-test="mobile-sort-controls"]) {
  border-color: rgba(255, 255, 255, 0.10);
  background: var(--ed-surface, #202228);
}

.usage-table-mobile :deep([data-test="mobile-sort-controls"] label) {
  font-size: 13px;
  font-weight: 400;
}

.usage-table-mobile :deep([data-test="mobile-sort-controls"] select) {
  height: 2.25rem;
  border-radius: 9999px;
  padding-left: 0.875rem;
  padding-right: 0.875rem;
  font-size: 14px;
  background: var(--ed-surface-subtle, #faf9f6);
}

.usage-table-mobile :deep([data-test="mobile-sort-controls"] button) {
  height: 2.25rem;
  width: 2.25rem;
  border-radius: 10px;
}

.usage-table-mobile :deep(.mobile-data-table > div:not([data-test="mobile-sort-controls"])) {
  border-radius: 14px;
  border-color: rgba(17, 24, 39, 0.10);
  padding: 0.875rem 0.9375rem;
  box-shadow: 0 1px 2px rgba(17, 24, 39, 0.03);
}

:global(.dark) .usage-table-mobile :deep(.mobile-data-table > div:not([data-test="mobile-sort-controls"])) {
  border-color: rgba(255, 255, 255, 0.10);
  background: var(--ed-surface, #202228);
}

.usage-table-mobile :deep([data-field]) {
  gap: 0.75rem;
}

.usage-table-mobile :deep([data-field] > span:first-child) {
  font-size: 13px;
  font-weight: 400;
  text-transform: none;
  letter-spacing: normal;
  color: #6b7280;
}

:global(.dark) .usage-table-mobile :deep([data-field] > span:first-child) {
  color: #9ca3af;
}

.usage-table-mobile :deep([data-field="tokens"] > span:first-child) {
  text-transform: uppercase;
}

.usage-table-mobile :deep([data-field="api_key"] .mobile-cell-value > div) {
  width: auto;
  max-width: 100%;
}

.usage-table-mobile :deep([data-field="api_key"] button) {
  text-align: right;
}

/* 手机端延迟行：左侧两字竖排 + 绿色竖线 + 双列含中间细竖线 */
.usage-table-mobile :deep([data-field="latency"]) {
  align-items: stretch;
  gap: 9px;
}

.usage-table-mobile :deep([data-field="latency"] > span:first-child) {
  width: 15px;
  max-width: 15px;
  line-height: 1.45;
  word-break: break-all;
  padding-top: 1px;
}

.usage-table-mobile :deep([data-field="latency"] .mobile-cell-value) {
  flex: 1 1 0%;
  min-width: 0;
  text-align: left;
}

.usage-latency-mobile {
  display: flex;
  width: 100%;
  min-width: 0;
  gap: 8px;
}

.usage-latency-mobile .usage-latency-cols {
  flex: 1 1 0%;
  min-width: 0;
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
}

.usage-latency-mobile .usage-latency-col-left {
  padding-right: 9px;
  border-right: 1px solid rgba(17, 24, 39, 0.08);
  gap: 3px;
}

:global(.dark) .usage-latency-mobile .usage-latency-col-left {
  border-right-color: rgba(255, 255, 255, 0.08);
}

.usage-latency-mobile .usage-latency-col-right {
  padding-left: 9px;
  gap: 3px;
}

.usage-latency-mobile .usage-latency-row {
  gap: 4px;
}

@media (max-width: 374px) {
  .usage-table-mobile :deep(.mobile-data-table > div:not([data-test="mobile-sort-controls"])) {
    padding: 0.75rem 0.6875rem;
  }

  .usage-table-mobile :deep([data-field="latency"]) {
    gap: 6px;
  }

  .usage-latency-mobile {
    gap: 6px;
  }

  .usage-latency-mobile .usage-latency-col-left {
    padding-right: 6px;
  }

  .usage-latency-mobile .usage-latency-col-right {
    padding-left: 6px;
  }

  .usage-latency-mobile .usage-latency-k {
    font-size: 10.5px;
  }

  .usage-latency-mobile .usage-latency-v {
    font-size: 11px;
  }
}
</style>
