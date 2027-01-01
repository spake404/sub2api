<template>
  <div class="grid grid-cols-1 gap-5" :class="columns">
    <section v-if="prefs.webChatCardEnabled && !props.builtinChat" class="card flex min-h-[340px] min-w-0 flex-col gap-4 p-5 sm:p-6">
      <div class="flex flex-wrap items-baseline justify-between gap-2">
        <h2 class="text-[15px] font-semibold tracking-tight">{{ t('editorial.promo.chat') }}</h2>
        <a v-if="clientDownloadUrl" class="promo-link" :href="clientDownloadUrl" target="_blank" rel="noopener noreferrer">{{ t('editorial.promo.download') }}</a>
        <button v-else type="button" class="promo-link" @click="appStore.showInfo(t('editorial.promo.downloadUnavailable'))">{{ t('editorial.promo.download') }}</button>
      </div>
      <div class="flex flex-1 flex-col justify-center gap-3 px-2 py-3" aria-hidden="true">
        <div class="chat-step-prompt ml-auto flex items-center gap-1.5">
          <span class="rounded-full bg-[#475b74] px-3 py-1.5 text-xs text-white shadow-sm">{{ t('editorial.promo.chatSample') }}</span>
          <span class="inline-flex h-6 w-6 shrink-0 items-center justify-center rounded-full bg-[var(--ed-surface-muted)] text-[10px] font-semibold text-[var(--ed-text-secondary)]">AI</span>
        </div>
        <div class="chat-step-reply w-4/5 space-y-2 rounded-xl border border-[var(--ed-border)] bg-[var(--ed-surface-subtle)] p-3 text-xs text-[var(--ed-text-secondary)]">
          <div class="flex items-center gap-1.5">
            <span class="inline-flex items-center gap-0.5">
              <span class="chat-typing-dot chat-typing-dot-1 h-1.5 w-1.5 rounded-full bg-[var(--ed-ink)]"></span>
              <span class="chat-typing-dot chat-typing-dot-2 h-1.5 w-1.5 rounded-full bg-[var(--ed-ink)]"></span>
              <span class="chat-typing-dot chat-typing-dot-3 h-1.5 w-1.5 rounded-full bg-[var(--ed-ink)]"></span>
            </span>
            <span>{{ t('editorial.promo.chatGenerating') }}</span>
          </div>
          <div class="chat-step-ready relative flex items-center gap-2 overflow-hidden rounded-lg bg-[var(--ed-surface)] px-2.5 py-1.5 text-[var(--ed-text)] shadow-sm">
            <Icon name="document" size="xs" class="text-[var(--ed-ink)]" />
            <span class="font-medium">{{ t('editorial.promo.chatReady') }}</span>
          </div>
        </div>
      </div>
      <button type="button" class="btn btn-secondary w-full rounded-lg py-2.5 text-xs font-medium" @click="openPromo(prefs.webChatUrl, 'chatUnavailable')">{{ t('editorial.promo.start') }}</button>
    </section>

    <section v-if="prefs.videoCardEnabled" class="card flex min-h-[340px] min-w-0 flex-col gap-4 p-5 sm:p-6">
      <div class="flex flex-wrap items-baseline justify-between gap-2">
        <h2 class="text-[15px] font-semibold tracking-tight">{{ t('editorial.promo.video') }}</h2>
        <RouterLink v-if="plansLink" class="promo-link" :to="plansLink">{{ t('editorial.promo.pricing') }}</RouterLink>
      </div>
      <div class="flex flex-1 flex-col justify-center gap-3.5 px-1 py-2">
        <span class="video-step-prompt mx-auto w-fit rounded-full bg-[#3f5570] px-3 py-1.5 text-xs text-white shadow-sm">{{ t('editorial.promo.prompt') }}</span>
        <div class="grid grid-cols-3 gap-2.5" aria-hidden="true">
          <div v-for="frame in 3" :key="frame" class="flex flex-col gap-1.5" :class="`video-step-frame-${frame}`">
            <div class="story-frame relative h-16 overflow-hidden rounded-lg" :class="`story-frame-${frame}`"></div>
            <span class="editorial-tabular text-[10px] text-[var(--ed-text-muted)]">0{{ frame }}</span>
          </div>
        </div>
        <div class="video-step-player editorial-tabular flex items-center gap-2.5 text-xs text-[var(--ed-text-secondary)]">
          <span class="video-play-btn inline-flex h-5 w-5 shrink-0 items-center justify-center rounded-full bg-[var(--ed-ink)] text-[9px] text-white">▶</span>
          <span class="shrink-0 text-[var(--ed-text-muted)]">{{ t('editorial.promo.playback') }}</span>
          <span class="relative h-1.5 flex-1 rounded-full bg-[var(--ed-surface-muted)]" aria-hidden="true">
            <span class="video-progress-bar relative block h-full rounded-full bg-[var(--ed-ink)]">
              <span class="video-progress-head absolute -right-1 top-1/2 h-2.5 w-2.5 -translate-y-1/2 rounded-full bg-[var(--ed-ink)]"></span>
            </span>
          </span>
        </div>
      </div>
      <button type="button" class="btn btn-secondary w-full rounded-lg py-2.5 text-xs font-medium" @click="openPromo(prefs.videoStudioUrl, 'videoUnavailable')">{{ t('editorial.promo.create') }}</button>
    </section>

    <section class="card flex min-h-[340px] min-w-0 flex-col gap-4 p-5 sm:p-6">
      <div class="flex flex-wrap items-center justify-between gap-2">
        <h2 class="text-[15px] font-semibold tracking-tight">{{ t('editorial.promo.quota') }}</h2>
        <div class="editorial-pill inline-flex rounded-full p-0.5 text-xs" role="group" :aria-label="t('editorial.promo.quota')">
          <button v-for="mode in modes" :key="mode" type="button" class="editorial-segment rounded-full px-2 py-1" :aria-pressed="mode === quotaMode" @click="quotaMode = mode">
            {{ t(`editorial.promo.${mode}`) }}
          </button>
        </div>
      </div>
      <div v-if="quotaRows.length" class="editorial-panel flex-1 overflow-hidden rounded-xl px-3 py-1">
        <dl class="divide-y divide-[var(--ed-border)]">
          <div v-for="row in quotaRows" :key="row.key" class="py-2">
            <dt class="truncate text-xs font-medium" :title="row.label">{{ row.label }}</dt>
            <dd class="mt-1 grid gap-1 text-xs text-[var(--ed-text-secondary)]">
              <span v-for="window in row.windows" :key="window.period" class="editorial-tabular flex flex-wrap justify-between gap-x-2">
                <span>{{ t(`dashboard.platformQuota.${window.period}`) }}</span>
                <span>{{ window.limit === 0 ? t('dashboard.platformQuota.disabled') : formatQuota(window.usage, window.limit) }}</span>
              </span>
            </dd>
          </div>
        </dl>
      </div>
      <div v-else class="editorial-panel flex flex-1 flex-col items-center justify-center gap-2.5 rounded-xl border-dashed px-6 text-center text-sm text-[var(--ed-text-secondary)]">
        <LoadingSpinner v-if="quotaLoading" size="sm" />
        <template v-else>
          <p class="font-medium text-[var(--ed-text)]">{{ t('editorial.promo.empty') }}</p>
          <RouterLink v-if="plansLink" class="promo-link" :to="plansLink">{{ t('editorial.promo.subscriptions') }}</RouterLink>
        </template>
      </div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import LoadingSpinner from '@/components/common/LoadingSpinner.vue'
