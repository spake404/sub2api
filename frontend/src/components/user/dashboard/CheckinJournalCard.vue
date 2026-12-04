<template>
  <section class="card p-5 sm:p-6">
    <div class="mb-5 flex flex-wrap items-center justify-between gap-3">
      <div class="flex flex-wrap items-center gap-2">
        <h2 class="text-[15px] font-semibold tracking-tight">{{ t('editorial.journal.title') }}</h2>
      </div>
      <div class="flex flex-wrap items-center gap-3 text-xs text-[var(--ed-text-secondary)]">
        <time :datetime="today" class="editorial-tabular text-[var(--ed-text-muted)]">{{ displayDate }} · UTC+8</time>
        <details class="relative" @keydown.esc="closeHistory">
          <summary class="btn btn-secondary rounded-lg px-2.5 py-1 text-xs cursor-pointer list-none [&::-webkit-details-marker]:hidden">
            {{ t('editorial.journal.history') }}
          </summary>
          <div class="card absolute right-0 top-full z-20 mt-2 w-64 max-w-[78vw] p-3 text-xs">
            <p v-if="!recentRecords.length" class="py-1 text-[var(--ed-text-muted)]">{{ t('editorial.journal.emptyHistory') }}</p>
            <ul v-else class="divide-y divide-[var(--ed-border)]">
              <li v-for="(record, index) in recentRecords" :key="index" class="editorial-tabular flex items-center justify-between gap-2 py-2">
                <time :datetime="record.date">{{ record.date }}</time>
                <span class="editorial-pill rounded px-1.5 py-0.5 text-[10px]">{{ record.sourceLabel }}</span>
                <span class="font-medium text-[var(--ed-text)]">+${{ record.reward }}</span>
              </li>
            </ul>
          </div>
        </details>
      </div>
    </div>

    <div class="grid grid-cols-1 gap-5 lg:grid-cols-2">
      <div v-for="track in tracks" :key="track.type" class="editorial-panel flex min-h-[210px] min-w-0 flex-col rounded-xl p-4 sm:p-5">
        <div class="mb-3.5 flex items-center justify-between gap-2">
          <h3 class="flex items-center gap-1.5 text-sm font-semibold">
            <Icon :name="track.type === 'normal' ? 'calendar' : 'bolt'" size="sm" class="text-[var(--ed-text-muted)]" aria-hidden="true" />
            <span>{{ t(`editorial.journal.${track.type}`) }}</span>
            <span v-if="track.type === 'plus'" class="editorial-pill rounded-full px-2 py-0.5 text-[10px] font-normal">{{ t('editorial.journal.preview') }}</span>
          </h3>
          <span class="editorial-tabular text-xs text-[var(--ed-text-muted)]">{{ t('editorial.journal.days', { count: track.days, total: track.totalDays }) }}</span>
        </div>
        <ol class="flex flex-wrap items-center gap-2">
          <li
            v-for="day in track.totalDays"
            :key="day"
            :aria-label="t('editorial.journal.day', { day })"
            class="journal-tile editorial-tabular flex h-9 w-9 items-center justify-center rounded-lg border text-xs font-semibold"
            :class="{
              'journal-tile-complete': day <= track.days,
              'journal-tile-pending': day > track.days && day < track.totalDays,
              'journal-tile-gift': day === track.totalDays && day > track.days,
              'journal-tile-stamp': track.type === 'normal' && stampedDay === day
            }"
          >
            <Icon v-if="day === track.totalDays && track.totalDays > 1" name="gift" size="sm" aria-hidden="true" />
            <template v-else>{{ day }}</template>
          </li>
        </ol>

        <div v-if="track.type === 'normal'" class="relative flex flex-1 flex-col justify-center py-4">
          <Transition name="reward-float">
            <span
              v-if="floatingReward"
              class="journal-reward-float editorial-tabular pointer-events-none absolute left-1/2 top-0 z-10 -translate-x-1/2 rounded-full px-2.5 py-0.5 text-xs font-semibold"
            >
              +${{ floatingReward }}
            </span>
          </Transition>

          <div
            v-if="statusLoadError"
            class="flex flex-col items-center gap-2 text-center"
          >
            <p class="text-xs text-[var(--ed-text-secondary)]">{{ t('editorial.journal.loadFailed') }}</p>
            <button
              type="button"
              class="btn btn-secondary rounded-full px-4 py-1.5 text-xs font-medium"
              :disabled="statusLoading"
              @click="loadCheckinStatus"
            >
              {{ t('editorial.journal.retry') }}
            </button>
          </div>
          <div
            v-else-if="checkedToday"
            class="journal-checked-pill editorial-tabular flex w-full items-center justify-center gap-1.5 rounded-full py-2.5 text-sm font-medium"
            :class="{ 'journal-checked-pop': justCheckedIn }"
          >
            <svg class="h-4 w-4 shrink-0" viewBox="0 0 20 20" fill="none" stroke="currentColor" stroke-width="1.8" aria-hidden="true">
              <circle cx="10" cy="10" r="7.5" />
              <path d="M6.8 10.2l2.2 2.2 4.3-4.6" stroke-linecap="round" stroke-linejoin="round" />
            </svg>
            <span>{{ checkedBadgeText }}</span>
          </div>
          <button
            v-else
            type="button"
            class="btn btn-primary w-full rounded-full py-2.5 text-sm font-medium"
            :disabled="submitting || !canCheckin"
            @click="handleCheckin"
          >
            {{ submitting ? t('editorial.journal.checkingIn') : !backendEnabled ? t('editorial.journal.disabled') : t('editorial.journal.checkin') }}
          </button>
          <p v-if="!checkedToday && ineligibleReason" class="mt-1.5 text-center text-[11px] text-[var(--ed-text-muted)]">
            {{ ineligibleReason }}
          </p>
        </div>
        <div v-else class="space-y-2 py-4 text-xs">
          <div class="flex flex-wrap justify-between gap-1">
            <span class="text-[var(--ed-text-secondary)]">{{ t('editorial.journal.todayUsage') }}</span>
            <span class="editorial-tabular font-medium">{{ todayTokens === null ? '—' : formatCompactTokens(todayTokens) }} <span class="font-normal text-[var(--ed-text-muted)]">/ {{ formatCompactTokens(target) }} Token</span></span>
          </div>
          <progress class="journal-progress block h-1.5 w-full" :aria-label="t('editorial.journal.todayUsage')" :value="todayTokens ?? undefined" :max="target" />
          <p v-if="todayTokens !== null" class="text-[11px] text-[var(--ed-text-muted)]">{{ remaining ? t('editorial.journal.remaining', { tokens: formatCompactTokens(remaining) }) : t('editorial.journal.reached') }}</p>
        </div>

        <dl class="mt-auto flex flex-wrap gap-x-8 gap-y-2 border-t border-[var(--ed-border)] pt-3 text-xs">
          <div v-for="reward in track.rewards" :key="reward.label">
            <dt class="text-[11px] text-[var(--ed-text-muted)]">{{ t(`editorial.journal.${reward.label}`, { total: track.totalDays }) }}</dt>
            <dd class="editorial-tabular mt-1 font-semibold">${{ reward.value }}</dd>
          </div>
        </dl>
      </div>
    </div>
  </section>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { checkinAPI, type WebCheckinStatus } from '@/api/checkin'
