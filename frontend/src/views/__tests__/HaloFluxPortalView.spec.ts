import * as engine from '../haloflux/halofluxEngine'
import { createHaloAudio } from '../haloflux/halofluxAudio'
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

  it('allocates only 2D canvases at the capped device scale in both themes', async () => {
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
      const checkCaches = () => {
        const count = (w: number, h: number) => surfaces.filter(c => c.width === w && c.height === h).length
        // Four 1x web surfaces and one 1x trail. The original lane uses the 1.5x stage scale.
        expect(count(940, 940)).toBe(5)
        const stage = wrapper.get<HTMLCanvasElement>('.hf-stage-canvas').element
        const lanes = surfaces.filter(c => c !== stage && c.width === 1500 && c.height === 900)
        expect(lanes).toHaveLength(1)
        expect(count(1880, 1880)).toBe(0)
      }
      expect(wrapper.get<HTMLCanvasElement>('.hf-stage-canvas').element.width).toBe(1500)
      checkCaches()
      surfaces.length = 0
      const controller = factory.mock.results[0].value
      controller.setThemeMode(factory.mock.calls[0][2] === 'light' ? 'dark' : 'light')
      checkCaches()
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
    'offers optional audio, retries, and cleans up controls on %s',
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
      const startAudio = vi.fn().mockResolvedValueOnce('missing').mockResolvedValueOnce('ok')
      const stopAudio = vi.fn()
      const setAudioSensitivity = vi.fn()
      const original = engine.createHaloFluxController
      const factory = vi.spyOn(engine, 'createHaloFluxController')
      factory.mockImplementationOnce((...args) => ({
        ...original(...args),
        setCamera,
        startAudio,
        stopAudio,
        setAudioSensitivity,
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
        expect(wrapper.get('.hf-audio-prompt').text()).toContain('开启实时音乐律动？')
        expect(wrapper.get('.hf-audio-prompt button').text()).toBe(
          mobile ? '开启麦克风律动' : '开启律动'
        )
        expect(startAudio).not.toHaveBeenCalled()
        if (path === '/login')
          document.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
        else await wrapper.get('.hf-audio-prompt button:last-child').trigger('click')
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
        const sliders = pop.findAll('input[type="range"]')
        expect(sliders).toHaveLength(1)
        expect(pop.text()).not.toContain('缩放')
        await sliders[0].setValue('1.4')
        expect(setAudioSensitivity).toHaveBeenCalledWith(1.4)
        const toggle = pop.get('.hf-control-group button')
        await toggle.trigger('click')
        await flushPromises()
        expect(pop.text()).toContain(mobile ? '未检测到麦克风音频' : '未收到音频')
        await toggle.trigger('click')
        await flushPromises()
        expect(toggle.text()).toBe('关闭律动')
        expect(startAudio).toHaveBeenCalledWith(mobile ? 'mic' : 'system')
      } finally {
        wrapper.unmount()
        factory.mockRestore()
      }
      expect(destroy).toHaveBeenCalledTimes(1)
    }
  )

  it('stops late streams and closes active analysis without monitoring capture', async () => {
    const audio = createHaloAudio(vi.fn())
    const stop = vi.fn()
    const track = { stop }
    const stream = {
      getTracks: () => [track],
      getAudioTracks: () => [track],
      getVideoTracks: () => [],
    }
    const getDisplayMedia = vi.fn().mockResolvedValue(stream)
    const getUserMedia = vi.fn().mockResolvedValue(stream)
    const connect = vi.fn()
    const close = vi.fn().mockResolvedValue(undefined)
    const fft = {
      frequencyBinCount: 512,
      getByteFrequencyData: (data: Uint8Array) => data.fill(200),
    }
    vi.stubGlobal('navigator', { mediaDevices: { getDisplayMedia, getUserMedia } })
    vi.stubGlobal(
      'AudioContext',
      class {
        sampleRate = 48000
        createMediaStreamSource() {
          return { connect, disconnect: vi.fn() }
        }
        createAnalyser() {
          return fft
        }
        resume = vi.fn()
        close = close
      }
    )
    try {
      const pending = audio.start('system')
      audio.stopCapture()
      expect(await pending).toBe('cancelled')
      expect(stop).toHaveBeenCalledTimes(1)
      expect(await audio.start('mic')).toBe('ok')
      expect(connect).toHaveBeenCalledTimes(1)
      expect(connect).toHaveBeenCalledWith(fft)
      audio.update(0.1)
      expect(audio.beatPulse).toBeGreaterThan(0)
      expect(audio.sampleRim(1)).toBeGreaterThan(0)
      fft.getByteFrequencyData = (data) => data.fill(0)
      audio.update(2)
      expect(audio.activity).toBe(0)
      audio.destroy()
      expect(close).toHaveBeenCalledTimes(1)
      expect(stop).toHaveBeenCalledTimes(2)
    } finally {
      audio.destroy()
      vi.unstubAllGlobals()
    }
  })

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
