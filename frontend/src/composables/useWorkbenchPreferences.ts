import { reactive, watch } from 'vue'

export interface WorkbenchPreferences {
  checkinEnabled: boolean
  webChatCardEnabled: boolean
  videoCardEnabled: boolean
  webChatUrl: string
  videoStudioUrl: string
  supportButtonEnabled: boolean
  qqGroupTrialEnabled: boolean
  qqGroupQrCode: string
}

interface CheckinRecord {
  date: string
  type: 'normal' | 'plus'
  reward: string
}

interface CheckinPreview {
  normalDays: number
  plusDays: number
  checkedDates: string[]
  records: CheckinRecord[]
}

const prefsKey = 'sub2api.editorial.workbench.v1'
const checkinKey = 'sub2api.editorial.checkin.preview.v1'
const defaults: WorkbenchPreferences = {
  checkinEnabled: true,
  webChatCardEnabled: true,
  videoCardEnabled: true,
  webChatUrl: '',
  videoStudioUrl: '',
  supportButtonEnabled: true,
  qqGroupTrialEnabled: true,
  qqGroupQrCode: ''
}

function readStorage(key: string): string | null {
  try { return window.localStorage.getItem(key) } catch { return null }
}

function writeStorage(key: string, value: unknown) {
  try { window.localStorage.setItem(key, JSON.stringify(value)) } catch { /* Keep the in-memory preview. */ }
}

function parseObject(raw: string | null): Record<string, unknown> {
  try {
    const value = raw ? JSON.parse(raw) : null
    return value && typeof value === 'object' && !Array.isArray(value) ? value : {}
  } catch { return {} }
}

function readPreferences(raw: string | null): WorkbenchPreferences {
  const value = parseObject(raw)
  return {
    checkinEnabled: typeof value.checkinEnabled === 'boolean' ? value.checkinEnabled : defaults.checkinEnabled,
    webChatCardEnabled: typeof value.webChatCardEnabled === 'boolean' ? value.webChatCardEnabled : defaults.webChatCardEnabled,
    videoCardEnabled: typeof value.videoCardEnabled === 'boolean' ? value.videoCardEnabled : defaults.videoCardEnabled,
    webChatUrl: typeof value.webChatUrl === 'string' ? value.webChatUrl : defaults.webChatUrl,
    videoStudioUrl: typeof value.videoStudioUrl === 'string' ? value.videoStudioUrl : defaults.videoStudioUrl,
    supportButtonEnabled: typeof value.supportButtonEnabled === 'boolean' ? value.supportButtonEnabled : defaults.supportButtonEnabled,
    qqGroupTrialEnabled: typeof value.qqGroupTrialEnabled === 'boolean' ? value.qqGroupTrialEnabled : defaults.qqGroupTrialEnabled,
    qqGroupQrCode: typeof value.qqGroupQrCode === 'string' ? value.qqGroupQrCode : defaults.qqGroupQrCode
  }
}

export function sanitizeQrImageSrc(raw: string): string {
  const trimmed = raw.trim()
  if (!trimmed) return ''
  if (/^data:image\/(png|jpeg|jpg|gif|webp);base64,[A-Za-z0-9+/=]+$/i.test(trimmed)) {
    return trimmed
  }
  if (trimmed.startsWith('/') && !trimmed.startsWith('//')) {
    return trimmed
  }
  try {
    const parsed = new URL(trimmed)
    if (parsed.protocol === 'http:' || parsed.protocol === 'https:') {
      return parsed.href
    }
  } catch {
    return ''
  }
  return ''
}

function isDate(value: unknown): value is string {
  return typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value)
}

function isRecord(item: unknown): item is CheckinRecord {
  if (!item || typeof item !== 'object') return false
  const record = item as Partial<CheckinRecord>
  return isDate(record.date) && (record.type === 'normal' || record.type === 'plus') && typeof record.reward === 'string'
}

function normalizeDays(value: unknown, fallback: number): number {
  return typeof value === 'number' && Number.isInteger(value) ? Math.max(0, Math.min(7, value)) : fallback
}

function readCheckin(raw: string | null): CheckinPreview {
  const value = parseObject(raw)
  return {
    normalDays: normalizeDays(value.normalDays, 2),
    plusDays: normalizeDays(value.plusDays, 1),
    checkedDates: Array.isArray(value.checkedDates) ? value.checkedDates.filter(isDate) : [],
    records: Array.isArray(value.records) ? value.records.filter(isRecord) : []
  }
}

const prefs = reactive(readPreferences(readStorage(prefsKey)))
const checkin = reactive(readCheckin(readStorage(checkinKey)))
let syncing = false

watch(prefs, () => {
  if (!syncing) writeStorage(prefsKey, prefs)
}, { flush: 'sync' })

if (typeof window !== 'undefined') {
  window.addEventListener('storage', (event) => {
    if (event.storageArea && event.storageArea !== window.localStorage) return
    if (event.key === prefsKey || event.key === null) {
      syncing = true
      Object.assign(prefs, readPreferences(event.newValue))
      syncing = false
    }
    if (event.key === checkinKey || event.key === null) {
      Object.assign(checkin, readCheckin(event.newValue))
    }
  })
}

const dateFormatter = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit'
})

export function workbenchDate(date = new Date()): string {
  const parts = dateFormatter.formatToParts(date)
  return ['year', 'month', 'day'].map(type => parts.find(part => part.type === type)?.value).join('-')
}

function performNormalCheckin(): boolean {
  const date = workbenchDate()
  const stored = readStorage(checkinKey)
  if (stored !== null) Object.assign(checkin, readCheckin(stored))
  if (!prefs.checkinEnabled || checkin.checkedDates.includes(date)) return false

  checkin.normalDays = checkin.normalDays % 7 + 1
  checkin.checkedDates.push(date)
  checkin.records.push({ date, type: 'normal', reward: checkin.normalDays === 7 ? '0.50' : '0.01' })
  writeStorage(checkinKey, checkin)
  return true
}

export function applyBackendWorkbenchConfig(_config: Partial<WorkbenchPreferences>): void {
  // Backend persistence is not connected in this preview.
}

export function useWorkbenchPreferences() {
  return { prefs, checkin, performNormalCheckin }
}
