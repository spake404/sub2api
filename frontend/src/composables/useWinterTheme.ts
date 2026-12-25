import { computed, reactive, watch } from 'vue'

export type SnowDensity = 'off' | 'light' | 'medium' | 'heavy'

export interface WinterThemePreferences {
  enabled: boolean
  snowDensity: SnowDensity
  garlandEnabled: boolean
  hatsAndBadgesEnabled: boolean
  cardSnowEnabled: boolean
}

const STORAGE_KEY = 'sub2api.winter.theme.v1'

const defaults: WinterThemePreferences = {
  enabled: true,
  snowDensity: 'medium',
  garlandEnabled: true,
  hatsAndBadgesEnabled: true,
  cardSnowEnabled: true,
}

function loadPreferences(): WinterThemePreferences {
  if (typeof window === 'undefined') return { ...defaults }
  try {
    const raw = window.localStorage.getItem(STORAGE_KEY)
    if (!raw) return { ...defaults }
    const parsed = JSON.parse(raw) as Partial<WinterThemePreferences>
    const density: SnowDensity =
      parsed.snowDensity === 'off' ||
      parsed.snowDensity === 'light' ||
      parsed.snowDensity === 'medium' ||
      parsed.snowDensity === 'heavy'
        ? parsed.snowDensity
        : defaults.snowDensity
    return {
      enabled: typeof parsed.enabled === 'boolean' ? parsed.enabled : defaults.enabled,
      snowDensity: density,
      garlandEnabled:
        typeof parsed.garlandEnabled === 'boolean' ? parsed.garlandEnabled : defaults.garlandEnabled,
      hatsAndBadgesEnabled:
        typeof parsed.hatsAndBadgesEnabled === 'boolean'
          ? parsed.hatsAndBadgesEnabled
          : defaults.hatsAndBadgesEnabled,
      cardSnowEnabled:
        typeof parsed.cardSnowEnabled === 'boolean' ? parsed.cardSnowEnabled : defaults.cardSnowEnabled,
    }
  } catch {
    return { ...defaults }
  }
}

const state = reactive<WinterThemePreferences>(loadPreferences())

function syncDomAttributes() {
  if (typeof document === 'undefined') return
  const root = document.documentElement
  root.dataset.winter = state.enabled ? 'on' : 'off'
  root.dataset.winterSnow = state.enabled ? state.snowDensity : 'off'
  root.dataset.winterGarland = state.enabled && state.garlandEnabled ? 'on' : 'off'
  root.dataset.winterHats = state.enabled && state.hatsAndBadgesEnabled ? 'on' : 'off'
  root.dataset.winterCards = state.enabled && state.cardSnowEnabled ? 'on' : 'off'
}

if (typeof window !== 'undefined') {
  syncDomAttributes()
  watch(
    state,
    () => {
      syncDomAttributes()
      try {
        window.localStorage.setItem(STORAGE_KEY, JSON.stringify(state))
      } catch {
        // Ignore storage write errors
      }
    },
    { deep: true, flush: 'sync' }
  )
}

export function useWinterTheme() {
  const effectiveSnowDensity = computed<SnowDensity>(() =>
    state.enabled ? state.snowDensity : 'off'
  )
  const showGarland = computed(() => state.enabled && state.garlandEnabled)
  const showHatsAndBadges = computed(() => state.enabled && state.hatsAndBadgesEnabled)
  const showCardSnow = computed(() => state.enabled && state.cardSnowEnabled)

  function toggleWinter() {
    state.enabled = !state.enabled
  }

  function setSnowDensity(density: SnowDensity) {
    state.snowDensity = density
    if (density !== 'off' && !state.enabled) {
      state.enabled = true
    }
  }

  function resetWinterDefaults() {
    Object.assign(state, defaults)
  }

  return {
    winterState: state,
    effectiveSnowDensity,
    showGarland,
    showHatsAndBadges,
    showCardSnow,
    toggleWinter,
    setSnowDensity,
    resetWinterDefaults,
  }
}