import { useAppStore, useAuthStore } from '@/stores'
import { useWorkbenchPreferences, workbenchDate } from '@/composables/useWorkbenchPreferences'

const props = defineProps<{ todayTokens: number | null }>()
const { t, locale } = useI18n()
const appStore = useAppStore()
const authStore = useAuthStore()
const { checkin } = useWorkbenchPreferences()

const today = ref(workbenchDate())
const target = 100_000_000
const backendStatus = ref<WebCheckinStatus | null>(null)
const statusLoading = ref(false)
const statusLoadError = ref(false)
const submitting = ref(false)
const stampedDay = ref<number | null>(null)
const justCheckedIn = ref(false)
const floatingReward = ref('')

const remaining = computed(() => Math.max(0, target - (props.todayTokens ?? 0)))
const backendEnabled = computed(() => backendStatus.value ? backendStatus.value.enabled : true)
const ineligibleReason = computed(() => backendStatus.value?.ineligible_reason || '')
const canCheckin = computed(() => {
  if (!backendStatus.value || statusLoading.value || statusLoadError.value) {
    return false
  }
  return backendStatus.value.enabled && backendStatus.value.eligible
})

const normalCycleDays = computed(() => Math.max(1, backendStatus.value?.cycle_days || 7))

const normalDays = computed(() => {
  if (backendStatus.value) {
    return Math.max(0, Math.min(normalCycleDays.value, backendStatus.value.streak_days || 0))
  }
  return 0
})

