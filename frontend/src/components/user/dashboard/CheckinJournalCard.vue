<template>
  <div v-if="activities.length" class="relative">
    <button
      v-if="showArrows"
      type="button"
      class="btn btn-secondary absolute -left-3 top-1/2 z-10 grid h-8 w-8 -translate-y-1/2 place-items-center rounded-full bg-[var(--ed-surface)] p-0 shadow-sm sm:-left-5 sm:h-10 sm:w-10 min-[1440px]:-left-14"
      :aria-label="t('editorial.journal.previousActivity')"
      @click="move(-1)"
    >
      <Icon name="chevronLeft" size="sm" aria-hidden="true" />
    </button>

    <section class="card relative p-4 sm:p-6">
      <!-- Holly Leaves & Triple Berries Festive Corner Ornament -->
      <span
        v-if="showHatsAndBadges"
        class="pointer-events-none absolute -right-1.5 -top-2 z-10 select-none"
        aria-hidden="true"
      >
        <svg viewBox="0 0 36 30" class="h-7 w-8 drop-shadow-[0_2px_3px_rgba(15,23,42,0.18)]" fill="none">
          <path d="M17 15C11 9 4 10 2 16C7 17.5 11 21 16.5 18Z" fill="#15803d" stroke="#14532d" stroke-width="0.9" />
          <path d="M19 15C25 8.5 32 10 34.5 15.8C29.5 17.8 25 21.2 19.5 18Z" fill="#16a34a" stroke="#14532d" stroke-width="0.9" />
          <path d="M18 14C15 7 18 2 22 2.5C22.8 7 21 11 18 14Z" fill="#15803d" stroke="#14532d" stroke-width="0.8" />
          <circle cx="15.8" cy="17.2" r="3.1" fill="#e11d48" />
          <circle cx="20.4" cy="17.0" r="3.0" fill="#be123c" />
          <circle cx="18.1" cy="13.6" r="3.2" fill="#f43f5e" />
          <circle cx="17.2" cy="12.7" r="0.95" fill="rgba(255,255,255,0.8)" />
        </svg>
      </span>
      <div class="mb-5 flex flex-wrap items-center justify-between gap-3">
        <div class="flex flex-wrap items-center gap-2">
          <h2 class="text-[15px] font-semibold tracking-tight">{{ t('editorial.journal.title') }}</h2>
          <span
            v-if="showHatsAndBadges"
            class="inline-flex items-center gap-1 rounded-full bg-rose-50 px-2 py-0.5 text-[11px] font-medium text-rose-700 dark:bg-rose-950/40 dark:text-rose-300"
          >
            🎁 第7天圣诞礼盒加赠
          </span>
        </div>
        <div class="flex flex-wrap items-center gap-3 text-xs text-[var(--ed-text-secondary)]">
          <time :datetime="today" class="editorial-tabular text-[var(--ed-text-muted)]">{{ displayDate }} · UTC+8</time>
          <details v-if="hasCheckin" class="relative" @keydown.esc="closeHistory">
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

      <div class="overflow-hidden">
        <div
          :key="slideKey"
          class="grid min-w-0 grid-cols-1 gap-3 sm:gap-5"
          :class="[{ 'lg:grid-cols-2': pageSize === 2 && activities.length > 1 }, slideClass]"
          aria-live="polite"
        >
        <article v-for="activity in visibleActivities" :key="activity.id" class="editorial-panel flex min-h-[210px] min-w-0 flex-col rounded-xl p-3 sm:p-5">
          <template v-if="activity.type === 'checkin'">
            <div class="mb-3.5 flex items-center justify-between gap-2">
              <h3 class="flex items-center gap-1.5 text-sm font-semibold">
                <Icon name="calendar" size="sm" class="shrink-0 text-[var(--ed-text-muted)]" aria-hidden="true" />
                <span>{{ t('editorial.journal.normal') }}</span>
              </h3>
              <span class="editorial-tabular text-xs text-[var(--ed-text-muted)]">{{ t('editorial.journal.days', { count: normalDays, total: normalCycleDays }) }}</span>
            </div>
            <ol class="flex flex-wrap items-center gap-2">
              <li
                v-for="day in normalCycleDays"
                :key="day"
                :aria-label="t('editorial.journal.day', { day })"
                class="journal-tile editorial-tabular flex h-9 w-9 items-center justify-center rounded-lg border text-xs font-semibold"
                :class="{
                  'journal-tile-complete': day <= normalDays,
                  'journal-tile-pending': day > normalDays && day < normalCycleDays,
                  'journal-tile-gift': day === normalCycleDays && day > normalDays,
                  'journal-tile-stamp': stampedDay === day
                }"
              >
                <template v-if="day === normalCycleDays && normalCycleDays > 1">
                  <span v-if="showHatsAndBadges" class="relative inline-flex items-center justify-center" title="第7天圣诞限定礼盒">
                    <Icon name="gift" size="sm" aria-hidden="true" />
                    <span class="pointer-events-none absolute -right-2 -top-2 text-[9px] leading-none">✨</span>
                  </span>
                  <Icon v-else name="gift" size="sm" aria-hidden="true" />
                </template>
                <template v-else>{{ day }}</template>
              </li>
            </ol>

            <div class="relative flex flex-1 flex-col justify-center py-4">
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
            <dl class="mt-auto flex flex-wrap gap-x-8 gap-y-2 border-t border-[var(--ed-border)] pt-3 text-xs">
              <div v-for="reward in checkinRewards" :key="reward.label">
                <dt class="text-[11px] text-[var(--ed-text-muted)]">{{ t(`editorial.journal.${reward.label}`, { total: normalCycleDays }) }}</dt>
                <dd class="editorial-tabular mt-1 font-semibold">${{ reward.value }}</dd>
              </div>
            </dl>
          </template>

          <template v-else>
            <div class="mb-4 space-y-2">
              <h3 class="break-words text-sm font-semibold">{{ activity.name }}</h3>
              <div class="flex flex-wrap gap-1.5 text-[11px]">
                <span v-if="activity.period" class="editorial-pill rounded-full px-2 py-0.5">{{ t(`editorial.journal.periods.${activity.period}`) }}</span>
                <span class="rounded-full px-2 py-0.5" :class="activity.completed || activity.claimed ? 'journal-checked-pill' : 'editorial-pill'">{{ activityStatus(activity) }}</span>
                <span v-if="activity.cycles" class="editorial-pill rounded-full px-2 py-0.5">{{ t('editorial.journal.cycles', { count: activity.cycles }) }}</span>
              </div>
            </div>
            <div class="space-y-2 pb-4">
              <progress v-if="activity.target && activity.target > 0" class="journal-progress block h-1.5 w-full" :aria-label="activity.name" :value="Math.max(0, activity.current ?? 0)" :max="activity.target" />
              <p v-if="activity.progress_text" class="break-words text-xs text-[var(--ed-text-secondary)]">{{ activity.progress_text }}</p>
            </div>
            <dl v-if="activity.reward_text" class="mt-auto border-t border-[var(--ed-border)] pt-3 text-xs">
              <dt class="text-[11px] text-[var(--ed-text-muted)]">{{ t(activity.type === 'periodic_task' ? 'editorial.journal.cycleReward' : 'editorial.journal.taskReward') }}</dt>
              <dd class="mt-1 break-words font-medium">{{ activity.reward_text }}</dd>
            </dl>
          </template>
        </article>
        </div>
      </div>

      <div v-if="showArrows" class="mt-4 flex items-center justify-center gap-2.5" role="tablist" :aria-label="t('editorial.journal.pageList')">
        <button
          v-for="page in centeredPages"
          :key="page"
          type="button"
          role="tab"
          :aria-selected="page === activePage"
          :aria-label="t('editorial.journal.goToPage', { page: page + 1 })"
          class="journal-dot rounded-full transition-all duration-300"
          :class="page === activePage ? 'journal-dot-active h-2.5 w-2.5 scale-125' : 'h-2 w-2'"
          @click="goTo(page)"
        />
      </div>
    </section>

    <button
      v-if="showArrows"
      type="button"
      class="btn btn-secondary absolute -right-3 top-1/2 z-10 grid h-8 w-8 -translate-y-1/2 place-items-center rounded-full bg-[var(--ed-surface)] p-0 shadow-sm sm:-right-5 sm:h-10 sm:w-10 min-[1440px]:-right-14"
      :aria-label="t('editorial.journal.nextActivity')"
      @click="move(1)"
    >
      <Icon name="chevronRight" size="sm" aria-hidden="true" />
    </button>
  </div>