import { useWorkbenchPreferences } from '@/composables/useWorkbenchPreferences'
import { useAppStore, useSubscriptionStore } from '@/stores'
import type { PlatformQuotaItem } from '@/types'
import { sanitizeUrl } from '@/utils/url'

const props = defineProps<{ builtinChat?: boolean; platformQuotas: PlatformQuotaItem[] | null; plansLink: string | null }>()
const { t, locale } = useI18n()
const appStore = useAppStore()
const subscriptionStore = useSubscriptionStore()
const { prefs } = useWorkbenchPreferences()
const clientDownloadUrl = sanitizeUrl(import.meta.env.VITE_WEBCHAT_CLIENT_DOWNLOAD_URL || '')
const modes = ['webChat', 'api'] as const
const quotaMode = ref<(typeof modes)[number]>('api')
const periods = ['daily', 'weekly', 'monthly'] as const
const columns = computed(() => {
  const enabled = Number(prefs.webChatCardEnabled && !props.builtinChat) + Number(prefs.videoCardEnabled)
  return enabled === 2 ? 'lg:grid-cols-3' : enabled === 1 ? 'lg:grid-cols-2' : ''
})

const quotaRows = computed(() => {
  if (quotaMode.value === 'api' && props.platformQuotas?.length) {
    return props.platformQuotas.map(quota => ({
      key: quota.platform, label: quota.platform,
      windows: periods.map(period => ({ period, usage: quota[`${period}_usage_usd`], limit: quota[`${period}_limit_usd`] }))
    }))
  }

  const active = Array.isArray(subscriptionStore.activeSubscriptions) ? subscriptionStore.activeSubscriptions : []
  return active.map(subscription => ({
    key: subscription.id, label: subscription.group?.name || `#${subscription.group_id}`,
    windows: periods.map(period => ({
      period, usage: subscription[`${period}_usage_usd`], limit: subscription.group?.[`${period}_limit_usd`] ?? null
    }))
  }))
})
const quotaLoading = computed(() => subscriptionStore.loading || (quotaMode.value === 'api' && props.platformQuotas === null))