const checkedToday = computed(() => {
  if (!backendStatus.value) return false
  if (backendStatus.value.today_date && backendStatus.value.today_date !== today.value) return false
  return backendStatus.value.checked_today
})

const todayReward = computed(() => {
  if (backendStatus.value) return backendStatus.value.today_reward || 0
  return 0
})

function formatRewardAmount(amount: number): string {
  if (!Number.isFinite(amount) || amount <= 0) return '0.00'
  if (amount < 0.01) return Number(amount.toFixed(4)).toString()
  return amount.toFixed(2)
}

const checkedBadgeText = computed(() => {
  if (todayReward.value > 0) {
    return t('editorial.journal.checkedWithReward', { amount: formatRewardAmount(todayReward.value) })
  }
  return t('editorial.journal.checked')
})

const recentRecords = computed(() => {
  if (backendStatus.value) {
    return (backendStatus.value.recent_records || []).slice(0, 7).map(record => ({
      date: record.date,
      reward: formatRewardAmount(record.amount),
      sourceLabel: record.source === 'qqbot' ? t('editorial.journal.sourceQQ') : t('editorial.journal.sourceWeb')
    }))
  }
  return []
})

const displayDate = computed(() => new Intl.DateTimeFormat(locale.value, {
  month: 'long', day: 'numeric', weekday: 'short', timeZone: 'Asia/Shanghai'
}).format(new Date(`${today.value}T00:00:00+08:00`)))

function formatRange(min: number, max: number): string {
  if (min <= 0 && max <= 0) return '0.00'
  if (Math.abs(min - max) < 1e-9) return formatRewardAmount(min)
  return `${formatRewardAmount(min)}–${formatRewardAmount(max)}`
}

const tracks = computed(() => {
  const status = backendStatus.value
  const dailyRange = status ? formatRange(status.min_amount, status.max_amount) : '—'
  const streakRange = status ? formatRange(status.streak_min_amount, status.streak_max_amount) : '—'
  const normalRewards = normalCycleDays.value > 1
    ? [{ label: 'dailyReward', value: dailyRange }, { label: 'fullReward', value: streakRange }]
    : [{ label: 'dailyReward', value: dailyRange }]
  return [
    { type: 'normal', days: normalDays.value, totalDays: normalCycleDays.value, rewards: normalRewards },
    { type: 'plus', days: checkin.plusDays, totalDays: 7, rewards: [{ label: 'dailyReward', value: '0.10–1.00' }, { label: 'fullReward', value: '1.00–5.00' }] }
  ]
})

let animationTimer: ReturnType<typeof setTimeout> | undefined
function triggerCheckinAnimation(dayNumber: number, rewardAmount: number) {
  clearTimeout(animationTimer)
  stampedDay.value = dayNumber
  justCheckedIn.value = true
  floatingReward.value = rewardAmount > 0 ? formatRewardAmount(rewardAmount) : ''
  animationTimer = setTimeout(() => {
    stampedDay.value = null
    justCheckedIn.value = false
    floatingReward.value = ''
  }, 1600)
}

async function loadCheckinStatus() {
  statusLoading.value = true
  statusLoadError.value = false
  try {
    const data = await checkinAPI.getStatus()
    if (data && typeof data.checked_today === 'boolean') {
      backendStatus.value = data
      if (data.today_date) today.value = data.today_date
      return
    }
    statusLoadError.value = true
  } catch {
    statusLoadError.value = true
  } finally {
    statusLoading.value = false
  }
}

async function handleCheckin() {
  if (submitting.value || checkedToday.value || !canCheckin.value) return

  submitting.value = true
  try {
    const result = await checkinAPI.performCheckin()
    if (result.status) {
      backendStatus.value = result.status
      if (result.status.today_date) today.value = result.status.today_date
    }
    if (result.already_checked_in) {
      appStore.showInfo(result.message || t('editorial.journal.alreadyCheckedIn'))
    } else {
      const reward = result.reward_amount || 0
      const bonus = result.bonus_amount || 0
      triggerCheckinAnimation(normalDays.value, reward + bonus)
      if (bonus > 0) {
        appStore.showSuccess(t('editorial.journal.checkinBonus', { amount: formatRewardAmount(reward + bonus), bonus: formatRewardAmount(bonus) }))
      } else {
        appStore.showSuccess(t('editorial.journal.checkinSuccess', { amount: formatRewardAmount(reward) }))
      }
      await authStore.refreshUser().catch(() => undefined)
    }
  } catch (error: any) {
    const message = error?.response?.data?.message || error?.message || t('editorial.journal.disabled')
    appStore.showError(message)
  } finally {
    submitting.value = false
  }
}