</template>

<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useMediaQuery } from '@vueuse/core'
import { useI18n } from 'vue-i18n'
import Icon from '@/components/icons/Icon.vue'
import { checkinAPI, type WebCheckinStatus, type WorkbenchActivity } from '@/api/checkin'
import { useAppStore, useAuthStore } from '@/stores'
import { workbenchDate } from '@/composables/useWorkbenchPreferences'
import { useWinterTheme } from '@/composables/useWinterTheme'

const { t, locale } = useI18n()
const { showHatsAndBadges } = useWinterTheme()
const appStore = useAppStore()
const authStore = useAuthStore()

const today = ref(workbenchDate())
const backendStatus = ref<WebCheckinStatus | null>(null)
const statusLoading = ref(false)
const statusLoadError = ref(false)
const submitting = ref(false)
const stampedDay = ref<number | null>(null)
const justCheckedIn = ref(false)
const floatingReward = ref('')

const desktop = useMediaQuery('(min-width: 1024px)')
const currentPage = ref(0)
const slideStep = ref(0)
const slideDirection = ref<'none' | 'next' | 'prev'>('none')
const activities = computed<WorkbenchActivity[]>(() => backendStatus.value?.activities ?? [
  { id: 'checkin', type: 'checkin', name: t('editorial.journal.normal'), order: 0 }
])
const hasCheckin = computed(() => activities.value.some(activity => activity.type === 'checkin'))
const pageSize = computed(() => (desktop.value ? 2 : 1))
const pageCount = computed(() => Math.ceil(activities.value.length / pageSize.value))
const showArrows = computed(() => pageCount.value > 1)
const activePage = computed(() => {
  const total = pageCount.value
  return showArrows.value && total > 0 ? ((currentPage.value % total) + total) % total : 0
})
const centeredPages = computed(() => {
  const total = pageCount.value
  if (!showArrows.value || total <= 1) return []
  const leftCount = Math.floor((total - 1) / 2)
  return Array.from({ length: total }, (_, slot) => (slot - leftCount + total) % total)
})
const slideKey = computed(() => `${activePage.value}-${slideStep.value}`)
const slideClass = computed(() => {
  if (slideDirection.value === 'next') return 'journal-slide-next'
  if (slideDirection.value === 'prev') return 'journal-slide-prev'
  return ''
})
const visibleActivities = computed(() => {
  const start = activePage.value * pageSize.value
  return activities.value.slice(start, start + pageSize.value)
})

