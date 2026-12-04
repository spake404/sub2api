import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { ref } from 'vue'
import type { WebCheckinStatus, WorkbenchActivity } from '@/api/checkin'
import editorial from '@/i18n/locales/en/editorial'
import CheckinJournalCard from '../CheckinJournalCard.vue'

const api = vi.hoisted(() => ({ getStatus: vi.fn(), performCheckin: vi.fn() }))
vi.mock('@/api/checkin', () => ({ checkinAPI: api }))
vi.mock('@/stores', () => ({
  useAppStore: () => ({ showInfo: vi.fn(), showSuccess: vi.fn(), showError: vi.fn() }),
  useAuthStore: () => ({ refreshUser: vi.fn().mockResolvedValue(undefined) })
}))
const desktop = ref(true)
vi.mock('@vueuse/core', () => ({ useMediaQuery: () => desktop }))

const checkin: WorkbenchActivity = { id: 'checkin', type: 'checkin', name: '每日签到', order: 0 }
const growth: WorkbenchActivity = {
  id: 'task:usage', type: 'growth_task', name: 'API challenge', period: 'weekly', order: 0,
  current: 3, target: 10, progress_text: '3/10 calls', reward_text: 'USD 1', status: 'in_progress'
}
const periodic: WorkbenchActivity = {
  id: 'periodic:recharge', type: 'periodic_task', name: 'Recharge cycle', period: 'periodic', order: 0,
  target: 20, progress_text: 'USD 0/20', reward_text: 'USD 2', claimed: true, cycles: 2
}
const extraOne: WorkbenchActivity = {
  id: 'task:invite', type: 'growth_task', name: 'Invite friends', period: 'once', order: 0,
  current: 1, target: 3, progress_text: '1/3', reward_text: 'USD 5', status: 'in_progress'
}
const extraTwo: WorkbenchActivity = {
  id: 'task:spend', type: 'growth_task', name: 'Daily spend', period: 'daily', order: 0,
  current: 10, target: 50, progress_text: 'USD 10/50', reward_text: 'USD 1', status: 'in_progress'
}

const previous = 'button[aria-label="Previous activity"]'
const next = 'button[aria-label="Next activity"]'
const headings = (wrapper: VueWrapper) => wrapper.findAll('article h3').map(title => title.text())
let wrapper: VueWrapper | undefined
let status: WebCheckinStatus

async function mountJournal(activities: WorkbenchActivity[], isDesktop = true) {
  desktop.value = isDesktop
  status = {
    enabled: true, eligible: true, checked_today: false, today_date: '', today_reward: 0,
    streak_days: 0, cycle_days: 7, total_days: 0, min_amount: 0.1, max_amount: 0.2,
    streak_min_amount: 0, streak_max_amount: 0, recent_records: [], activities
  }
  api.getStatus.mockResolvedValue(status)
  wrapper = mount(CheckinJournalCard, { global: { plugins: [createI18n({ legacy: false, locale: 'en', messages: { en: { editorial } } })] } })
  await flushPromises()
  return wrapper
}

afterEach(() => {
  wrapper?.unmount()
  vi.resetAllMocks()
})

describe('workbench activities', () => {
  it('renders full pages on desktop and wraps both ends of the carousel', async () => {
    const card = await mountJournal([checkin, growth, periodic, extraOne, extraTwo])
    expect(headings(card)).toEqual(['Daily Check-in', 'API challenge'])
    expect(card.text()).toContain('Weekly')
    expect(card.text()).toContain('In progress')
    expect(card.text()).toContain('3/10 calls')
    expect(card.text()).toContain('USD 1')
    expect(card.get<HTMLProgressElement>('progress').element.value).toBe(3)
    expect(card.get<HTMLProgressElement>('progress').element.max).toBe(10)

    await card.get(previous).trigger('click')
    expect(headings(card)).toEqual(['Daily spend'])

    await card.get(next).trigger('click')
    expect(headings(card)).toEqual(['Daily Check-in', 'API challenge'])
    await card.get(next).trigger('click')
    expect(headings(card)).toEqual(['Recharge cycle', 'Invite friends'])
    expect(card.text()).toContain('Recurring')
    expect(card.text()).toContain('Cycles settled: 2')
    expect(card.text()).toContain('Reward per cycle')
    expect(card.get('progress').attributes('value')).toBe('0')

    const dots = card.findAll('[role="tab"]')
    expect(dots.map(dot => dot.attributes('aria-label'))).toEqual(['Go to page 3', 'Go to page 1', 'Go to page 2'])
    expect(dots[2]!.attributes('aria-selected')).toBe('true')
    expect(dots[2]!.classes()).toContain('journal-dot-active')
    await dots[1]!.trigger('click')
    expect(headings(card)).toEqual(['Daily Check-in', 'API challenge'])
    expect(card.findAll('[role="tab"]')[1]!.attributes('aria-selected')).toBe('true')
  })

  it('renders one card on mobile and updates navigation across the desktop breakpoint', async () => {
    const card = await mountJournal([growth, periodic], false)
    expect(headings(card)).toEqual(['API challenge'])
    expect(card.find('details').exists()).toBe(false)
    await card.get(previous).trigger('click')
    expect(headings(card)).toEqual(['Recharge cycle'])
    await card.get(next).trigger('click')
    expect(headings(card)).toEqual(['API challenge'])
    desktop.value = true
    await flushPromises()
    expect(headings(card)).toEqual(['API challenge', 'Recharge cycle'])
    expect(card.find(next).exists()).toBe(false)
    expect(card.find(previous).exists()).toBe(false)
  })

  it('hides the whole section when the server returns no activities', async () => {
    const card = await mountJournal([])
    expect(card.find('section').exists()).toBe(false)
  })

  it('preserves daily check-in and displays the current response after claiming', async () => {
    const card = await mountJournal([checkin])
    expect(headings(card)).toEqual(['Daily Check-in'])
    expect(card.find(next).exists()).toBe(false)
    api.performCheckin.mockResolvedValue({ reward_amount: 0.15, status: { ...status, activities: [checkin, growth], checked_today: true, today_reward: 0.15 } })
    await card.get('button').trigger('click')
    await flushPromises()
    expect(api.performCheckin).toHaveBeenCalledOnce()
    expect(card.text()).toContain('Checked In Today +$0.15')
    expect(headings(card)).toEqual(['Daily Check-in', 'API challenge'])
  })
})
