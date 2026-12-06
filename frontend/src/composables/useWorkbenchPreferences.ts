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

const prefsKey = 'sub2api.editorial.workbench.v1'
const defaults: WorkbenchPreferences = {
  checkinEnabled: true,
  webChatCardEnabled: true,
  videoCardEnabled: true,
  webChatUrl: '/chat/',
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
    webChatUrl: typeof value.webChatUrl === 'string' && value.webChatUrl.trim() ? value.webChatUrl : defaults.webChatUrl,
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

const prefs = reactive(readPreferences(readStorage(prefsKey)))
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
  })
}

const dateFormatter = new Intl.DateTimeFormat('en-CA', {
  timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit'
})

export function workbenchDate(date = new Date()): string {
  const parts = dateFormatter.formatToParts(date)
  return ['year', 'month', 'day'].map(type => parts.find(part => part.type === type)?.value).join('-')
}

export function applyBackendWorkbenchConfig(_config: Partial<WorkbenchPreferences>): void {
  // Backend persistence is not connected in this preview.
}

export function useWorkbenchPreferences() {
  return { prefs }
}