function move(direction: number) {
  const total = pageCount.value
  if (total <= 1) return
  slideDirection.value = direction > 0 ? 'next' : 'prev'
  slideStep.value += 1
  currentPage.value = (activePage.value + direction + total) % total
}

function goTo(page: number) {
  const total = pageCount.value
  if (total <= 1 || page === activePage.value) return
  const pages = centeredPages.value
  const currentSlot = pages.indexOf(activePage.value)
  const targetSlot = pages.indexOf(page)
  slideDirection.value = targetSlot >= currentSlot ? 'next' : 'prev'
  slideStep.value += 1
  currentPage.value = page
}

function activityStatus(activity: WorkbenchActivity) {
  if (activity.status === 'unbound') return t('editorial.journal.status.unbound')
  if (activity.status === 'pending') return t('editorial.journal.status.pending')
  if (activity.type === 'growth_task' && activity.claimed) return t('editorial.journal.status.claimed')
  if (activity.completed) return t('editorial.journal.status.completed')
  return t('editorial.journal.status.inProgress')
}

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

const checkinRewards = computed(() => {
  const status = backendStatus.value
  const dailyRange = status ? formatRange(status.min_amount, status.max_amount) : '—'
  const streakRange = status ? formatRange(status.streak_min_amount, status.streak_max_amount) : '—'
  return normalCycleDays.value > 1
    ? [{ label: 'dailyReward', value: dailyRange }, { label: 'fullReward', value: streakRange }]
    : [{ label: 'dailyReward', value: dailyRange }]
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
.journal-dot { background: var(--ed-border-strong); }
.journal-dot:hover { background: var(--ed-text-muted); }
.journal-dot-active { background: var(--ed-ink); }
.journal-slide-next { animation: journal-slide-from-right 350ms cubic-bezier(0.22, 1, 0.36, 1); }
.journal-slide-prev { animation: journal-slide-from-left 350ms cubic-bezier(0.22, 1, 0.36, 1); }
@keyframes journal-slide-from-right {
  0% { opacity: 0.2; transform: translateX(28px); }
  100% { opacity: 1; transform: translateX(0); }
}
@keyframes journal-slide-from-left {
  0% { opacity: 0.2; transform: translateX(-28px); }
  100% { opacity: 1; transform: translateX(0); }
}
@media (prefers-reduced-motion: reduce) {
  .journal-slide-next, .journal-slide-prev { animation: none; }
}
</style>

<style>
html.dark .journal-checked-pill {
  background: rgba(16, 185, 129, 0.14);
  color: #6ee7b7;
  border-color: rgba(110, 231, 183, 0.2);
}
</style>
