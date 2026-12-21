import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { useSiteColorMode } from '@/composables/useSiteTheme'
import HaloFluxPortalView from '../HaloFluxPortalView.vue'

const plazaSettings = vi.hoisted(() => ({
  model_plaza_enabled: true,
  model_plaza_require_auth: false,
  model_overview_allow_anonymous: true,
  backend_mode_enabled: false,
}))

const { authState, routeState, pushMock, replaceMock, loginMock, getPublicSettingsMock } = vi.hoisted(() => ({
  authState: {
    isAuthenticated: false,
    isAdmin: false,
    isObserver: false,
  },
  routeState: { path: '/home', query: {} as Record<string, string> },
  pushMock: vi.fn(),
  replaceMock: vi.fn(),
  loginMock: vi.fn(),
  getPublicSettingsMock: vi.fn(),
}))

vi.mock('vue-router', () => ({
  useRoute: () => routeState,
  useRouter: () => ({
    push: pushMock,
    replace: replaceMock,
    currentRoute: { value: routeState },
  }),
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('@/stores', () => ({
  useAuthStore: () => ({
    get isAuthenticated() {
      return authState.isAuthenticated
    },
    get isAdmin() {
      return authState.isAdmin
    },
    get isObserver() {
      return authState.isObserver
    },
    login: loginMock,
    loginWithPasskey: vi.fn(),
    login2FA: vi.fn(),
  }),
  useAppStore: () => ({
    cachedPublicSettings: {
      ...plazaSettings,
      site_name: 'spake404的小站',
      site_subtitle: '蹬蹬蹬蹬蹬蹬蹬蹬蹬蹬',
      api_base_url: 'https://spake404api.me',
      registration_enabled: true,
      password_reset_enabled: true,
      github_oauth_enabled: true,
      google_oauth_enabled: true,
    },
    siteName: 'spake404的小站',
    siteLogo: '',
    docUrl: '',
    showError: vi.fn(),
    showSuccess: vi.fn(),
    showWarning: vi.fn(),
  }),
}))

vi.mock('@/api/auth', () => ({
  buildOAuthLoginStartURL: vi.fn(() => '/api/v1/auth/oauth/github/start'),
  getPublicSettings: (...args: unknown[]) => getPublicSettingsMock(...args),
  isTotp2FARequired: vi.fn(() => false),
  startOAuthLogin: vi.fn(),
}))

describe('HaloFluxPortalView (/home & /login)', () => {
  beforeEach(() => {
    plazaSettings.model_plaza_enabled = true
    plazaSettings.model_plaza_require_auth = false
    plazaSettings.model_overview_allow_anonymous = true
    plazaSettings.backend_mode_enabled = false
    authState.isAuthenticated = false
    authState.isAdmin = false
    authState.isObserver = false
    routeState.path = '/home'
    routeState.query = {}
    pushMock.mockReset()
    replaceMock.mockReset()
    loginMock.mockReset()
    loginMock.mockResolvedValue({})
    getPublicSettingsMock.mockResolvedValue({
      site_name: 'spake404的小站',
      site_subtitle: '蹬蹬蹬蹬蹬蹬蹬蹬蹬蹬',
      api_base_url: 'https://spake404api.me',
      registration_enabled: true,
      password_reset_enabled: true,
      github_oauth_enabled: true,
      google_oauth_enabled: true,
    })
  })

  it.each(['/home', '/login'])('links to the public overview independently of price access on %s', async (path) => {
    routeState.path = path
    for (const [enabled, allowOverview, requireAuth, backendMode, count] of [
      [true, true, false, false, 1],
      [true, true, true, false, 1],
      [true, false, false, false, 0],
      [true, false, true, false, 0],
      [false, true, false, false, 0],
      [true, true, false, true, 0],
    ] as const) {
      plazaSettings.model_plaza_enabled = enabled
      plazaSettings.model_overview_allow_anonymous = allowOverview
      plazaSettings.model_plaza_require_auth = requireAuth
      plazaSettings.backend_mode_enabled = backendMode
      const wrapper = mount(HaloFluxPortalView, {
        global: {
          stubs: {
            RouterLink: { props: ['to'], template: '<a :href="to"><slot /></a>' },
            LoginAgreementPrompt: true,
            TotpLoginModal: true,
            TurnstileWidget: true,
          },
        },
      })
      await flushPromises()
      const links = wrapper.findAll('.hf-header a[href="/model-overview"]')
      expect(links).toHaveLength(count)
      if (count) expect(links[0].text()).toBe('模型总览')
      expect(wrapper.find('.hf-header a[href="/model-plaza"]').exists()).toBe(false)
      wrapper.unmount()
    }
  })

  it('renders approved customer copy, DEEPSEEK chip, and hides debug buttons on /home', async () => {
    const wrapper = mount(HaloFluxPortalView, {
      global: {
        stubs: {
          RouterLink: { template: '<a><slot /></a>' },
          LoginAgreementPrompt: true,
          TotpLoginModal: true,
          TurnstileWidget: true,
        },
      },
    })
    await flushPromises()

    const txt = wrapper.text()
    expect(txt).toContain('SPAKE404的小站')
    expect(txt).toContain('一个密钥，一站式畅用 Claude · GPT · Gemini · Deepseek 全系旗舰模型。免去多平台重复订阅与限流、降智困扰，智能负载均衡，按量计费、即配即用。')
    expect(txt).toContain('DEEPSEEK')
    expect(txt).not.toContain('+ 模拟请求')
    expect(txt).not.toContain('远景虚化')
    wrapper.unmount()
  })

  it('submits real login credentials and preserves redirect target on /login', async () => {
    routeState.path = '/login'
    routeState.query = { redirect: '/keys' }

    const wrapper = mount(HaloFluxPortalView, {
      global: {
        stubs: {
          RouterLink: { template: '<a><slot /></a>' },
          LoginAgreementPrompt: true,
          TotpLoginModal: true,
          TurnstileWidget: true,
        },
      },
    })
    await flushPromises()

    await wrapper.get('#hf-email').setValue('customer@spake404api.me')
    await wrapper.get('#hf-password').setValue('secure-pass-123')
    await wrapper.get('form').trigger('submit')
    await flushPromises()

    expect(loginMock).toHaveBeenCalledTimes(1)
    expect(pushMock).toHaveBeenCalledWith('/keys')
    wrapper.unmount()
  })

  it.each(['/home', '/login'])('keeps home and login tabs only in the card on %s', async (path) => {
    routeState.path = path
    const wrapper = mount(HaloFluxPortalView, {
      global: {
        stubs: {
          RouterLink: { template: '<a><slot /></a>' },
          LoginAgreementPrompt: true,
          TotpLoginModal: true,
          TurnstileWidget: true,
        },
      },
    })
    try {
      await flushPromises()
      const tabs = wrapper.findAll('.hf-cabin .v1-tab')
      expect(tabs).toHaveLength(2)
      expect(tabs[0].text()).toContain('/HOME')
      expect(tabs[1].text()).toContain('/LOGIN')
      expect(wrapper.get('.hf-header').text()).not.toMatch(/\/(HOME|LOGIN)/)
    } finally {
      wrapper.unmount()
    }
  })

  it('syncs sidebar toggles and saves both portal theme choices', async () => {
    const siteMode = useSiteColorMode()
    const previousMode = siteMode.override.value
    const wrapper = mount(HaloFluxPortalView, {
      global: {
        stubs: {
          RouterLink: { template: '<a><slot /></a>' },
          LoginAgreementPrompt: true,
          TotpLoginModal: true,
          TurnstileWidget: true,
        },
      },
    })
    try {
      siteMode.setPreference('light')
      await flushPromises()
      const buttons = wrapper.findAll('.hf-header .hf-theme-seg button')
      expect(buttons).toHaveLength(2)
      const [light, dark] = buttons
      expect.soft(light.text()).toContain('nav.lightMode')
      expect.soft(dark.text()).toContain('nav.darkMode')

      const expectTheme = (mode: 'light' | 'dark') => {
        expect(wrapper.get('.hf-portal-root').attributes('data-hf-theme')).toBe(mode)
        expect(document.documentElement.classList.contains('dark')).toBe(mode === 'dark')
        expect(siteMode.preference.value).toBe(mode)
        expect(localStorage.getItem('theme')).toBe(mode)
        expect.soft(light.attributes('aria-pressed')).toBe(String(mode === 'light'))
        expect.soft(dark.attributes('aria-pressed')).toBe(String(mode === 'dark'))
      }

      expectTheme('light')
      useSiteColorMode().toggle()
      await flushPromises()
      expectTheme('dark')
      await light.trigger('click')
      await flushPromises()
      expectTheme('light')
      await dark.trigger('click')
      await flushPromises()
      expectTheme('dark')
    } finally {
      wrapper.unmount()
      siteMode.setPreference(previousMode)
    }
  })

  it.each([
    ['regular user', { isAdmin: false, isObserver: false }, '/dashboard'],
    ['admin', { isAdmin: true, isObserver: false }, '/admin/dashboard'],
    ['observer', { isAdmin: false, isObserver: true }, '/admin/accounts'],
  ])(
    'renders /home first and automatically redirects authenticated %s into %s without manual click',
    async (_role, flags, expectedTarget) => {
      vi.useFakeTimers()
      try {
        authState.isAuthenticated = true
        authState.isAdmin = flags.isAdmin
        authState.isObserver = flags.isObserver

        const wrapper = mount(HaloFluxPortalView, {
          global: {
            stubs: {
              RouterLink: { template: '<a><slot /></a>' },
              LoginAgreementPrompt: true,
              TotpLoginModal: true,
              TurnstileWidget: true,
            },
          },
        })
        await flushPromises()

        // /home renders first with auto-entering status, before timer completes
        expect(wrapper.text()).toContain('已识别登录状态 · 正在进入控制台 →')
        expect(replaceMock).not.toHaveBeenCalled()

        vi.advanceTimersByTime(450)
        await flushPromises()

        expect(replaceMock).toHaveBeenCalledTimes(1)
        expect(replaceMock).toHaveBeenCalledWith(expectedTarget)
        wrapper.unmount()
      } finally {
        vi.useRealTimers()
      }
    }
  )

  it('cancels pending auto-redirect if unmounted before delay completes', async () => {
    vi.useFakeTimers()
    try {
      authState.isAuthenticated = true
      const wrapper = mount(HaloFluxPortalView, {
        global: {
          stubs: {
            RouterLink: { template: '<a><slot /></a>' },
            LoginAgreementPrompt: true,
            TotpLoginModal: true,
            TurnstileWidget: true,
          },
        },
      })
      await flushPromises()
      wrapper.unmount()

      vi.advanceTimersByTime(500)
      expect(replaceMock).not.toHaveBeenCalled()
    } finally {
      vi.useRealTimers()
    }
  })
})