function formatCompactTokens(tokens: number) {
  if (locale.value.startsWith('zh')) {
    if (tokens >= 100_000_000) return `${+(tokens / 100_000_000).toFixed(1)}亿`
    if (tokens >= 10_000) return `${+(tokens / 10_000).toFixed(1)}万`
    return tokens.toLocaleString(locale.value)
  }
  if (tokens >= 1_000_000) return `${+(tokens / 1_000_000).toFixed(1)}M`
  if (tokens >= 1_000) return `${+(tokens / 1_000).toFixed(1)}K`
  return tokens.toLocaleString(locale.value)
}

function closeHistory(event: KeyboardEvent) {
  const details = event.currentTarget as HTMLDetailsElement
  details.open = false
  details.querySelector('summary')?.focus()
}

let clock: ReturnType<typeof setInterval> | undefined
const updateDate = () => {
  const next = workbenchDate()
  if (next !== today.value) {
    today.value = next
    void loadCheckinStatus()
  }
}
onMounted(() => {
  void loadCheckinStatus()
  clock = setInterval(updateDate, 1000)
  window.addEventListener('focus', updateDate)
})
onUnmounted(() => {
  clearInterval(clock)
  clearTimeout(animationTimer)
  window.removeEventListener('focus', updateDate)
})
</script>

<style scoped>
.journal-tile {
  background: var(--ed-surface);
  border-color: var(--ed-border);
  color: var(--ed-text-secondary);
  transition: transform 220ms cubic-bezier(0.22, 1, 0.36, 1), background-color 220ms ease, border-color 220ms ease;
}
.journal-tile-pending {
  border-style: dashed;
  border-color: var(--ed-border-strong);
  color: var(--ed-text-muted);
}
.journal-tile-gift {
  border-style: dashed;
  border-color: rgba(186, 146, 78, 0.55);
  color: #a67c37;
}
.journal-tile-complete {
  background: #475b74;
  border-color: #36475c;
  color: #fff;
  box-shadow: inset 0 0 0 2px rgba(255, 255, 255, 0.22), 0 1px 3px rgba(17, 24, 39, 0.14);
}
.journal-tile-stamp {
  animation: tile-stamp-pop 520ms cubic-bezier(0.22, 1, 0.36, 1);
}
.journal-checked-pill {
  background: #e7f3ee;
  color: #326455;
  border: 1px solid rgba(50, 100, 85, 0.14);
}
:global(.dark) .journal-checked-pill {
  background: rgba(16, 185, 129, 0.14);
  color: #6ee7b7;
  border-color: rgba(110, 231, 183, 0.2);
}
.journal-checked-pop {
  animation: checked-pill-in 380ms cubic-bezier(0.22, 1, 0.36, 1);
}
.journal-reward-float {
  background: #326455;
  color: #fff;
  box-shadow: 0 4px 12px rgba(50, 100, 85, 0.28);
}
.reward-float-enter-active {
  animation: reward-rise 1.4s cubic-bezier(0.16, 1, 0.3, 1) forwards;
}
.reward-float-leave-active {
  transition: opacity 200ms ease;
}
.reward-float-leave-to {
  opacity: 0;
}
@keyframes tile-stamp-pop {
  0% { transform: scale(1.32) rotate(-6deg); opacity: 0.7; }
  55% { transform: scale(0.92) rotate(2deg); opacity: 1; }
  100% { transform: scale(1) rotate(0deg); }
}
@keyframes checked-pill-in {
  0% { transform: scale(0.96); opacity: 0.7; }
  100% { transform: scale(1); opacity: 1; }
}
@keyframes reward-rise {
  0% { transform: translate(-50%, 10px) scale(0.85); opacity: 0; }
  20% { transform: translate(-50%, -6px) scale(1.06); opacity: 1; }
  75% { transform: translate(-50%, -18px) scale(1); opacity: 1; }
  100% { transform: translate(-50%, -26px) scale(0.96); opacity: 0; }
}
.journal-progress { appearance: none; border-radius: 9999px; background: var(--ed-surface-muted); overflow: hidden; }
.journal-progress::-webkit-progress-bar { background: var(--ed-surface-muted); }
.journal-progress::-webkit-progress-value { background: var(--ed-ink); border-radius: 9999px; }
.journal-progress::-moz-progress-bar { background: var(--ed-ink); border-radius: 9999px; }
</style>