function formatQuota(usage: number, limit: number | null) {
  const money = new Intl.NumberFormat(locale.value, { style: 'currency', currency: 'USD' })
  return limit === null ? money.format(usage) : `${money.format(usage)} / ${money.format(limit)}`
}

function openPromo(value: string, unavailable: 'chatUnavailable' | 'videoUnavailable') {
  const url = sanitizeUrl(value, { allowRelative: true })
  if (url) window.open(url, '_blank', 'noopener,noreferrer')
  else appStore.showInfo(t(`editorial.promo.${unavailable}`))
}
</script>

<style scoped>
.promo-link { font-size: 0.75rem; color: var(--ed-text-secondary); }
.promo-link:hover { text-decoration: underline; }
.chat-preview { background: radial-gradient(ellipse at center, var(--ed-ink-soft), transparent 74%), var(--ed-surface-subtle); }
.chat-bubble { background: var(--ed-surface); color: var(--ed-ink); border: 1px solid var(--ed-border); box-shadow: var(--ed-card-shadow); }
.chat-bubble-reply { margin-left: -0.5rem; background: var(--ed-ink); color: #fff; }
.story-frame { background: radial-gradient(circle at var(--sun, 60%) var(--height, 35%), #ffe5ad 0 9%, transparent 10%), linear-gradient(170deg, #797486, #c18483 42%, #edb481 69%, #70556a); }
.story-frame::after { content: ''; position: absolute; inset: 42% 0 0; background: #3e4557; clip-path: polygon(0 55%, 27% 14%, 48% 50%, 72% 30%, 100% 70%, 100% 100%, 0 100%); }
.story-frame-2 { --sun: 46%; --height: 49%; }
.story-frame-3 { --sun: 70%; --height: 60%; }
.story-frame-2::after { transform: scaleX(-1); }
.story-frame-3::after { transform: translateY(5px); }

.chat-step-prompt { animation: chat-prompt-spring 6.2s cubic-bezier(0.22, 1, 0.36, 1) infinite; transform-origin: right bottom; }
.chat-step-reply { animation: chat-reply-spring 6.2s cubic-bezier(0.22, 1, 0.36, 1) infinite; transform-origin: left top; }
.chat-step-ready { animation: chat-ready-spring 6.2s cubic-bezier(0.22, 1, 0.36, 1) infinite; transform-origin: left center; }
.chat-step-ready::after {
  content: '';
  position: absolute;
  inset: 0;
  background: linear-gradient(105deg, transparent 25%, rgba(255, 255, 255, 0.65) 50%, transparent 75%);
  animation: card-shimmer 6.2s ease-in-out infinite;
  pointer-events: none;
}
.chat-typing-dot { animation: typing-bounce 1.05s ease-in-out infinite; }
.chat-typing-dot-2 { animation-delay: 0.16s; }
.chat-typing-dot-3 { animation-delay: 0.32s; }

.video-step-prompt { animation: video-prompt-spring 6.8s cubic-bezier(0.22, 1, 0.36, 1) infinite; transform-origin: center bottom; }
.video-step-frame-1 { animation: video-frame-1-spring 6.8s cubic-bezier(0.22, 1, 0.36, 1) infinite; transform-origin: center bottom; }
.video-step-frame-2 { animation: video-frame-2-spring 6.8s cubic-bezier(0.22, 1, 0.36, 1) infinite; transform-origin: center bottom; }
.video-step-frame-3 { animation: video-frame-3-spring 6.8s cubic-bezier(0.22, 1, 0.36, 1) infinite; transform-origin: center bottom; }
.video-step-player { animation: video-player-spring 6.8s cubic-bezier(0.22, 1, 0.36, 1) infinite; }
.video-progress-bar { animation: video-progress-cycle 6.8s linear infinite; }
.video-progress-head { box-shadow: 0 0 0 3px var(--ed-ink-soft); }
.video-play-btn { animation: play-beat 1.3s ease-in-out infinite; }

@keyframes chat-prompt-spring {
  0%, 3% { opacity: 0; transform: translateY(18px) scale(0.72); }
  9% { opacity: 1; transform: translateY(-4px) scale(1.06); }
  13% { transform: translateY(1px) scale(0.985); }
  17%, 88% { opacity: 1; transform: translateY(0) scale(1); }
  95%, 100% { opacity: 0; transform: translateY(-6px) scale(0.95); }
}
@keyframes chat-reply-spring {
  0%, 15% { opacity: 0; transform: translateY(16px) scale(0.84); }
  22% { opacity: 1; transform: translateY(-3px) scale(1.03); }
  26%, 88% { opacity: 1; transform: translateY(0) scale(1); }
  95%, 100% { opacity: 0; transform: translateY(-5px) scale(0.96); }
}
@keyframes chat-ready-spring {
  0%, 40% { opacity: 0; transform: translateY(12px) scale(0.78); }
  47% { opacity: 1; transform: translateY(-3px) scale(1.05); }
  51% { transform: translateY(1px) scale(0.99); }
  55%, 88% { opacity: 1; transform: translateY(0) scale(1); }
  95%, 100% { opacity: 0; transform: translateY(-3px) scale(0.96); }
}
@keyframes card-shimmer {
  0%, 48% { transform: translateX(-130%); opacity: 0; }
  52% { opacity: 1; }
  64% { transform: translateX(130%); opacity: 0; }
  100% { transform: translateX(130%); opacity: 0; }
}
@keyframes typing-bounce {
  0%, 60%, 100% { transform: translateY(0); opacity: 0.45; }
  30% { transform: translateY(-3.5px); opacity: 1; }
}

@keyframes video-prompt-spring {
  0%, 3% { opacity: 0; transform: translateY(16px) scale(0.72); }
  9% { opacity: 1; transform: translateY(-4px) scale(1.07); }
  13% { transform: translateY(1px) scale(0.985); }
  17%, 89% { opacity: 1; transform: translateY(0) scale(1); }
  96%, 100% { opacity: 0; transform: translateY(-6px) scale(0.95); }
}
@keyframes video-frame-1-spring {
  0%, 11% { opacity: 0; transform: translateY(22px) scale(0.7) rotate(-4deg); }
  18% { opacity: 1; transform: translateY(-5px) scale(1.07) rotate(1deg); }
  22%, 44% { opacity: 1; transform: translateY(0) scale(1) rotate(0deg); }
  49%, 56% { opacity: 1; transform: translateY(-4px) scale(1.04) rotate(0deg); filter: brightness(1.08); }
  60%, 89% { opacity: 1; transform: translateY(0) scale(1) rotate(0deg); filter: brightness(1); }
  96%, 100% { opacity: 0; transform: translateY(-4px) scale(0.94); }
}
@keyframes video-frame-2-spring {
  0%, 19% { opacity: 0; transform: translateY(22px) scale(0.7) rotate(-3deg); }
  26% { opacity: 1; transform: translateY(-5px) scale(1.07) rotate(1deg); }
  30%, 58% { opacity: 1; transform: translateY(0) scale(1) rotate(0deg); }
  63%, 70% { opacity: 1; transform: translateY(-4px) scale(1.04) rotate(0deg); filter: brightness(1.08); }
  74%, 89% { opacity: 1; transform: translateY(0) scale(1) rotate(0deg); filter: brightness(1); }
  96%, 100% { opacity: 0; transform: translateY(-4px) scale(0.94); }
}
@keyframes video-frame-3-spring {
  0%, 27% { opacity: 0; transform: translateY(22px) scale(0.7) rotate(-3deg); }
  34% { opacity: 1; transform: translateY(-5px) scale(1.07) rotate(1deg); }
  38%, 72% { opacity: 1; transform: translateY(0) scale(1) rotate(0deg); }
  77%, 85% { opacity: 1; transform: translateY(-4px) scale(1.04) rotate(0deg); filter: brightness(1.08); }
  89% { opacity: 1; transform: translateY(0) scale(1) rotate(0deg); filter: brightness(1); }
  96%, 100% { opacity: 0; transform: translateY(-4px) scale(0.94); }
}
@keyframes video-player-spring {
  0%, 37% { opacity: 0; transform: translateY(12px) scale(0.92); }
  43% { opacity: 1; transform: translateY(-2px) scale(1.02); }
  46%, 89% { opacity: 1; transform: translateY(0) scale(1); }
  96%, 100% { opacity: 0; transform: translateY(-3px) scale(0.96); }
}
@keyframes video-progress-cycle {
  0%, 45% { width: 0%; }
  86%, 100% { width: 100%; }
}
@keyframes play-beat {
  0%, 100% { transform: scale(1); }
  45% { transform: scale(1.12); }
}

@media (prefers-reduced-motion: reduce) {
  .chat-step-prompt,
  .chat-step-reply,
  .chat-step-ready,
  .chat-step-ready::after,
  .chat-typing-dot,
  .video-step-prompt,
  .video-step-frame-1,
  .video-step-frame-2,
  .video-step-frame-3,
  .video-step-player,
  .video-progress-bar,
  .video-play-btn {
    animation: none;
  }
  .video-progress-bar { width: 60%; }
}
</style>
