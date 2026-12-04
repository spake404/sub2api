import { apiClient } from './client'

export interface WebCheckinRecord {
  date: string
  amount: number
  source: 'web' | 'qqbot' | string
}

export interface WorkbenchActivity {
  id: string
  type: 'checkin' | 'growth_task' | 'periodic_task'
  name: string
  kind?: string
  period?: 'once' | 'daily' | 'weekly' | 'periodic'
  order: number
  current?: number
  target?: number
  daily_amount?: number
  progress_text?: string
  reward_text?: string
  status?: string
  completed?: boolean
  claimed?: boolean
  cycles?: number
}

export interface WebCheckinStatus {
  enabled: boolean
  checked_today: boolean
  today_reward: number
  today_date: string
  streak_days: number
  cycle_days: number
  total_days: number
  min_amount: number
  max_amount: number
  streak_min_amount: number
  streak_max_amount: number
  eligible: boolean
  ineligible_reason?: string
  recent_records: WebCheckinRecord[]
  activities: WorkbenchActivity[]
}

export interface WebCheckinResult {
  already_checked_in: boolean
  reward_amount: number
  bonus_amount: number
  message?: string
  status: WebCheckinStatus
}

export const checkinAPI = {
  async getStatus(): Promise<WebCheckinStatus> {
    const { data } = await apiClient.get<WebCheckinStatus>('/user/qqbot/checkin')
    return data
  },

  async performCheckin(): Promise<WebCheckinResult> {
    const { data } = await apiClient.post<WebCheckinResult>('/user/qqbot/checkin')
    return data
  }
}
