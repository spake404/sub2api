import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import HaloFluxPortalView from '../HaloFluxPortalView.vue'

const { routeState, pushMock, loginMock, getPublicSettingsMock } = vi.hoisted(() => ({
  routeState: { path: '/home', query: {} as Record<string, string> },
  pushMock: vi.fn(),
  loginMock: vi.fn(),
  getPublicSettingsMock: vi.fn(),
}))

vi.mock('vue-router', () => ({
  useRoute: () => routeState,
  useRouter: () => ({
    push: pushMock,
    currentRoute: { value: routeState },
  }),
}))

vi.mock('vue-i18n', () => ({
  useI18n: () => ({ t: (key: string) => key }),
}))

vi.mock('@/stores', () => ({
  useAuthStore: () => ({
    isAuthenticated: false,
    isAdmin: false,
    login: loginMock,
    loginWithPasskey: vi.fn(),
    login2FA: vi.fn(),
  }),
  useAppStore: () => ({
    cachedPublicSettings: {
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
    routeState.path = '/home'
    routeState.query = {}
    pushMock.mockReset()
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
    expect(txt).toContain('免去多平台重复订阅与限流、降智困扰，智能负载均衡，按量计费、即配即用。')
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

  it('switches cleanly between light and dark themes and syncs site color preference', async () => {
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

    const themeBtns = wrapper.findAll('.hf-theme-seg button')
    expect(themeBtns).toHaveLength(2)

    await themeBtns[0].trigger('click')
    await flushPromises()
    expect(wrapper.get('.hf-portal-root').attributes('data-hf-theme')).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)

    await themeBtns[1].trigger('click')
    await flushPromises()
    expect(wrapper.get('.hf-portal-root').attributes('data-hf-theme')).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)

    wrapper.unmount()
  })
})
