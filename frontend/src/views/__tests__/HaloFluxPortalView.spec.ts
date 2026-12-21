import { createStageSampler } from '../haloflux/halofluxSampling'
import * as engine from '../haloflux/halofluxEngine'
import { createManualCam } from '../haloflux/halofluxManualCam'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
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
  afterEach(() => {
    vi.restoreAllMocks()
  })

  beforeEach(() => {
    vi.spyOn(HTMLCanvasElement.prototype, 'getContext').mockReturnValue(null)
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

  it('filters a padded HD scene before downsampling and drops the blur at close focus', () => {
    const calls: { src: HTMLCanvasElement; dest: HTMLCanvasElement; filter: string; quality: string }[] = []
    vi.mocked(HTMLCanvasElement.prototype.getContext).mockImplementation(function (this: HTMLCanvasElement) {
      return {
        canvas: this, filter: 'none', save() {}, restore() {}, setTransform() {}, clearRect() {},
        drawImage(this: CanvasRenderingContext2D, src: HTMLCanvasElement) {
          calls.push({ src, dest: this.canvas, filter: this.filter, quality: this.imageSmoothingQuality })
        },
      } as unknown as CanvasRenderingContext2D
    })
    const target = document.createElement('canvas')
    target.width = 1200
    target.height = 800
    const sampler = createStageSampler(target.getContext('2d')!)
    expect(sampler.resize(1200, 800, 1)).toBe(2)
    sampler.focus(0.8, true)
    sampler.present()
    expect(calls).toHaveLength(11)
    expect(calls[0].dest.width).toBeGreaterThan(2400)
    expect(calls[9].filter).toBe('blur(1.28px)')
    expect(calls[10]).toMatchObject({ src: sampler.scene.canvas, dest: target, quality: 'high' })
    expect(target.style.filter).toBe('none')
    expect(target.style.transform).toBe('none')
    sampler.focus(1.05, false)
    expect(target.style.filter).toBe('brightness(0.97)')
    sampler.focus(0, false)
    sampler.present()
    expect(calls).toHaveLength(12)
    expect(target.style.filter).toBe('none')
    expect(sampler.resize(6000, 500, 1)).toBeCloseTo(8192 / 6000)
    expect(sampler.resize(4000, 2500, 1)).toBeCloseTo(Math.sqrt(1.8))
    sampler.dispose()
    expect(sampler.scene.canvas.width).toBe(0)
  })

  it('supersamples the web and lane while keeping the visible device scale in both themes', async () => {
    vi.stubGlobal('devicePixelRatio', 3)
    vi.stubGlobal('requestAnimationFrame', vi.fn(() => 1))
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false }))
    const surfaces: HTMLCanvasElement[] = []
    const getContext = vi.mocked(HTMLCanvasElement.prototype.getContext)
    getContext.mockImplementation(function (this: HTMLCanvasElement) {
      surfaces.push(this)
      const gradient = { addColorStop: vi.fn() }
      return new Proxy({ canvas: this }, {
        get: (target, key) => Reflect.get(target, key) ?? (() => gradient),
      }) as CanvasRenderingContext2D
    })
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (this: HTMLElement) {
      return this.classList.contains('stage') ? new DOMRect(0, 0, 1000, 600) : new DOMRect()
    })
    const factory = vi.spyOn(engine, 'createHaloFluxController')
    const wrapper = mount(HaloFluxPortalView, {
      global: { stubs: { RouterLink: true, LoginAgreementPrompt: true, TotpLoginModal: true, TurnstileWidget: true } },
    })
    try {
      await flushPromises()
      const checkCaches = (initial: boolean) => {
        const count = (w: number, h: number) => surfaces.filter(c => c.width === w && c.height === h).length
        expect(count(940, 940)).toBe(1) // trail only
        expect(count(2820, 2820)).toBe(4) // base web and three layers
        expect(count(3000, 1800)).toBe(initial ? 2 : 1) // only the lane is rebuilt on theme change
        expect(count(1500, 900)).toBe(initial ? 1 : 0) // visible stage
      }
      expect(wrapper.get<HTMLCanvasElement>('.hf-stage-canvas').element.width).toBe(1500)
      checkCaches(true)
      surfaces.length = 0
      const controller = factory.mock.results[0].value
      controller.setThemeMode(factory.mock.calls[0][2] === 'light' ? 'dark' : 'light')
      checkCaches(false)
      expect(getContext.mock.calls.every(([kind]) => kind === '2d')).toBe(true)
    } finally {
      wrapper.unmount()
      vi.unstubAllGlobals()
    }
  })

  it('provides distinct ray colors for all five models in both themes', () => {
    for (const palette of [engine.DEFAULT_MODEL_RGB, engine.EYECARE_MODEL_RGB]) {
      expect(Object.keys(palette).sort()).toEqual(['claude', 'deepseek', 'gemini', 'gpt', 'grok'])
      expect(new Set(Object.values(palette).map(rgb => rgb.join())).size).toBe(5)
      for (const rgb of [palette.claude, palette.gemini, palette.deepseek, palette.grok]) {
        expect(Math.max(...rgb) - Math.min(...rgb)).toBeGreaterThan(50)
      }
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

  it.each(['/home', '/login'])(
    '%s 保留运镜和配色，不显示音频授权或缩放滑块',
    async (path) => {
      routeState.path = path
      const mobile = path === '/login'
      const media = window.matchMedia
      vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
        ...media(query),
        matches: mobile && query.includes('pointer: coarse'),
      }))
      const destroy = vi.fn()
      const setCamera = vi.fn()
      const original = engine.createHaloFluxController
      const factory = vi.spyOn(engine, 'createHaloFluxController')
      factory.mockImplementationOnce((...args) => ({
        ...original(...args),
        setCamera,
        destroy,
      }))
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
        expect(wrapper.find('.hf-audio-prompt').exists()).toBe(false)
        await wrapper.get('.hf-color-trigger').trigger('click')
        const pop = wrapper.get('.color-pop')
        expect(pop.findAll('option').map((o) => o.text())).toEqual([
          '自动+手动',
          '自动运镜',
          '手动运镜（不会自动恢复）',
        ])
        await pop.get('select').setValue('manual')
        expect(setCamera).toHaveBeenCalledWith('manual')
        expect(pop.findAll('input[type="range"]')).toHaveLength(0)
        expect(pop.text()).not.toMatch(/缩放|律动|麦克风|灵敏度/)
        document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
        await flushPromises()
        expect(pop.classes()).not.toContain('open')
      } finally {
        wrapper.unmount()
        factory.mockRestore()
      }
      expect(destroy).toHaveBeenCalledTimes(1)
    }
  )

  it('limits manual takeover to the stage and eases back after 30 seconds', () => {
    const canvas = document.createElement('canvas')
    const input = document.createElement('input')
    document.body.append(canvas, input)
    const cam = { x: 500, y: 300, z: 1 }
    const changed = vi.fn()
    const control = createManualCam(canvas, cam, changed)
    control.setGeometry({ W: 1000, H: 600, cx: 80, cy: 300, R: 400, RO: 440 })
    const wheel = () => new WheelEvent('wheel', { deltaY: -200, cancelable: true, bubbles: true })
    try {
      expect(input.dispatchEvent(wheel())).toBe(true)
      for (const key of ['v', 'r'])
        input.dispatchEvent(new KeyboardEvent('keydown', { key, bubbles: true }))
      expect(changed).not.toHaveBeenCalled()
      expect(canvas.dispatchEvent(wheel())).toBe(false)
      expect(control.step(0.05, 29)).toBe('manual')
      expect(cam.z).toBeGreaterThan(1)
      expect(control.step(0.05, 1)).toBe('return_to_auto')
      control.configure('manual', 2)
      expect(control.step(0.05, 31)).toBe('manual')
      control.configure('auto_only')
      expect(canvas.dispatchEvent(wheel())).toBe(true)
      control.configure('hybrid')
    } finally {
      control.destroy()
      canvas.remove()
      input.remove()
    }
    expect(canvas.dispatchEvent(wheel())).toBe(true)
  })

  it('pans around the ring anchor at 1x and only accepts pinches on the stage', () => {
    const canvas = document.createElement('canvas')
    const input = document.createElement('input')
    vi.spyOn(canvas, 'getBoundingClientRect').mockReturnValue(new DOMRect(0, 0, 1000, 600))
    const cam = { x: 500, y: 300, z: 1 }
    const control = createManualCam(canvas, cam, vi.fn())
    control.setGeometry({ W: 1000, H: 600, cx: 80, cy: 300, R: 300, RO: 340 })
    const move = (clientX: number, clientY: number) => {
      canvas.dispatchEvent(new MouseEvent('pointermove', { clientX, clientY }))
      control.step(2)
    }
    const touch = (target: HTMLElement, type: string, distance: number) => {
      const event = new Event(type, { cancelable: true, bubbles: true })
      const points = [0, distance].map((clientX) => ({ target, clientX, clientY: 0 }))
      Object.defineProperty(event, 'targetTouches', { value: points })
      target.dispatchEvent(event)
      return event.defaultPrevented
    }
    try {
      control.configure('manual', 1)
      move(400, 300)
      expect(cam).toEqual({ x: 500, y: 300, z: 1 })
      move(0, 0)
      expect(cam.x).toBeLessThan(500)
      expect(cam.y).toBeLessThan(300)
      move(1000, 600)
      expect(cam.x).toBeGreaterThan(500)
      expect(cam.y).toBeGreaterThan(300)
      expect(cam.z).toBe(1)
      expect(touch(input, 'touchmove', 100)).toBe(false)
      touch(canvas, 'touchstart', 100)
      expect(touch(canvas, 'touchmove', 200)).toBe(true)
      control.step(2)
      expect(cam.z).toBeCloseTo(2)
    } finally {
      control.destroy()
    }
  })
})
