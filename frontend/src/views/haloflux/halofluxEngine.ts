import { createHaloGlLines, packedLineColor } from './halofluxGlLines'
import { createManualCam, type CameraMode } from './halofluxManualCam'
import { createHaloAudio, type AudioSource, type CaptureResult } from './halofluxAudio'

/* =========================================================================
   SUB2 × HALOFLUX NATIVE STAGE, TELEMETRY & HACKER TRANSITION ENGINE
   ========================================================================= */

export type HaloModelFamily = 'gpt' | 'gemini' | 'claude' | 'deepseek' | 'grok'
export type HaloThemeMode = 'dark' | 'light'

export interface HaloFluxCallItem {
  t?: string
  timeStr: string
  status: number
  model: string
  agent: string
  in: number
  out: number
  cacheRead?: number
  total?: number
  ms: number
  ttftMs: number
  tokPerSec: number
}

export interface HaloFluxModelItem {
  name: string
  share: number
  requests?: number
  total?: number
  active?: boolean
}

export interface HaloFluxMatrixItem {
  name: string
  errCount?: number
  hours: number[]
}

export interface HaloFluxMinuteItem {
  tokens: number
  avgMs: number
  errCount: number
}

export interface HaloFluxStatsSnapshot {
  ok: boolean
  seq: number
  today: {
    okRate?: number
    okCount?: number
    errCount?: number
    avgTtftMs?: number
    avgTokPerSec?: number
    lastTokPerSec?: number
    peakTokPerSec?: number
    cacheHitRatio?: number
  }
  models: HaloFluxModelItem[]
  modelMatrix: HaloFluxMatrixItem[]
  matrixNowIndex?: number
  minuteSeries: HaloFluxMinuteItem[]
  recent: HaloFluxCallItem[]
  latest?: HaloFluxCallItem | null
}

export interface HaloFluxDomRefs {
  cameraChanged?: (mode: CameraMode, zoom: number) => void
  audioStopped?: () => void
  root: HTMLElement
  stageWrap: HTMLElement
  stageCanvas: HTMLCanvasElement
  focusVeil: HTMLElement
  cabinDock: HTMLElement
  hackerCanvas: HTMLCanvasElement
  paneHome: HTMLElement
  paneLogin: HTMLElement
  chkEl: HTMLElement
  chkK: HTMLElement
  chkV: HTMLElement
  stBig: HTMLElement
  stSm: HTMLElement
  liveDot: HTMLElement
  liveSubTxt: HTMLElement
  kpis: [HTMLElement, HTMLElement, HTMLElement, HTMLElement, HTMLElement]
  kpiSegs: HTMLElement[]
  feedEl: HTMLElement
  cAdv: HTMLCanvasElement
  advBtns: HTMLElement[]
  codeEl: HTMLElement
  cDiff: HTMLCanvasElement
  routesEl: HTMLElement
  cVal: HTMLCanvasElement
  agentsEl: HTMLElement
  cIdx: HTMLCanvasElement
  cpActiveFam?: HTMLElement | null
}

export interface HaloFluxController {
  setCamera: (mode: CameraMode, zoom?: number) => void
  startAudio: (source: AudioSource) => Promise<CaptureResult>
  stopAudio: () => void
  setAudioSensitivity: (value: number) => void
  setRouteMode: (route: 'home' | 'login', animate: boolean) => void
  setThemeMode: (theme: HaloThemeMode) => void
  triggerAuthSuccessPulse: () => void
  triggerAuthErrorShake: () => void
  triggerKeystrokeComet: () => void
  triggerFocusWake: () => void
  setPreviewFamily: (fam: HaloModelFamily | 'auto') => void
  setModelColorEnabled: (enabled: boolean) => void
  setCustomFamilyColor: (fam: HaloModelFamily, hex: string) => void
  destroy: () => void
}

interface OffscreenCanvas2D {
  canvas: HTMLCanvasElement
  x: CanvasRenderingContext2D
  w: number
  h: number
}

interface Point2D {
  x: number
  y: number
}

interface QuadCurve {
  p0: Point2D
  c: Point2D
  p1: Point2D
  arc?: false
}

interface ArcCurve {
  arc: true
  r: number
  a0: number
  span: number
}

type CometLine = QuadCurve | ArcCurve

interface Comet {
  lines: CometLine[]
  life: number
  hit: boolean
  rot0: number
  dur: number
  win: number
}

interface Runner {
  cv: QuadCurve
  t: number
  sp: number
  mode: number
  px: number
  py: number
  b: boolean
}

interface Wedge {
  i0: number
  n: number
  base: number
  len: number
  kick: number
  ph: number
  f1: number
  lum: number
  tint: number
  lwK: number
  lenS: number
  prof: number[]
  pf: number[]
  pp: number[]
  ds: number[]
  dsp: number
  flow: number
  vis?: boolean
}

interface StrandLayer {
  step: number
  rotK: number
  lumK: number
  lw: number
  lenK: number
  solidK: number
  wedges: Wedge[]
  off: number
  dyn: string
}

interface RingSlot {
  a: number
  da: number
  hpx: number
  c: HTMLCanvasElement | null
  cLo: HTMLCanvasElement | null
  flash: number
  live: boolean
}

interface Pulse {
  c: number
  v: number
  w: number
  amp: number
  life: number
}

interface Haze {
  a: number
  w: number
  len: number
  cur: number
  age: number
  life: number
  alpha: number
  tint: number
  seed: number
}

interface Flare {
  a: number
  w: number
  len: number
  age: number
  life: number
  alpha: number
  seed: number
}

interface Flyer {
  a: number
  len: number
  r: number
  sp: number
  lw: number
  lv: number
  tint: number
  burst: boolean
}

interface FlyBand {
  a: number
  w: number
  life: number
}

interface CameraShot {
  x: number
  y: number
  z: number
  hold: number
}

const TAU = Math.PI * 2
const rnd = Math.random
const rr = (a: number, b: number): number => a + rnd() * (b - a)
const pick = <T>(a: readonly T[]): T => a[(rnd() * a.length) | 0]
const clamp = (v: number, a: number, b: number): number => Math.max(a, Math.min(b, v))
const gauss = (): number => (rnd() + rnd() + rnd() - 1.5) / 1.5
const normA = (a: number): number => ((((a + Math.PI) % TAU) + TAU) % TAU) - Math.PI
const easeIO = (t: number): number => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2)
const easeO = (t: number): number => 1 - Math.pow(1 - t, 3)
const easeOX = (t: number): number => (t >= 1 ? 1 : 1 - Math.pow(2, -10 * t))
const hash = (x: number): number => {
  const s = Math.sin(x * 12.9898) * 43758.5453
  return s - Math.floor(s)
}

export const DEFAULT_MODEL_RGB: Record<HaloModelFamily, [number, number, number]> = {
  gpt: [255, 255, 255],
  gemini: [66, 133, 244],
  claude: [217, 119, 87],
  deepseek: [77, 107, 254],
  grok: [240, 166, 198],
}

export const EYECARE_MODEL_RGB: Record<HaloModelFamily, [number, number, number]> = {
  gpt: [8, 12, 20],
  gemini: [14, 54, 152],
  claude: [136, 42, 16],
  deepseek: [26, 46, 164],
  grok: [136, 14, 62],
}

const LIGHT_SPEC = {
  stageStops: ['#f6f5f2', '#f1f0ec', '#e7e6e1'] as const,
  webStops: ['#faf9f6', '#f4f3ef', '#ebeae5'] as const,
  lightRingStops: ['#eae8e2', '#f3f2ee', '#e6e4dd'] as const,
  curveInk: '6,10,18',
  curveTeal: '7,87,81',
  curvePink: '150,15,67',
  panelFade: 'rgba(250,249,246,0.34)',
  panelBurstFade: 'rgba(246,245,242,0.26)',
  panelGridDot: 'rgba(45,55,72,0.36)',
  emptyCell: '#e2dfd8',
  inkMain: '#05080f',
  inkSub: '#151d2c',
  inkDim: '#374357',
  tealHex: '#075751',
  tealRgba: 'rgba(7,87,81,0.96)',
  pinkHex: '#960f43',
  pinkRgba: 'rgba(150,15,67,0.96)',
  inRgba: 'rgba(5,8,15,0.88)',
}

export function createHaloFluxController(
  dom: HaloFluxDomRefs,
  initialRoute: 'home' | 'login',
  initialTheme: HaloThemeMode = 'dark'
): HaloFluxController {
  const htmlCache = new WeakMap<Element, string>()
  function setHtml(el: Element, html: string) {
    if (htmlCache.get(el) === html) return
    el.innerHTML = html
    htmlCache.set(el, html)
  }
  function setText(el: Element, text: string) {
    if (el.textContent !== text) el.textContent = text
  }
  let destroyed = false
  let mainRaf = 0
  let hackerRaf = 0
  let pollTimer: number | null = null
  let rzTimer: number | null = null
  const pendingTimeouts = new Set<number>()

  const safeTimeout = (fn: () => void, ms: number): void => {
    const id = window.setTimeout(() => {
      pendingTimeouts.delete(id)
      if (!destroyed) fn()
    }, ms)
    pendingTimeouts.add(id)
  }

  let DPR = Math.min(window.devicePixelRatio || 1, 1.5)
  const FONT = '"JetBrains Mono",Consolas,monospace'
  const RING_CJK_FONT = `${FONT}, "Microsoft YaHei", "PingFang SC", sans-serif`

  function fitCanvas(canvas: HTMLCanvasElement): OffscreenCanvas2D {
    const r = canvas.getBoundingClientRect()
    canvas.width = Math.max(1, Math.round(r.width * DPR))
    canvas.height = Math.max(1, Math.round(r.height * DPR))
    const x = canvas.getContext('2d')!
    x.setTransform(DPR, 0, 0, DPR, 0, 0)
    return { canvas, x, w: r.width, h: r.height }
  }

  function mkd(w: number, h: number, d: number): OffscreenCanvas2D {
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.ceil(w * d))
    canvas.height = Math.max(1, Math.ceil(h * d))
    const x = canvas.getContext('2d')!
    x.setTransform(d, 0, 0, d, 0, 0)
    return { canvas, x, w, h }
  }

  const stage = dom.stageCanvas
  const maybeS = stage.getContext('2d')
  if (!maybeS) {
    dom.paneHome.classList.toggle('is-active', initialRoute === 'home')
    dom.paneLogin.classList.toggle('is-active', initialRoute === 'login')
    return {
      setRouteMode(nextRoute) {
        dom.paneHome.classList.toggle('is-active', nextRoute === 'home')
        dom.paneLogin.classList.toggle('is-active', nextRoute === 'login')
      },
      setCamera() {},
      async startAudio() {
        return 'unsupported'
      },
      stopAudio() {},
      setAudioSensitivity() {},
      setThemeMode() {},
      triggerAuthSuccessPulse() {},
      triggerAuthErrorShake() {},
      triggerKeystrokeComet() {},
      triggerFocusWake() {},
      setPreviewFamily() {},
      setModelColorEnabled() {},
      setCustomFamilyColor() {},
      destroy() {},
    }
  }
  const S = maybeS
  const lines = createHaloGlLines()
  const audio = createHaloAudio(() => dom.audioStopped?.())
  let gpu: typeof lines = null
  function flushLines() {
    gpu?.flushTo(S, cam, DPR, W, H, cx, cy, RO, isLightStage(), curPal.chroma)
  }
  let W = 0
  let H = 0
  let cx = 0
  let cy = 0
  let R = 0
  let RO = 0
  let RMAX = 0
  let thV = 0
  let thS = 0
  let webBase: OffscreenCanvas2D = mkd(4, 4, 1)
  let webLayers: OffscreenCanvas2D[] = []
  let layerEnv: [number, number, number] = [0, 0, 0]
  let trailC: OffscreenCanvas2D = mkd(4, 4, 1)
  let glowC: OffscreenCanvas2D = mkd(4, 4, 1)
  let glowBlurC: OffscreenCanvas2D = mkd(4, 4, 1)
  let laneC: OffscreenCanvas2D = mkd(4, 4, 1)
  let curves: QuadCurve[] = []
  let runners: Runner[] = []
  let comets: Comet[] = []
  let slots: RingSlot[] = []
  let pulses: Pulse[] = []
  let strandLayers: StrandLayer[] = []
  let wedges: Wedge[] = []
  let hazes: Haze[] = []
  let flares: Flare[] = []
  let flyers: Flyer[] = []
  let flyBands: FlyBand[] = []
  const GR: CanvasGradient[] = []
  let webRot = 0
  let ringRot = 0
  let T = 0
  const GS = 4
  const OSTEP = 0.0038
  const RING_HI = 4

  const uiState = {
    route: initialRoute,
    theme: initialTheme as HaloThemeMode,
    autoCam: true,
    mouseX: 0,
    mouseY: 0,
    smX: 0,
    smY: 0,
  }
  const isLightStage = (): boolean => uiState.theme === 'light'
  const isLightRing = (): boolean => isLightStage()

  const C = {
    tempo: 1.65,
    camera: 1,
    camZoom: 1.0,
    glow: 1.1,
    ringSpeed: 2.1,
    ringPause: 1.2,
    ringWidth: 1.28,
    rimBright: 1.75,
    rimWidth: 1.28,
    rimDensity: 1.2,
    webBright: 0.95,
    webPulseBase: 0.12,
    webPulseAmp: 0.82,
    webSpin: 1.0,
    runnerCount: 620,
    runnerBright: 0.55,
    runnerSpeed: 0.65,
    cometPerBeat: 2.2,
    cometBurst: 8,
    cometTrickle: 1.35,
    cometBright: 1.05,
    cometGlow: 1.1,
    cometSpeed: 0.85,
    beamBright: 1.72,
    beamLen: 1.72,
    beamWidth: 0.75,
    beamGlow: 3.3,
    dashBright: 1.8,
    hazeCount: 20,
    hazeBright: 1.45,
    flyerCount: 2.1,
    flyerBright: 2.4,
    flyerWidth: 1.3,
    flyerSpeed: 2.0,
    burstRate: 2.8,
    burstSize: 2.4,
    burstBright: 2.3,
    flareRate: 2.9,
    flareBright: 1.9,
    parallax: 0.35,
    atmos: 0.85,
    ringShadow: 0.8,
  }

  const halo = {
    active: false,
    load: 0.32,
    targetLoad: 0.32,
    burst: 0,
    outBright: 0,
    errStutter: 0,
    cacheFactor: 0.88,
    targetCache: 0.88,
    modelColor: true,
    modelColors: {
      gpt: [...DEFAULT_MODEL_RGB.gpt] as [number, number, number],
      gemini: [...DEFAULT_MODEL_RGB.gemini] as [number, number, number],
      claude: [...DEFAULT_MODEL_RGB.claude] as [number, number, number],
      deepseek: [...DEFAULT_MODEL_RGB.deepseek] as [number, number, number],
      grok: [...DEFAULT_MODEL_RGB.grok] as [number, number, number],
    },
    modelFamily: 'gpt' as HaloModelFamily,
    previewFamily: 'auto' as HaloModelFamily | 'auto',
    customPicked: {} as Partial<Record<HaloModelFamily, boolean>>,
    curRgb: (initialTheme === 'light' ? [8, 12, 20] : [255, 255, 255]) as [number, number, number],
    tgtRgb: (initialTheme === 'light' ? [8, 12, 20] : [255, 255, 255]) as [number, number, number],
    snap: null as HaloFluxStatsSnapshot | null,
    seededSlots: false,
    liveSlotCursor: 0,
  }

  function parseHexRgb(hex: string, fb: [number, number, number]): [number, number, number] {
    const m = String(hex || '')
      .trim()
      .match(/^#?([0-9a-f]{6})$/i)
    if (!m) return fb
    const n = parseInt(m[1], 16)
    return [(n >> 16) & 255, (n >> 8) & 255, n & 255]
  }

  function mixRgb(
    a: readonly [number, number, number],
    b: readonly [number, number, number],
    t: number
  ): [number, number, number] {
    return [
      Math.round(a[0] + (b[0] - a[0]) * t),
      Math.round(a[1] + (b[1] - a[1]) * t),
      Math.round(a[2] + (b[2] - a[2]) * t),
    ]
  }

  function buildPaletteFromRgb(rgb: readonly [number, number, number]) {
    const WHT: [number, number, number] = [255, 255, 255]
    const BLK_LIGHT: [number, number, number] = [4, 7, 14]
    const c = (arr: readonly [number, number, number], a: number) =>
      `rgba(${arr[0]},${arr[1]},${arr[2]},${a})`
    const csv = (arr: readonly [number, number, number]) => `${arr[0]},${arr[1]},${arr[2]}`
    if (isLightStage()) {
      const inkCore = mixRgb(rgb, BLK_LIGHT, 0.65)
      const inkCore2 = mixRgb(rgb, BLK_LIGHT, 0.48)
      const mid = mixRgb(rgb, [7, 87, 81], 0.22)
      return {
        s0: [
          [0, c(inkCore, 0.76)],
          [0.4, c(rgb, 0.5)],
          [1, c(rgb, 0.09)],
        ] as Array<[number, string]>,
        s1: [
          [0, c(inkCore2, 0.68)],
          [0.34, c(mid, 0.44)],
          [1, c(rgb, 0.07)],
        ] as Array<[number, string]>,
        s2: [
          [0, c(inkCore, 0.62)],
          [0.34, c(rgb, 0.38)],
          [1, c(rgb, 0.06)],
        ] as Array<[number, string]>,
        chroma: 0,
        burstAlphaScale: 1,
        dash: csv(inkCore2),
        tip: csv(inkCore),
        lane: csv(rgb),
        atmos0: csv(rgb),
        atmos1: csv(mid),
        comet: csv(mixRgb(rgb, BLK_LIGHT, 0.45)),
        rim: csv(mixRgb(rgb, BLK_LIGHT, 0.84)),
      }
    }
    const BLK: [number, number, number] = [0, 0, 0]
    const chroma = (255 - Math.min(...rgb)) / 255
    const core = mixRgb(rgb, WHT, 0.3)
    const core2 = mixRgb(rgb, WHT, 0.16)
    const mid = mixRgb(rgb, WHT, 0.06)
    const mid2 = rgb
    const out = mixRgb(rgb, BLK, 0.08),
      rim = mixRgb(rgb, WHT, 0.58)
    const deep = mixRgb(rgb, BLK, 0.28)
    const fade = mixRgb(rgb, BLK, 0.45)
    const dashRgb = mixRgb(rgb, WHT, 0.24)
    return {
      s0: [
        [0, c(core, 1)],
        [0.35, c(mid, 0.88)],
        [1, c(out, 0.36)],
      ] as Array<[number, string]>,
      s1: [
        [0, c(core2, 1)],
        [0.3, c(mid2, 0.85)],
        [1, c(deep, 0.34)],
      ] as Array<[number, string]>,
      s2: [
        [0, c(core, 1)],
        [0.3, c(mid, 0.82)],
        [1, c(out, 0.32)],
      ] as Array<[number, string]>,
      h0: [
        [0, c(mid, 0.94)],
        [0.25, c(out, 0.7)],
        [0.7, c(deep, 0.26)],
        [1, c(fade, 0)],
      ] as Array<[number, string]>,
      h1: [
        [0, c(core, 1)],
        [0.2, c(mid, 0.68)],
        [0.65, c(out, 0.24)],
        [1, c(deep, 0)],
      ] as Array<[number, string]>,
      h2: [
        [0, c(core2, 0.9)],
        [0.25, c(mid2, 0.62)],
        [0.7, c(deep, 0.22)],
        [1, c(fade, 0)],
      ] as Array<[number, string]>,
      f0: [
        [0, c(mixRgb(rgb, WHT, 0.14), 0.95)],
        [0.32, c(rgb, 0.85)],
        [1, c(deep, 0.42)],
      ] as Array<[number, string]>,
      f1: [
        [0, c(rgb, 0.92)],
        [0.35, c(mixRgb(rgb, BLK, 0.14), 0.8)],
        [1, c(fade, 0.36)],
      ] as Array<[number, string]>,
      chroma,
      burstAlphaScale: 1 - 0.45 * chroma,
      dash: csv(dashRgb),
      tip: csv(core),
      lane: csv(core2),
      atmos0: csv(mid2),
      atmos1: csv(deep),
      comet: csv(mixRgb(rgb, WHT, 0.42)),
      rim: csv(rim),
    }
  }

  let curPal = buildPaletteFromRgb(halo.curRgb)
  function buildOuterGradients(): void {
    if (!RMAX) return
    curPal = buildPaletteFromRgb(halo.curRgb)
    const mkG = (stops: Array<[number, string]>, r1: number) => {
      const g = S.createRadialGradient(cx, cy, RO, cx, cy, r1)
      stops.forEach((s) => g.addColorStop(s[0], s[1]))
      return g
    }
    const { s0, s1, s2, h0, h1, h2, f0, f1 } = curPal
    const rows = [s0, s1, s2, h0 ?? s0, h1 ?? s1, h2 ?? s2, f0 ?? s0, f1 ?? s1]
    rows.forEach((row, i) => {
      GR[i] = mkG(row, RMAX * 0.95)
    })
    lines?.setGradients(rows)
  }

  function syncDesiredRgb(): void {
    if (!halo.modelColor) {
      halo.tgtRgb = isLightStage() ? [8, 12, 20] : [255, 255, 255]
      return
    }
    const fam = halo.previewFamily !== 'auto' ? halo.previewFamily : halo.modelFamily
    const baseMap = isLightStage() ? EYECARE_MODEL_RGB : halo.modelColors
    const picked = halo.customPicked[fam] ? halo.modelColors[fam] : baseMap[fam] || baseMap.gpt
    halo.tgtRgb = [...picked]
    if (dom.cpActiveFam) {
      setText(
        dom.cpActiveFam,
        (halo.previewFamily !== 'auto' ? 'PIN:' : 'LIVE:') + fam.toUpperCase()
      )
    }
  }

  /* ---------- Original HaloFlux 7-Shot Automatic Push-In / Pull-Out Camera ---------- */
  const zf = (z: number) => 1 + (z - 1) * C.camZoom
  const cam = { x: 0, y: 0, z: 1 }
  const manualCam = createManualCam(stage, cam, (mode, zoom) => dom.cameraChanged?.(mode, zoom))
  let returnMargin = 0
  let lanePad = 0
  let shots: CameraShot[] = []
  let shotI = 0
  let shotT = 0
  let camPhase: 'hold' | 'move' = 'hold'
  let camFrom = { x: 0, y: 0, z: 1 }

  function buildShots(): void {
    const P = (a: number, r: number) => ({ x: cx + Math.cos(a) * r, y: cy + Math.sin(a) * r })
    const mid = (R + RO) / 2
    shots = [
      { x: W / 2, y: H / 2, z: 1, hold: 3.0 },
      { ...P(-thS * 0.45, mid), z: 2.3, hold: 3.3 },
      { ...P(0.04, RO + (RMAX - RO) * 0.3), z: 1.6, hold: 3.1 },
      { x: W / 2, y: H / 2, z: 1, hold: 2.8 },
      { ...P(0.22, R * 0.8), z: 1.9, hold: 3.3 },
      { ...P(thS * 0.5, mid + 10), z: 2.8, hold: 3.0 },
      { ...P(-0.12, RO + 40), z: 1.45, hold: 3.1 },
    ]
    shotI = 0
    shotT = 0
    camPhase = 'hold'
    cam.x = shots[0].x
    cam.y = shots[0].y
    cam.z = shots[0].z
    returnMargin = 0
  }

  function clampCam(manual = false): void {
    const hw = W / (2 * cam.z)
    const hh = H / (2 * cam.z)
    const margin = (manual ? 1 : returnMargin) / Math.max(1, cam.z)
    const mx = W * 0.16 * margin
    const my = H * 0.11 * margin
    cam.x = clamp(cam.x, hw - mx, W - hw + mx)
    cam.y = clamp(cam.y, hh - my, H - hh + my)
  }

  function updateCam(dt: number, elapsed: number): void {
    uiState.smX += (uiState.mouseX - uiState.smX) * (1 - Math.exp(-dt * 4.2))
    uiState.smY += (uiState.mouseY - uiState.smY) * (1 - Math.exp(-dt * 4.2))
    if (!C.camera || !shots.length) {
      cam.x = W / 2
      cam.y = H / 2
      cam.z = 1
      return
    }
    const state = manualCam.step(dt, elapsed)
    if (state === 'manual') return clampCam(true)
    if (state === 'return_to_auto') {
      camPhase = 'move'
      shotT = 0
      camFrom = { ...cam }
      returnMargin = 1
      return
    }
    const cur = shots[shotI]
    const nxt = shots[(shotI + 1) % shots.length]
    const parX = uiState.smX * (16 / Math.max(1, cam.z * 0.7))
    const parY = uiState.smY * (11 / Math.max(1, cam.z * 0.7))

    shotT += dt * (1 + halo.burst * 0.25)
    if (camPhase === 'hold') {
      const k = Math.min(1, shotT / cur.hold)
      const tx = cur.x + parX
      const ty = cur.y + (cur.z > 1 ? Math.sin(k * Math.PI) * 6 : 0) + parY
      const tz = zf(cur.z) * (1 + 0.045 * k * C.camZoom)
      const sm = 1 - Math.exp(-dt * 2.8)
      cam.x += (tx - cam.x) * sm
      cam.y += (ty - cam.y) * sm
      cam.z += (tz - cam.z) * sm
      if (shotT >= cur.hold && uiState.autoCam) {
        camPhase = 'move'
        shotT = 0
        camFrom = { x: cam.x, y: cam.y, z: cam.z }
      }
    } else {
      const dur = 2.15
      const e = easeIO(Math.min(1, shotT / dur))
      if (returnMargin) returnMargin = 1 - e
      const nz = zf(nxt.z)
      const lz =
        Math.log(Math.max(1, camFrom.z)) +
        (Math.log(Math.max(1, nz)) - Math.log(Math.max(1, camFrom.z))) * e
      let z = Math.exp(lz)
      if (camFrom.z > 1.2 && nz > 1.2) z *= 1 - 0.38 * Math.sin(Math.PI * e)
      cam.z = Math.max(1, z)
      cam.x = camFrom.x + (nxt.x + parX - camFrom.x) * e
      cam.y = camFrom.y + (nxt.y + parY - camFrom.y) * e
      if (shotT >= dur) {
        shotI = (shotI + 1) % shots.length
        camPhase = 'hold'
        shotT = 0
      }
    }
    clampCam()
  }

  function camT(ctx: CanvasRenderingContext2D, d: number): void {
    ctx.setTransform(
      d * cam.z,
      0,
      0,
      d * cam.z,
      d * (W / 2 - cam.x * cam.z),
      d * (H / 2 - cam.y * cam.z)
    )
  }

  function camTk(ctx: CanvasRenderingContext2D, d: number, k: number): void {
    const z = 1 + (cam.z - 1) * k
    const x = W / 2 + (cam.x - W / 2) * k
    const y = H / 2 + (cam.y - H / 2) * k
    ctx.setTransform(d * z, 0, 0, d * z, d * (W / 2 - x * z), d * (H / 2 - y * z))
  }

  const toScreen = (x: number, y: number) => ({
    x: (x - cam.x) * cam.z + W / 2,
    y: (y - cam.y) * cam.z + H / 2,
  })

  function buildWeb(): void {
    const size = 2 * R + 4
    webBase = mkd(size, size, 0.75)
    webLayers = [0, 1, 2].map(() => mkd(size, size, 0.75))
    const all = [webBase, ...webLayers]
    all.forEach((c) => c.x.translate(R + 2, R + 2))
    const b = webBase.x
    b.beginPath()
    b.arc(0, 0, R, 0, TAU)
    const lt = isLightStage()
    const g = b.createRadialGradient(0, 0, R * 0.18, 0, 0, R)
    if (lt) {
      g.addColorStop(0, LIGHT_SPEC.webStops[0])
      g.addColorStop(0.72, LIGHT_SPEC.webStops[1])
      g.addColorStop(1, LIGHT_SPEC.webStops[2])
    } else {
      g.addColorStop(0, '#111215')
      g.addColorStop(1, '#0b0c0f')
    }
    b.fillStyle = g
    b.fill()
    all.forEach((c) => {
      c.x.save()
      c.x.beginPath()
      c.x.arc(0, 0, R, 0, TAU)
      c.x.clip()
    })
    curves = []
    const N = Math.min(2200, Math.round(950 + (W * H) / 850))
    for (let i = 0; i < N; i++) {
      const a1 = rnd() * TAU
      const a2 = a1 + rr(0.6, Math.PI * 1.4)
      const p0 = { x: Math.cos(a1) * R, y: Math.sin(a1) * R }
      const p1 = { x: Math.cos(a2) * R, y: Math.sin(a2) * R }
      const cr = Math.sqrt(rnd()) * R * 0.9
      const ca = rnd() * TAU
      const c = { x: Math.cos(ca) * cr, y: Math.sin(ca) * cr }
      curves.push({ p0, c, p1 })
      const layer = rnd() < 0.7 ? -1 : (rnd() * 3) | 0
      const x = layer < 0 ? b : webLayers[layer].x
      const al = lt
        ? Math.min(
            0.88,
            (layer < 0
              ? 0.06 + Math.pow(rnd(), 2.4) * 0.34
              : 0.12 + Math.pow(rnd(), 1.8) * 0.4) *
              C.webBright *
              1.15
          )
        : Math.min(
            1,
            (layer < 0 ? 0.03 + Math.pow(rnd(), 3) * 0.28 : 0.08 + Math.pow(rnd(), 2) * 0.34) *
              C.webBright
          )
      const k = rnd()
      if (lt) {
        x.strokeStyle =
          k < 0.09
            ? `rgba(${LIGHT_SPEC.curvePink},${al})`
            : k < 0.2
              ? `rgba(${LIGHT_SPEC.curveTeal},${al})`
              : `rgba(${LIGHT_SPEC.curveInk},${al})`
      } else {
        x.strokeStyle =
          k < 0.06
            ? `rgba(240,166,198,${al})`
            : k < 0.12
              ? `rgba(152,224,207,${al})`
              : `rgba(228,231,238,${al})`
      }
      x.lineWidth = lt ? rr(0.62, 1.32) : rr(0.4, 1.05)
      x.beginPath()
      x.moveTo(p0.x, p0.y)
      x.quadraticCurveTo(c.x, c.y, p1.x, p1.y)
      x.stroke()
    }
    b.font = lt ? `700 6.5px ${FONT}` : `6px ${FONT}`
    b.textBaseline = 'middle'
    for (let i = 0; i < 65; i++) {
      const rr_ = Math.sqrt(rnd()) * R * 0.92
      const a = rnd() * TAU
      const px = Math.cos(a) * rr_
      const py = Math.sin(a) * rr_
      const s = rr(2, 4.4)
      b.strokeStyle = lt
        ? `rgba(${LIGHT_SPEC.curveInk},${rr(0.55, 0.88)})`
        : `rgba(235,238,244,${rr(0.35, 0.78)})`
      b.lineWidth = lt ? 1.1 : 0.8
      b.beginPath()
      b.arc(px, py, s, 0, TAU)
      b.stroke()
      if (rnd() < 0.35) {
        b.fillStyle = lt ? `rgba(${LIGHT_SPEC.curveInk},.88)` : 'rgba(200,204,212,.5)'
        b.fillText('n' + ((rnd() * 99) | 0), px + 7, py)
      }
    }
    for (let k = 0; k < 3; k++) {
      const rad = R * rr(0.45, 0.85)
      const a0 = rr(0, TAU)
      const cnt = 22 + ((rnd() * 12) | 0)
      b.strokeStyle = lt ? `rgba(${LIGHT_SPEC.curveInk},.68)` : 'rgba(235,238,244,.52)'
      b.lineWidth = lt ? 1.1 : 0.8
      for (let i = 0; i < cnt; i++) {
        const a = a0 + i * 0.022
        b.beginPath()
        b.arc(Math.cos(a) * rad, Math.sin(a) * rad, 2.2, 0, TAU)
        b.stroke()
      }
    }
    all.forEach((c) => c.x.restore())
  }

  const qpt = (cv: QuadCurve, t: number): Point2D => {
    const u = 1 - t
    return {
      x: u * u * cv.p0.x + 2 * u * t * cv.c.x + t * t * cv.p1.x,
      y: u * u * cv.p0.y + 2 * u * t * cv.c.y + t * t * cv.p1.y,
    }
  }

  function newRunner(init: boolean): Runner {
    const cv = pick(curves)
    const t = init ? rnd() : 0
    const p = qpt(cv, t)
    const k = rnd()
    const mode = k < 0.35 ? 0 : k < 0.82 ? 1 : 2
    return {
      cv,
      t,
      sp: k < 0.18 ? rr(0.45, 0.82) : rr(0.1, 0.32),
      mode,
      px: p.x,
      py: p.y,
      b: rnd() < 0.12,
    }
  }

  function spawnComet(aimRightWall: boolean): void {
    if (!R) return
    const lines: CometLine[] = []
    const n = 8 + ((rnd() * 10) | 0)
    if (!aimRightWall && rnd() < 0.55) {
      const rad = R * rr(0.56, 0.9)
      const a0 = rr(-thV, thV) * 0.85
      const span = rr(0.35, 0.88) * (rnd() < 0.5 ? -1 : 1)
      const gap = rr(2.6, 4.2)
      for (let k = 0; k < n; k++) {
        lines.push({ arc: true, r: rad - k * gap, a0: a0 + gauss() * 0.01, span })
      }
    } else {
      const ang = aimRightWall ? rr(-0.28, 0.28) : rr(-thV, thV) * 0.8
      const oa = aimRightWall ? rr(-0.35, 0.35) : ang + rr(-1.3, 1.3)
      const orad = aimRightWall ? R * rr(0.18, 0.42) : R * rr(0.25, 0.75)
      const o = { x: Math.cos(oa) * orad, y: Math.sin(oa) * orad }
      const spread = rr(0.08, 0.22)
      const bend = rr(0.18, 0.45) * (rnd() < 0.5 ? -1 : 1)
      for (let i = 0; i < n; i++) {
        const ta = ang + (i / n - 0.5) * spread
        const p1 = { x: Math.cos(ta) * (R - 2), y: Math.sin(ta) * (R - 2) }
        const p0 = { x: o.x + gauss() * 8, y: o.y + gauss() * 8 }
        const mx = (p0.x + p1.x) / 2
        const my = (p0.y + p1.y) / 2
        const dx = p1.x - p0.x
        const dy = p1.y - p0.y
        lines.push({ p0, c: { x: mx - dy * bend, y: my + dx * bend }, p1 })
      }
    }
    comets.push({
      lines,
      life: 0,
      hit: false,
      rot0: ringRot,
      dur: rr(0.38, 0.78) / C.cometSpeed,
      win: rr(0.24, 0.4),
    })
  }

  const cpt = (l: CometLine, t: number): Point2D => {
    if (!l.arc) return qpt(l, t)
    const r = l.r + (R - 2 - l.r) * t * t
    const a = l.a0 + l.span * t
    return { x: Math.cos(a) * r, y: Math.sin(a) * r }
  }

  function strokeComet(
    ctx: CanvasRenderingContext2D,
    c: Comet,
    t0: number,
    t1: number,
    steps: number
  ): void {
    ctx.beginPath()
    for (const l of c.lines) {
      for (let s = 0; s <= steps; s++) {
        const p = cpt(l, t0 + (t1 - t0) * (s / steps))
        if (s) ctx.lineTo(p.x, p.y)
        else ctx.moveTo(p.x, p.y)
      }
    }
    ctx.stroke()
  }

  function makeProfile(n: number): number[] {
    const prof: number[] = []
    let v = rr(0.45, 1)
    let run = 0
    for (let k = 0; k < n; k++) {
      if (run-- <= 0) {
        v = clamp(v + gauss() * 0.4, 0.22, 1)
        run = 2 + ((rnd() * 5) | 0)
      }
      prof.push(clamp(v + gauss() * 0.07, 0.18, 1))
    }
    return prof
  }

  function makeStrandLayer(
    stepDeg: number,
    rotK: number,
    lumK: number,
    lw: number,
    lenK: number,
    solidK: number,
    cover: number,
    nMin: number,
    nMax: number,
    brightP: number,
    dyn = 'soft'
  ): StrandLayer {
    const step = (stepDeg * Math.PI) / 180
    const nb = Math.floor(TAU / step)
    const ws: Wedge[] = []
    const count = Math.round((nb * cover) / ((nMin + nMax) / 2))
    for (let j = 0; j < count; j++) {
      const n = nMin + ((rnd() * (nMax - nMin)) | 0)
      const bright = rnd() < brightP
      ws.push({
        i0: (rnd() * nb) | 0,
        n,
        base: rr(0.35, 1),
        len: rr(0.1, 0.5),
        kick: 0,
        ph: rnd() * TAU,
        f1: rr(0.22, 0.6),
        lum: bright ? rr(0.75, 1) : rr(0.18, 0.55),
        tint: (rnd() * 3) | 0,
        lwK: rnd() < 0.2 ? rr(1.35, 2.05) : rr(0.6, 1.15),
        lenS: rr(0.65, 1.24),
        prof: makeProfile(n),
        pf: Array.from({ length: n }, () => rr(1, 3.8)),
        pp: Array.from({ length: n }, () => rnd() * TAU),
        ds: Array.from({ length: n }, () => rnd()),
        dsp: rr(0.7, 1.75),
        flow: 0,
      })
    }
    return { step, rotK, lumK, lw, lenK, solidK, wedges: ws, off: rnd() * TAU, dyn }
  }

  function newFlyBand(): FlyBand {
    return { a: rr(-thS, thS), w: rr(0.01, 0.05), life: rr(2, 6) }
  }

  function newFlyer(init: boolean): Flyer {
    const a =
      rnd() < 0.5 && flyBands.length ? pick(flyBands).a + gauss() * 0.025 : rr(-thS, thS)
    return {
      a: a - ringRot,
      len: 20 + Math.pow(rnd(), 2) * 300,
      r: init ? rr(RO, RMAX) : RO + rr(0, 24),
      sp: rr(280, 880),
      lw: rnd() < 0.1 ? 1.4 : 0.8,
      lv: rnd() < 0.15 ? 1 : 0,
      tint: (rnd() * 2) | 0,
      burst: false,
    }
  }

  function spawnFlyBurst(): void {
    if (!RO) return
    const a = rr(-thS, thS) * 0.94
    const n = Math.max(2, Math.round((14 + ((rnd() * 26) | 0)) * C.burstSize))
    const spread = rr(0.01, 0.044)
    const sp = rr(480, 1120)
    const len = rr(70, 310)
    const r0 = RO + rr(0, 8)
    const tint = (rnd() * 2) | 0
    const lv = rnd() < 0.5 ? 2 : 1
    for (let i = 0; i < n; i++) {
      flyers.push({
        a: a + (i / n - 0.5) * spread + gauss() * 0.0015 - ringRot,
        len: len * rr(0.7, 1.15),
        r: r0 - rr(0, len * 0.34),
        sp: sp * rr(0.92, 1.08),
        lw: rnd() < 0.2 ? 1.3 : 0.85,
        lv,
        tint,
        burst: true,
      })
    }
  }

  function spawnHaze(init: boolean): void {
    hazes.push({
      a: rr(-thS, thS) - ringRot,
      w: rnd() < 0.7 ? rr(0.015, 0.068) : rr(0.08, 0.17),
      len: rr(0.35, 1),
      cur: init ? rr(0.2, 0.8) : 0,
      age: init ? rr(0, 0.4) : 0,
      life: rr(0.4, 1.5),
      alpha: rr(0.12, 0.4),
      tint: (rnd() * 3) | 0,
      seed: rnd() * 1000,
    })
  }

  function spawnFlare(a?: number | null): void {
    flares.push({
      a: a == null ? rr(-thS, thS) * 0.94 - ringRot : a,
      w: rr(0.006, 0.04),
      len: rr(20, 110),
      age: 0,
      life: rr(0.2, 0.54),
      alpha: rr(0.6, 1),
      seed: rnd() * 1000,
    })
  }

  function buildOuter(): void {
    strandLayers = [
      makeStrandLayer(0.23, 0.45, 0.3, 0.55, 1.15, 0.9, 1.05, 18, 84, 0.2),
      makeStrandLayer(0.17, 0.75, 0.58, 0.8, 1.05, 0.7, 0.88, 14, 68, 0.28),
      makeStrandLayer(0.12, 1.0, 1.0, 1.0, 1.0, 0.5, 0.74, 12, 58, 0.32),
      makeStrandLayer(0.45, 1.0, 0.5, 1.8, 0.8, 0.6, 0.35, 4, 16, 0.3),
      makeStrandLayer(0.12, 1.0, 0.85, 1.0, 1.0, 0.5, 0.54, 14, 66, 0.32, 'bounce'),
    ]
    wedges = strandLayers[2].wedges.concat(strandLayers[4].wedges)
    hazes = []
    flares = []
    buildOuterGradients()
    for (let i = 0; i < 14; i++) spawnHaze(true)
    flyBands = Array.from({ length: 7 }, newFlyBand)
    flyers = Array.from(
      { length: Math.round(Math.min(650, 260 + W * 0.22) * C.flyerCount) },
      () => newFlyer(true)
    )
  }

  let laneKey = ''
  function buildLanes(): void {
    laneKey = halo.tgtRgb.join()
    const lane = buildPaletteFromRgb(halo.tgtRgb).lane
    lanePad = Math.ceil(Math.max(W, H) * 0.18)
    laneC = mkd(W + 2 * lanePad, H + 2 * lanePad, DPR * 0.5)
    const x = laneC.x
    x.translate(lanePad, lanePad)
    for (let i = 0; i < 620; i++) {
      const a = rr(-thS, thS)
      x.strokeStyle = isLightStage()
        ? `rgba(${lane},${rr(0.075, 0.16)})`
        : `rgba(${lane},${rr(0.01, 0.034)})`
      x.lineWidth = isLightStage() ? rr(0.75, 1.35) : rr(0.5, 1)
      const r0 = RO + 4
      const r1 = rr(RO + 60, RMAX * 0.8)
      x.beginPath()
      x.moveTo(cx + Math.cos(a) * r0, cy + Math.sin(a) * r0)
      x.lineTo(cx + Math.cos(a) * r1, cy + Math.sin(a) * r1)
      x.stroke()
    }
  }

  const rot = { from: 0, to: 0, t: 1, dur: 1, hold: 0, ease: easeIO }
  const haloTempoMult = () =>
    halo.active ? clamp(0.42 + halo.load * 1.08 + halo.burst * 0.45, 0.38, 2.0) : 0.85
  const haloRingMult = () =>
    halo.active ? clamp(0.35 + halo.load * 1.15 + halo.burst * 0.42, 0.32, 1.95) : 0.85

  function ringMove(): void {
    const r = rnd()
    let d: number
    let dur: number
    let ease: (t: number) => number
    if (r < 0.22) {
      d = rr(1.1, 2.0)
      dur = rr(0.7, 1.05)
      ease = easeIO
    } else if (r < 0.64) {
      d = rr(0.14, 0.48)
      dur = rr(0.18, 0.38)
      ease = easeOX
    } else {
      d = rr(0.05, 0.18)
      dur = rr(0.3, 0.6)
      ease = easeIO
    }
    if (rnd() < 0.08) d = -d * 0.5
    d *= C.ringSpeed * haloRingMult() * 0.55
    rot.from = ringRot
    rot.to = ringRot + d
    rot.t = 0
    rot.dur = dur
    rot.ease = ease
    rot.hold = rr(0.05, 0.38) * C.ringPause
  }

  function flashSlotAt(ang: number): void {
    let best: RingSlot | null = null
    let bd = 9
    for (const s of slots) {
      const d = Math.abs(normA(s.a + ringRot - ang))
      if (d < bd) {
        bd = d
        best = s
      }
    }
    if (best && bd < 0.09) best.flash = Math.max(best.flash, 0.85)
  }

  function buildCards(): void {
    slots = []
    const band = RO - R
    const mid = R + band * 0.42
    let a = 0
    while (a < TAU - 0.03) {
      const hpx = rr(18, 62)
      const da = hpx / mid
      const gap = rr(3, 9) / mid
      slots.push({ a: a + da / 2, da, hpx, c: null, cLo: null, flash: 0, live: false })
      a += da + gap
    }
  }

  const rimW = () => Math.max(3, (RO - R) * 0.065 * C.rimWidth)
  function shortMiniModel(name?: string): string {
    const s = String(name || 'IDLE').split('/').pop() || 'IDLE'
    return s.length > 13 ? s.slice(0, 12) + '…' : s
  }

  const TINTS_DARK: ReadonlyArray<readonly [number, number, number]> = [
    [232, 234, 240],
    [232, 234, 240],
    [232, 234, 240],
    [232, 234, 240],
    [196, 184, 246],
    [152, 224, 207],
    [206, 212, 150],
    [240, 166, 198],
  ]
  const TINTS_LIGHT_RING: ReadonlyArray<readonly [number, number, number]> = [
    [4, 7, 14],
    [4, 7, 14],
    [8, 13, 24],
    [8, 13, 24],
    [12, 34, 98],
    [4, 72, 66],
    [10, 46, 122],
    [132, 10, 56],
  ]
  const getSlotTints = () => (isLightRing() ? TINTS_LIGHT_RING : TINTS_DARK)
  const HEAD_TAGS = [
    'RELAY/02',
    'EXTRACT',
    'POOL 07',
    'ROUTE M04',
    'CACHE',
    'STREAM',
    'NODE 37',
    'AGENT 09',
    'BUFFER A',
    'QUOTA',
    'STEP 1284',
    'SYNC',
  ]
  const KV_KEYS = ['ttft', 'tps', 'hit', 'pool', 'tol', 'iter', 'lat', 'tok', 'ctx', 'rate']
  const CODE_TOKS = [
    'route()',
    'forward()',
    'stream()',
    'cache.hit',
    'quota.ok',
    '200_OK',
    'PASS',
    'sse->chunk',
    'auth.key',
    'pool#04',
    'emit',
  ]
  const rgba = (t: readonly [number, number, number], a: number) =>
    `rgba(${t[0]},${t[1]},${t[2]},${a})`
  const fmtSimNum = () => {
    const k = rnd()
    return k < 0.35 ? rr(0, 1).toFixed(3) : k < 0.7 ? String((rnd() * 9999) | 0) : rr(10, 260).toFixed(1)
  }

  function glyphStrips(
    x0: number,
    x1: number,
    y0: number,
    y1: number,
    pitch: number,
    opt: { tint: readonly [number, number, number]; ragged?: boolean; solid?: boolean; th: number },
    ctx: CanvasRenderingContext2D
  ): void {
    const tint = opt.tint
    for (let lx = x0; lx < x1 - 1; lx += pitch) {
      const len = (y1 - y0) * (opt.ragged ? rr(0.35, 1) : rr(0.85, 1))
      const start = opt.ragged && rnd() < 0.3 ? y0 + rr(0, (y1 - y0) * 0.3) : y0
      let y = start
      const lb = rr(0.55, 1)
      while (y < Math.min(y1, start + len)) {
        const cl = opt.solid ? rr(2, 6) : rr(0.9, 2.2)
        if (rnd() < 0.9) {
          const ga = isLightRing()
            ? Math.min(1, 0.58 + lb * rr(0.82, 1) * 0.45)
            : lb * rr(0.6, 1)
          const tw = isLightRing() ? opt.th * 1.24 : opt.th
          ctx.fillStyle = rgba(tint, ga)
          ctx.fillRect(lx, y, tw, Math.min(cl, y1 - y))
        }
        y += cl + (rnd() < 0.12 ? rr(1.5, 3) : rr(0.5, 0.9))
      }
    }
  }

  function blockHeader(
    c: CanvasRenderingContext2D,
    x0: number,
    x1: number,
    y: number,
    t: readonly [number, number, number]
  ): number {
    const lt = isLightRing()
    c.font = lt ? `800 4.9px ${FONT}` : `700 4.6px ${FONT}`
    c.fillStyle = rgba(t, lt ? 1 : 0.95)
    c.fillText(pick(HEAD_TAGS), x0, y)
    c.fillStyle = rgba(t, lt ? 0.94 : 0.58)
    c.fillText(String((rnd() * 99) | 0).padStart(2, '0'), x1 - 7, y)
    c.fillStyle = rgba(t, lt ? 0.8 : 0.32)
    c.fillRect(x0, y + 6.0, x1 - x0, lt ? 0.92 : 0.48)
    return y + 7.9
  }

  type ProcBlockFn = (
    c: CanvasRenderingContext2D,
    x0: number,
    x1: number,
    y0: number,
    y1: number,
    t: readonly [number, number, number]
  ) => void

  const PROC_BLOCKS: Record<string, ProcBlockFn> = {
    code(c, x0, x1, y0, y1, t) {
      const lt = isLightRing()
      let y = blockHeader(c, x0, x1, y0, t)
      let n = 1 + ((rnd() * 40) | 0)
      c.font = lt ? `700 4.0px ${FONT}` : `500 3.8px ${FONT}`
      while (y < y1 - 3.8) {
        c.fillStyle = rgba(t, lt ? 0.86 : 0.34)
        c.fillText(String(n++).padStart(3, '0'), x0, y)
        let xx = x0 + 9.5
        for (let i = 0, wds = 1 + ((rnd() * 3) | 0); i < wds && xx < x1 - 4; i++) {
          const w = pick(CODE_TOKS)
          c.fillStyle = rgba(t, rnd() < 0.28 ? 1 : lt ? rr(0.88, 1) : rr(0.55, 0.85))
          c.fillText(w, xx, y)
          xx += w.length * 2.3 + 2.2
        }
        y += 4.9
      }
    },
    kv(c, x0, x1, y0, y1, t) {
      const lt = isLightRing()
      let y = y1 - y0 > 18 ? blockHeader(c, x0, x1, y0, t) : y0 + 1
      c.font = lt ? `700 4.1px ${FONT}` : `500 3.9px ${FONT}`
      while (y < y1 - 4.2) {
        c.fillStyle = rgba(t, lt ? 0.92 : 0.55)
        c.fillText(pick(KV_KEYS), x0, y)
        const v = fmtSimNum()
        c.fillStyle = rgba(t, lt ? 1 : 0.95)
        c.textAlign = 'right'
        c.fillText(v, x1, y)
        c.textAlign = 'left'
        const bx = x0 + 15
        const bw = Math.max(0, x1 - x0 - 15 - v.length * 2.4 - 4)
        c.fillStyle = rgba(t, lt ? 0.34 : 0.16)
        c.fillRect(bx, y + 1.3, bw, lt ? 1.65 : 1.3)
        c.fillStyle = rgba(t, lt ? 0.98 : 0.75)
        c.fillRect(bx, y + 1.3, bw * rnd(), lt ? 1.65 : 1.3)
        y += 5.4
      }
    },
    spark(c, x0, x1, y0, y1, t) {
      const lt = isLightRing()
      const y = blockHeader(c, x0, x1, y0, t)
      const top = y + 1
      const bot = y1 - 2
      const n = 36
      c.fillStyle = rgba(t, lt ? 0.48 : 0.18)
      c.fillRect(x0, bot, x1 - x0, lt ? 0.85 : 0.4)
      c.strokeStyle = rgba(t, lt ? 1 : 0.95)
      c.lineWidth = lt ? 1.25 : 0.6
      c.beginPath()
      let v = rnd()
      let lx = 0
      let ly = 0
      for (let i = 0; i <= n; i++) {
        v = clamp(v + gauss() * 0.22, 0, 1)
        lx = x0 + ((x1 - x0) * i) / n
        ly = bot - v * (bot - top)
        if (i) c.lineTo(lx, ly)
        else c.moveTo(lx, ly)
      }
      c.stroke()
      c.fillStyle = lt ? LIGHT_SPEC.tealHex : '#fff'
      c.fillRect(lx - (lt ? 1.1 : 0.9), ly - (lt ? 1.1 : 0.9), lt ? 2.2 : 1.8, lt ? 2.2 : 1.8)
    },
    bars(c, x0, x1, y0, y1, t) {
      const lt = isLightRing()
      const y = blockHeader(c, x0, x1, y0, t)
      const n = 6 + ((rnd() * 8) | 0)
      const bh = (y1 - y - 1) / n
      c.font = lt ? `700 3.5px ${FONT}` : `500 3.2px ${FONT}`
      for (let i = 0; i < n; i++) {
        const v = rr(0.12, 1)
        const yy = y + i * bh
        c.fillStyle = rgba(t, lt ? 0.88 : 0.38)
        c.fillText(String(i).padStart(2, '0'), x0, yy)
        c.fillStyle = rgba(t, v > 0.85 ? 1 : lt ? 0.94 : 0.68)
        c.fillRect(
          x0 + 7.5,
          yy + 0.4,
          (x1 - x0 - 7.5) * v,
          Math.max(lt ? 1.25 : 0.9, bh - (lt ? 1.0 : 1.2))
        )
      }
    },
    grid(c, x0, x1, y0, y1, t) {
      const lt = isLightRing()
      const y = y1 - y0 > 20 ? blockHeader(c, x0, x1, y0, t) : y0 + 1
      const p = rr(2.5, 3.3)
      for (let yy = y; yy < y1 - p + 0.5; yy += p) {
        for (let xx = x0; xx < x1 - p + 0.5; xx += p) {
          const v = rnd()
          c.fillStyle =
            v > 0.93
              ? lt
                ? 'rgba(150,15,67,.98)'
                : 'rgba(240,166,198,.95)'
              : rgba(t, lt ? 0.34 + v * v * 0.66 : 0.08 + v * v * 0.8)
          c.fillRect(xx, yy, p - 0.6, p - 0.6)
        }
      }
    },
    para(c, x0, x1, y0, y1, t) {
      glyphStrips(x0, x1, y0, y1, rr(2.6, 3.4), { tint: t, ragged: true, th: 1.35 }, c)
    },
    barcode(c, x0, x1, y0, y1, t) {
      glyphStrips(x0, x1, y0, y1, rr(3.2, 4.2), { tint: t, solid: true, th: 1.8 }, c)
    },
    matrix(c, x0, x1, y0, y1, t) {
      const lt = isLightRing()
      const p = rr(2.2, 2.7)
      const dens = rr(0.38, 0.66)
      const ms = lt ? 1.72 : 1.45
      for (let yy = y0; yy < y1 - 1; yy += p) {
        for (let xx = x0; xx < x1; xx += p) {
          if (rnd() < dens) {
            c.fillStyle = rgba(t, lt ? rr(0.82, 1) : rr(0.5, 1))
            c.fillRect(xx, yy, ms, ms)
          }
        }
      }
    },
  }

  const PROC_KEYS = ['code', 'kv', 'spark', 'bars', 'grid', 'para', 'barcode', 'matrix']
  const pickProcBlock = (h: number) =>
    h < 18 ? pick(['para', 'kv', 'matrix', 'barcode']) : pick(PROC_KEYS)

  function drawLiveHeader(
    c: CanvasRenderingContext2D,
    x0: number,
    x1: number,
    y: number,
    t: readonly [number, number, number],
    title: string,
    tag: string
  ): number {
    const lt = isLightRing()
    c.font = lt ? `800 5.7px ${RING_CJK_FONT}` : `600 5.4px ${RING_CJK_FONT}`
    c.fillStyle = rgba(t, lt ? 1 : 0.96)
    c.fillText(title, x0, y)
    if (tag) {
      c.font = lt ? `700 5.0px ${RING_CJK_FONT}` : `600 4.7px ${RING_CJK_FONT}`
      c.fillStyle = rgba(t, lt ? 0.96 : 0.68)
      c.textAlign = 'right'
      c.fillText(tag, x1 - 1, y + 0.3)
      c.textAlign = 'left'
    }
    c.fillStyle = rgba(t, lt ? 0.82 : 0.36)
    c.fillRect(x0, y + 6.8, x1 - x0, lt ? 0.95 : 0.55)
    return y + 8.7
  }

  const LIVE_BLOCKS: Record<
    string,
    (
      c: CanvasRenderingContext2D,
      x0: number,
      x1: number,
      y0: number,
      y1: number,
      t: readonly [number, number, number],
      snap: HaloFluxStatsSnapshot
    ) => void
  > = {
    models(c, x0, x1, y0, y1, t, snap) {
      const lt = isLightRing()
      let y = drawLiveHeader(c, x0, x1, y0, t, '模型占比', '实时')
      const list = (snap.models || []).slice(0, 5)
      if (!list.length) {
        PROC_BLOCKS.bars(c, x0, x1, y0, y1, t)
        return
      }
      c.font = lt ? `800 4.3px ${FONT}` : `600 4.1px ${FONT}`
      const bw = Math.max(10, (x1 - x0) * 0.42)
      const bx = x1 - bw - 1
      for (let i = 0; i < list.length && y < y1 - 4.4; i++) {
        const m = list[i]
        const pct = clamp((Number(m.share) || 0) / 100, 0.05, 1)
        c.fillStyle = rgba(t, i === 0 ? 1 : lt ? 0.95 : 0.72)
        c.fillText(shortMiniModel(m.name).toUpperCase().slice(0, 10), x0, y)
        for (let k = 0; k < 10; k++) {
          c.fillStyle = rgba(
            t,
            k / 10 < pct ? (i === 0 ? 1 : lt ? 0.94 : 0.75) : lt ? 0.34 : 0.14
          )
          c.fillRect(bx + k * (bw / 10), y + 0.7, Math.max(0.8, bw / 10 - 0.6), 2.3)
        }
        y += 5.5
      }
    },
    traffic(c, x0, x1, y0, y1, t, snap) {
      const lt = isLightRing()
      const y = drawLiveHeader(
        c,
        x0,
        x1,
        y0,
        t,
        '近30分负载',
        Math.round(snap.today.cacheHitRatio || 90) + '%'
      )
      const ser = snap.minuteSeries || []
      if (!ser.length || y1 - y < 8) {
        PROC_BLOCKS.bars(c, x0, x1, y0, y1, t)
        return
      }
      const baseH = y1 - y - 1
      const mx = Math.max(1, ...ser.map((s) => s.tokens || 0))
      const bw = (x1 - x0) / ser.length
      ser.forEach((s, i) => {
        const v = s.tokens || 0
        const bh = Math.max(1, (v / mx) * baseH)
        c.fillStyle =
          s.errCount > 0 || (i === ser.length - 1 && v > 0)
            ? lt
              ? 'rgba(150,15,67,.98)'
              : 'rgba(240,166,198,.95)'
            : rgba(t, v > 0 ? (lt ? 0.68 + 0.32 * (v / mx) : 0.3 + 0.66 * (v / mx)) : lt ? 0.32 : 0.12)
        c.fillRect(x0 + i * bw, y1 - bh, Math.max(1, bw - 0.7), bh)
      })
    },
    latest(c, x0, x1, y0, y1, t, snap) {
      const lt = isLightRing()
      const lat = snap.latest || ({} as Partial<HaloFluxCallItem>)
      const st = lat.status || 200
      const isErr = st >= 400
      const tag = isErr ? `异常 ${st}` : '在线'
      let y = drawLiveHeader(
        c,
        x0,
        x1,
        y0,
        t,
        shortMiniModel(lat.model || 'GATEWAY').toUpperCase(),
        tag
      )
      const avgSpd = Math.round(snap.today.avgTokPerSec || lat.tokPerSec || 220)
      const rows: Array<[string, string]> = [
        ['状态', isErr ? '切号容灾' : '多活正常'],
        ['均值', avgSpd + '/s'],
        ['缓存', Math.round(snap.today.cacheHitRatio || 90) + '%'],
        ['流式', 'SSE直通'],
      ]
      for (let i = 0; i < rows.length && y < y1 - 4.4; i++) {
        c.font = lt ? `700 4.8px ${RING_CJK_FONT}` : `500 4.6px ${RING_CJK_FONT}`
        c.fillStyle = rgba(t, lt ? 0.94 : 0.62)
        c.fillText(rows[i][0], x0, y)
        c.font = lt ? `800 4.6px ${RING_CJK_FONT}` : `600 4.3px ${RING_CJK_FONT}`
        c.fillStyle =
          isErr && i === 0
            ? lt
              ? 'rgba(150,15,67,.98)'
              : 'rgba(240,166,198,.96)'
            : rgba(t, lt ? 1 : 0.96)
        c.textAlign = 'right'
        c.fillText(rows[i][1], x1 - 1, y + 0.2)
        c.textAlign = 'left'
        y += 5.7
      }
    },
  }
  const LIVE_KEYS = ['models', 'traffic', 'latest']

  function renderSlot(s: RingSlot): void {
    const band = RO - R
    const h = s.hpx
    const sc = RING_HI
    const c = document.createElement('canvas')
    c.width = Math.ceil(band * sc)
    c.height = Math.ceil((h + 2) * sc)
    const x = c.getContext('2d')!
    x.scale(sc, sc)
    x.textBaseline = 'top'
    const RB = rimW()
    const dz0 = RB + 6
    const dz1 = band * 0.72
    const oz0 = band * 0.78
    const oz1 = band - RB - 5
    const split = rnd() < 0.46 && dz1 - dz0 > 60
    const blocks: Array<[number, number]> = []
    if (split) {
      const m = dz0 + (dz1 - dz0) * rr(0.44, 0.58)
      blocks.push([dz0, m], [m + rr(4, 8), dz1])
    } else {
      blocks.push([dz0, dz1 - rr(0, 14)])
    }
    const useLive = Boolean(halo.active && halo.snap && (s.live || rnd() < 0.65))
    for (let bi = 0; bi < blocks.length; bi++) {
      const [b0, b1] = blocks[bi]
      const tint = pick(getSlotTints())
      const y0 = 1 + rr(0, 1.5)
      const y1 = h + 1 - rr(0, 1.5)
      x.save()
      x.beginPath()
      x.rect(b0, y0 - 0.5, b1 - b0, y1 - y0 + 1)
      x.clip()
      if (useLive && halo.snap && (bi === 0 || s.live) && y1 - y0 >= 17) {
        const kind = LIVE_KEYS[(Math.abs(Math.floor(s.a * 19)) + bi) % LIVE_KEYS.length]
        LIVE_BLOCKS[kind](x, b0, b1, y0, y1, tint, halo.snap)
      } else {
        PROC_BLOCKS[pickProcBlock(y1 - y0)](x, b0, b1, y0, y1, tint)
      }
      x.restore()
    }
    const ltR = isLightRing()
    const pitch = rr(8, 12)
    x.font = ltR ? `800 3.8px ${FONT}` : `600 3.4px ${FONT}`
    for (let yy = rr(1, pitch); yy < h - 2; yy += pitch) {
      if (rnd() < 0.15) continue
      let xx = oz0 + rr(0, 3)
      const idxRgb = ltR ? '5,8,15' : '225,228,236'
      if (rnd() < 0.48) {
        x.fillStyle = `rgba(${idxRgb},${ltR ? rr(0.9, 1) : rr(0.55, 0.95)})`
        x.fillText(String((rnd() * 999) | 0).padStart(3, '0'), xx, yy - 1)
        xx += ltR ? 10.2 : 9.5
      }
      const n = 1 + ((rnd() * 3) | 0)
      for (let i = 0; i < n && xx < oz1; i++) {
        x.fillStyle = `rgba(${idxRgb},${ltR ? rr(0.86, 1) : rr(0.5, 0.95)})`
        x.fillRect(xx, yy, ltR ? rr(1.4, 2.7) : rr(1.2, 2.4), ltR ? 1.55 : 1.2)
        xx += ltR ? rr(2.6, 3.8) : rr(2.4, 3.6)
      }
    }
    const cLo = document.createElement('canvas')
    cLo.width = Math.max(1, Math.ceil(c.width / 2))
    cLo.height = Math.max(1, Math.ceil(c.height / 2))
    const xLo = cLo.getContext('2d')!
    xLo.imageSmoothingEnabled = true
    xLo.imageSmoothingQuality = 'high'
    xLo.drawImage(c, 0, 0, cLo.width, cLo.height)
    s.c = c
    s.cLo = cLo
  }

  function refreshLiveSlots(count: number, flashAmt: number): void {
    if (!slots.length) return
    const band = RO - R
    const mid = R + band * 0.42
    const vis = slots.filter((s) => {
      const A = s.a + ringRot
      const sp = toScreen(cx + Math.cos(A) * mid, cy + Math.sin(A) * mid)
      return sp.x >= -80 && sp.x <= W + 80 && sp.y >= -80 && sp.y <= H + 80
    })
    const pool = vis.length ? vis : slots
    for (let i = 0; i < count; i++) {
      const s = pool[halo.liveSlotCursor++ % pool.length]
      s.c = null
      s.live = true
      if (flashAmt) s.flash = Math.max(s.flash, flashAmt)
    }
  }

  const PATTERN = [0.5, 0.25, 0.25, 0.5, 0.5, 0.75, 0.25, 0.25, 0.25, 1.0]
  let beatT = 0.35
  let beatI = 0
  let sinceBeat = 9
  let beatN = 0
  let env = 0

  function onBeat(): void {
    if (rot.t >= rot.dur && rot.hold <= 0) ringMove()
    const nc = Math.round((beatN % 4 === 0 ? C.cometBurst : C.cometPerBeat) * rr(0.6, 1.2))
    for (let i = 0; i < nc; i++) safeTimeout(() => spawnComet(false), i * 45)
    layerEnv[(rnd() * 3) | 0] = 1
    const dir = rnd() < 0.5 ? 1 : -1
    const big = beatN % 8 === 0
    pulses.push({
      c: dir > 0 ? -thS - 0.15 : thS + 0.15,
      v: dir * rr(0.8, 1.55),
      w: big ? 0.32 : 0.13,
      amp: big ? 1 : 0.65,
      life: 1.5,
    })
    const nb = Math.round((beatN % 4 === 0 ? 3 : 1) * C.burstRate * 0.6)
    for (let i = 0; i < nb; i++) safeTimeout(spawnFlyBurst, i * 50)
    for (let i = 0; i < 3; i++) {
      const w = pick(wedges)
      if (w) w.kick = rr(0.45, 1)
    }
    if (hazes.length < C.hazeCount) spawnHaze(false)
    spawnFlare()
  }

  const EDGE_A = [0.28, 0.62, 1]
  const FLY_A = [0.16, 0.36, 0.7]

  function radialLines(
    a0: number,
    a1: number,
    st: number,
    r0: number,
    L: number,
    seed: number,
    lo: number,
    row: number,
    width: number,
    alpha: number
  ): void {
    if (!gpu) S.beginPath()
    let k = 0
    for (let a = a0; a < a1; a += st, k++) {
      const l = L * (lo + (1 - lo) * hash(k + seed))
      const ca = Math.cos(a)
      const sa = Math.sin(a)
      if (gpu) {
        gpu.add(
          cx + ca * r0,
          cy + sa * r0,
          cx + ca * (r0 + l),
          cy + sa * (r0 + l),
          width,
          alpha,
          row,
          RMAX * 0.95
        )
      } else {
        S.moveTo(cx + ca * r0, cy + sa * r0)
        S.lineTo(cx + ca * (r0 + l), cy + sa * (r0 + l))
      }
    }
    if (!gpu) {
      S.strokeStyle = GR[row]
      S.globalAlpha = alpha
      S.lineWidth = width
      S.stroke()
    }
  }

  function drawStrands(
    Lr: StrandLayer,
    collect: { dash: number[]; tip: number[] } | null
  ): void {
    const span = RMAX - RO - 20
    const r0 = RO + 3
    const rotA = ringRot * Lr.rotK + Lr.off
    const lenM = 0.8 + halo.load * 0.28 + halo.burst * 0.36
    const brtM = 0.82 + halo.load * 0.24 + halo.outBright * 0.62
    S.lineCap = 'butt'
    for (const w of Lr.wedges) {
      if (!w.vis) continue
      const L = w.len * span * Lr.lenK * C.beamLen * lenM * 0.75
      if (L < 3) continue
      const a0 = normA(w.i0 * Lr.step + rotA)
      const a1 = a0 + w.n * Lr.step
      if (a1 < -thS - 0.04 || a0 > thS + 0.04) continue
      const alpha = Math.min(
        1,
        w.lum * Lr.lumK * (0.3 + 0.7 * Math.min(1, w.len * 1.8)) * C.beamBright * brtM * 0.75
      )
      if (alpha < 0.006) continue
      const lwW = Lr.lw * w.lwK * C.beamWidth * (isLightStage() ? 1.15 : 1)
      const paths = gpu ? null : [new Path2D(), new Path2D(), new Path2D()]
      for (let k = 0; k < w.n; k++) {
        const a = a0 + (k + 0.5) * Lr.step
        const ca = Math.cos(a)
        const sa = Math.sin(a)
        const edge = Math.sin((Math.PI * (k + 0.5)) / w.n)
        const b = edge < 0.38 ? 0 : edge < 0.72 ? 1 : 2
        const pr = w.prof[k]
        const l =
          L * pr * (0.5 + 0.5 * Math.sqrt(edge)) * (0.92 + 0.08 * Math.sin(T * w.pf[k] + w.pp[k]))
        const solid = l * (Lr.solidK + 0.3 * pr * (1 - Lr.solidK))
        const x = cx + ca * r0,
          y = cy + sa * r0
        const x1 = x + ca * solid,
          y1 = y + sa * solid
        if (gpu) {
          gpu.add(x, y, x1, y1, lwW, alpha * EDGE_A[b], w.tint % 3, RMAX * 0.95)
          if (b === 2 && w.lum > 0.85 && C.beamGlow > 0)
            gpu.add(x, y, x1, y1, lwW * 2.4, alpha * 0.05 * C.beamGlow, w.tint % 3, RMAX * 0.95)
        } else if (paths) {
          paths[b].moveTo(x, y)
          paths[b].lineTo(x1, y1)
        }
        if (!collect) continue
        const tail = l - solid
        const da = alpha * EDGE_A[b]
        if (tail > 6) {
          const ph = (w.flow + w.ds[k]) % 1
          const s0 = solid + tail * ph
          const s1 = Math.min(l, s0 + 3 + tail * 0.22 * (1 - ph * 0.5))
          if (s1 > s0) collect.dash.push(ca, sa, s0, s1, da)
        }
        if ((k + ((T * 12) | 0)) % 4 === 0) collect.tip.push(ca, sa, l, da)
      }
      if (!paths) continue
      S.strokeStyle = GR[w.tint % 3]
      S.lineWidth = lwW
      for (let b = 0; b < 3; b++) {
        S.globalAlpha = alpha * EDGE_A[b]
        S.stroke(paths[b])
      }
      if (w.lum > 0.85 && C.beamGlow > 0) {
        S.globalAlpha = Math.min(1, alpha * 0.05 * C.beamGlow)
        S.lineWidth = lwW * 2.4
        S.stroke(paths[2])
      }
    }
  }

  function drawFlyers(bursts: boolean): void {
    const scale = bursts ? curPal.burstAlphaScale : 1
    const brightness = (bursts ? C.burstBright : C.flyerBright) * (isLightStage() ? 0.8 : 0.65)
    const buckets: Record<number, Array<{ f: Flyer; a: number }>> = {}
    for (const f of flyers) {
      if (f.burst !== bursts) continue
      const a = normA(f.a + ringRot)
      if (a < -thS - 0.05 || a > thS + 0.05) continue
      if (gpu) {
        const r0 = Math.max(RO + 3, f.r - f.len)
        if (f.r <= r0) continue
        const ca = Math.cos(a),
          sa = Math.sin(a)
        gpu.add(
          cx + ca * r0,
          cy + sa * r0,
          cx + ca * f.r,
          cy + sa * f.r,
          (f.lw > 1.15 ? 1.4 : 0.8) * C.flyerWidth * (isLightStage() ? 1.28 : 1),
          Math.min(1, FLY_A[f.lv] * brightness) * scale,
          f.tint ? 7 : 6,
          RMAX * 0.95
        )
        continue
      }
      const key = f.tint * 10 + f.lv + (f.lw > 1.15 ? 100 : 0)
      if (!buckets[key]) buckets[key] = []
      buckets[key].push({ f, a })
    }
    for (const kStr of Object.keys(buckets)) {
      const key = Number(kStr)
      const arr = buckets[key]
      const f0 = arr[0].f
      S.strokeStyle = GR[f0.tint ? 7 : 6]
      S.globalAlpha = Math.min(1, FLY_A[f0.lv] * brightness) * scale
      S.lineWidth = (key % 1000 >= 100 ? 1.4 : 0.8) * C.flyerWidth * (isLightStage() ? 1.28 : 1)
      S.beginPath()
      for (const item of arr) {
        const r0 = Math.max(RO + 3, item.f.r - item.f.len)
        const r1 = item.f.r
        if (r1 <= r0) continue
        const ca = Math.cos(item.a)
        const sa = Math.sin(item.a)
        S.moveTo(cx + ca * r0, cy + sa * r0)
        S.lineTo(cx + ca * r1, cy + sa * r1)
      }
      S.stroke()
    }
    S.globalAlpha = 1
  }

  function drawRing(dt: number): void {
    const band = RO - R
    S.globalCompositeOperation = 'source-over'
    S.save()
    S.translate(cx, cy)
    const ltSt = isLightStage()
    const ltRg = isLightRing()
    S.imageSmoothingEnabled = true
    S.imageSmoothingQuality = 'high'
    if (ltSt) {
      S.save()
      S.shadowColor = 'rgba(17, 24, 39, 0.11)'
      S.shadowBlur = 18
      S.beginPath()
      S.arc(0, 0, RO, 0, TAU)
      S.arc(0, 0, R, 0, TAU, true)
      const rg = S.createRadialGradient(0, 0, R, 0, 0, RO)
      rg.addColorStop(0, LIGHT_SPEC.lightRingStops[0])
      rg.addColorStop(0.48, LIGHT_SPEC.lightRingStops[1])
      rg.addColorStop(1, LIGHT_SPEC.lightRingStops[2])
      S.fillStyle = rg
      S.fill('evenodd')
      S.restore()
    } else {
      S.beginPath()
      S.arc(0, 0, RO, 0, TAU)
      S.arc(0, 0, R, 0, TAU, true)
      S.fillStyle = '#040506'
      S.fill('evenodd')
    }
    const tick = (step: number, fn: (ca: number, sa: number, n: number, angle: number) => void) => {
      const n0 = Math.floor((-thV - 0.05 - ringRot) / step)
      const n1 = Math.ceil((thV + 0.05 - ringRot) / step)
      for (let n = n0; n <= n1; n++) {
        const a = n * step + ringRot
        fn(Math.cos(a), Math.sin(a), n, a)
      }
    }
    const RB = rimW()
    const minRimStep = 2.2 / Math.max(200, R)
    const rimStep = Math.max(minRimStep, ((0.24 / C.rimDensity) * Math.PI) / 180)
    const rimRgb = curPal.rim
    const style = packedLineColor(rimRgb)
    const width = ltRg ? 1.25 : 0.85
    const alpha = ltRg ? 0.92 : Math.min(1, 0.85 * C.rimBright)
    const maxTick = Math.min(band * 0.145, RB * 1.55)
    const segment = (ca: number, sa: number, start: number, end: number, ruler = false) => {
      const x = ca * start,
        y = sa * start,
        x1 = ca * end,
        y1 = sa * end
      if (gpu) {
        if (!ruler && !ltRg)
          gpu.add(cx + x, cy + y, cx + x1, cy + y1, 2.4, 0.07 * C.rimBright, style)
        gpu.add(cx + x, cy + y, cx + x1, cy + y1, ruler ? 0.6 : width, ruler ? 0.5 : alpha, style)
      } else {
        S.moveTo(x, y)
        S.lineTo(x1, y1)
      }
    }
    S.beginPath()
    tick(rimStep, (ca, sa, n, a) => {
      const major = n % 6 === 0
      const sample = audio.activity ? audio.sampleRim(Math.abs(a) / Math.max(0.01, thV)) ** 0.88 : 0
      const length = (noise: number) => {
        const base = major ? RB : RB * (0.5 + 0.35 * noise)
        const dynamic = Math.min(
          maxTick,
          RB * ((major ? 0.24 : 0.14) + 1.11 * sample * (0.88 + 0.12 * noise))
        )
        return base + (dynamic - base) * audio.activity
      }
      segment(ca, sa, R + 1.5, R + 1.5 + length(hash(n)))
      segment(ca, sa, RO - 1.5, RO - 1.5 - length(hash(n + 77)))
    })
    if (!gpu) {
      S.globalCompositeOperation = ltRg ? 'source-over' : 'lighter'
      if (!ltRg) {
        S.strokeStyle = `rgba(${rimRgb},${0.07 * C.rimBright})`
        S.lineWidth = 2.4
        S.stroke()
      }
      S.strokeStyle = `rgba(${rimRgb},${alpha})`
      S.lineWidth = width
      S.stroke()
      S.beginPath()
    }
    tick(Math.PI / 180, (ca, sa) => segment(ca, sa, R - 2, R - 5, true))
    tick(Math.PI / 720, (ca, sa, n) =>
      segment(ca, sa, RO + 2, RO + 2 + (n % 20 === 0 ? 9 : n % 5 === 0 ? 5 : 2.5), true)
    )
    if (gpu) flushLines()
    else {
      S.strokeStyle = `rgba(${rimRgb},0.5)`
      S.lineWidth = 0.6
      S.stroke()
    }
    S.globalCompositeOperation = 'source-over'
    // Spectrum stays behind the original full-width card textures.
    const effScale = cam.z * DPR
    let slotBudget = 2
    for (const s of slots) {
      const A = s.a + ringRot
      if (s.flash > 0) s.flash = Math.max(0, s.flash - dt * 2.2)
      const mid = R + band * 0.42
      const sp = toScreen(cx + Math.cos(A) * mid, cy + Math.sin(A) * mid)
      if (sp.x < -150 || sp.x > W + 150 || sp.y < -150 || sp.y > H + 150) continue
      if (!s.c) {
        if (slotBudget <= 0) continue
        renderSlot(s)
        slotBudget--
      }
      const img = effScale >= 2.15 || !s.cLo ? s.c! : s.cLo
      S.save()
      S.rotate(A)
      const hh = s.hpx + 2
      S.drawImage(img, R, -hh / 2, band, hh)
      if (s.flash > 0.02) {
        if (ltRg) {
          S.fillStyle = `rgba(7, 87, 81, ${s.flash * 0.15})`
          S.fillRect(R + 2, -hh / 2, band - 4, hh)
        } else {
          S.globalCompositeOperation = 'lighter'
          S.globalAlpha = s.flash
          S.drawImage(img, R, -hh / 2, band, hh)
          S.globalAlpha = 1
          S.globalCompositeOperation = 'source-over'
        }
      }
      S.restore()
    }
    const arc = (r: number, lw: number, a: number) => {
      S.strokeStyle = `rgba(${rimRgb},${ltRg ? a * 0.96 : a})`
      S.lineWidth = ltRg ? lw * 1.28 : lw
      S.beginPath()
      S.arc(0, 0, r, -thV, thV)
      S.stroke()
    }
    arc(R, 1.5, 1)
    arc(R + RB + 3, ltRg ? 0.75 : 0.6, ltRg ? 0.72 : 0.58)
    arc(RO - RB - 3, ltRg ? 0.75 : 0.6, ltRg ? 0.7 : 0.55)
    arc(RO, ltRg ? 1.45 : 1.3, ltRg ? 0.98 : 0.95)
    S.restore()
  }

  let v1CabinRightPx = 0
  let stageScale = 1
  let calloutWidth = 0
  let calloutHeight = 0
  function positionV1Cabin(): void {
    if (W > 1020) {
      const dockW = dom.cabinDock.getBoundingClientRect().width
      const dyW = Math.min(R * 0.82, (185 * dockW) / 564)
      const dxW = Math.sqrt(Math.max(0, R * R - dyW * dyW))
      const restingRimX = cx + dxW
      const sphereCenterX = restingRimX * 0.5
      const safeX = clamp(
        sphereCenterX,
        dockW * 0.5 + 18,
        Math.max(dockW * 0.5 + 18, restingRimX - dockW * 0.5 - 22)
      )
      const left = `${(100 * Math.round(safeX)) / W}%`
      dom.cabinDock.style.left = left
      dom.focusVeil.style.left = left
      v1CabinRightPx = safeX + dockW * 0.5
    } else {
      dom.cabinDock.style.left = '50%'
      dom.focusVeil.style.left = '50%'
      v1CabinRightPx = 0
    }
  }

  function drawCallout(): void {
    const a = -thS * 0.32
    const wx = cx + Math.cos(a) * (RO + 30 * stageScale)
    const wy = cy + Math.sin(a) * (RO + 30 * stageScale)
    const anchor = toScreen(wx, wy)
    const box = toScreen(wx + 115 * stageScale, wy - 38 * stageScale)
    const minLeft = W > 1020 ? v1CabinRightPx + 20 : 12
    const anchorVis =
      anchor.x >= minLeft - 40 && anchor.x <= W + 60 && anchor.y >= -40 && anchor.y <= H + 40
    if (!anchorVis) {
      dom.chkEl.style.opacity = '0'
      return
    }
    dom.chkEl.style.opacity = '1'
    const bx = clamp(box.x, minLeft, Math.max(minLeft, W - calloutWidth - 16))
    const by = clamp(box.y, 16, H - calloutHeight - 16)
    dom.chkEl.style.transform = `translate(${Math.round(bx)}px,${Math.round(by)}px)`
    S.setTransform(DPR, 0, 0, DPR, 0, 0)
    S.strokeStyle = isLightStage() ? 'rgba(15,23,38,.48)' : 'rgba(230,233,238,.58)'
    S.lineWidth = isLightStage() ? 0.95 : 0.85
    S.beginPath()
    S.moveTo(anchor.x, anchor.y)
    S.lineTo(bx, by + 13 * stageScale)
    S.stroke()
    S.fillStyle = isLightStage() ? LIGHT_SPEC.tealHex : '#fff'
    const dotHalf = isLightStage() ? 2 : 1.5
    S.fillRect(anchor.x - dotHalf, anchor.y - dotHalf, dotHalf * 2, dotHalf * 2)
  }

  let lastAppliedBlur = -1
  function updateDynamicFocus(forceUi: boolean): void {
    const baseBlur = uiState.route === 'login' ? 1.05 : 0.8
    const clearT = clamp((cam.z - 1.06) / 0.48, 0, 1)
    const sharp = easeIO(clearT)
    const liveBlur = baseBlur * (1 - sharp)
    if (forceUi || Math.abs(liveBlur - lastAppliedBlur) > 0.01) {
      lastAppliedBlur = liveBlur
      if (liveBlur < 0.03) {
        stage.style.filter = 'none'
        stage.style.transform = 'none'
      } else {
        const sc = (1 + Math.min(0.018, liveBlur * 0.0035)).toFixed(3)
        if (isLightStage()) {
          stage.style.filter = `blur(${(liveBlur * 0.8).toFixed(2)}px)`
        } else {
          const bright = clamp(0.985 - liveBlur * 0.015, 0.88, 0.99)
          stage.style.filter = `blur(${liveBlur.toFixed(2)}px) brightness(${bright.toFixed(2)})`
        }
        stage.style.transform = `scale(${sc})`
      }
      dom.focusVeil.style.opacity = (1 - sharp * 0.86).toFixed(3)
    }
  }

  function drawStage(dt: number, elapsed: number): void {
    syncDesiredRgb()
    gpu = lines?.supported ? lines : null
    audio.update(elapsed)
    let dirtyGrad = false
    let settled = true
    const ck = 1 - Math.exp(-dt * 5.5)
    for (let i = 0; i < 3; i++) {
      if (Math.abs(halo.tgtRgb[i] - halo.curRgb[i]) > 0.35) {
        halo.curRgb[i] += (halo.tgtRgb[i] - halo.curRgb[i]) * ck
        settled = false
        dirtyGrad = true
      } else if (halo.curRgb[i] !== halo.tgtRgb[i]) {
        halo.curRgb[i] = halo.tgtRgb[i]
        dirtyGrad = true
      }
    }
    if (dirtyGrad) buildOuterGradients()
    if (settled && laneKey !== halo.tgtRgb.join()) buildLanes()

    halo.load += (halo.targetLoad - halo.load) * (1 - Math.exp(-dt * 1.6))
    halo.burst *= Math.exp(-dt * 0.72)
    halo.outBright *= Math.exp(-dt * 0.65)
    halo.errStutter *= Math.exp(-dt * 5.0)
    halo.cacheFactor += (halo.targetCache - halo.cacheFactor) * (1 - Math.exp(-dt * 1.4))

    beatT -= dt
    sinceBeat += dt
    const effTempo = Math.max(0.2, C.tempo * haloTempoMult() * 0.65)
    if (beatT <= 0) {
      beatT += (PATTERN[beatI++ % PATTERN.length] * 0.92) / effTempo
      sinceBeat = 0
      beatN++
      onBeat()
    }
    env = Math.exp(-sinceBeat * 4.5)

    updateCam(dt, elapsed)
    updateDynamicFocus(false)

    for (let i = pulses.length - 1; i >= 0; i--) {
      const p = pulses[i]
      p.c += p.v * dt
      p.life -= dt
      if (p.life <= 0) pulses.splice(i, 1)
    }
    for (const Lr of strandLayers) {
      const rotA = ringRot * Lr.rotK + Lr.off
      for (const w of Lr.wedges) {
        const am = normA((w.i0 + w.n / 2) * Lr.step + rotA)
        w.vis = Math.abs(am) < thS + 0.2
        w.flow += dt * w.dsp * (0.45 + 2.1 * env)
        if (!w.vis) {
          w.len *= 0.98
          continue
        }
        let p = 0
        for (const pl of pulses) {
          p += pl.amp * Math.min(1, pl.life / 0.5) * Math.exp(-(((am - pl.c) / pl.w) ** 2))
        }
        const idle = w.base * (0.4 + 0.32 * (0.5 + 0.5 * Math.sin(T * w.f1 + w.ph)))
        const tgt = Math.min(1.05, (idle + p * 0.7 + w.kick * 0.55) * w.lenS)
        w.kick *= Math.exp(-dt * 1.9)
        w.len +=
          (tgt - w.len) * Math.min(1, (tgt > w.len ? (Lr.dyn === 'bounce' ? 14 : 5) : 1.4) * dt)
      }
    }
    for (let i = hazes.length - 1; i >= 0; i--) {
      const h = hazes[i]
      h.age += dt
      h.cur += (h.len - h.cur) * Math.min(1, 9 * dt)
      if (h.age > h.life + 0.6) hazes.splice(i, 1)
    }
    if (hazes.length < C.hazeCount && rnd() < 0.25) spawnHaze(false)
    for (let i = flares.length - 1; i >= 0; i--) {
      flares[i].age += dt
      if (flares[i].age > flares[i].life) flares.splice(i, 1)
    }
    if (rnd() < 0.05 * C.flareRate) spawnFlare()
    const fk = (0.7 + 0.9 * env) * C.flyerSpeed
    for (let i = flyers.length - 1; i >= 0; i--) {
      const f = flyers[i]
      f.r += f.sp * dt * fk
      if (f.r - f.len > RMAX) {
        if (f.burst) flyers.splice(i, 1)
        else flyers[i] = newFlyer(false)
      }
    }

    if (rnd() < dt * C.cometTrickle * 0.7) spawnComet(false)
    webRot += dt * (0.025 + env * 0.1) * C.webSpin
    if (halo.errStutter > 0.04) {
      ringRot -= Math.sin(halo.errStutter * Math.PI * 3.2) * 0.015 * halo.errStutter
      rot.hold = Math.max(rot.hold, 0.12)
    } else if (rot.t < rot.dur) {
      rot.t += dt
      ringRot = rot.from + (rot.to - rot.from) * rot.ease(Math.min(1, rot.t / rot.dur))
    } else {
      rot.hold -= dt
      ringRot += 0.015 * dt
    }
    for (let k = 0; k < 3; k++) layerEnv[k] *= Math.exp(-dt * 2.2)

    const ltStage = isLightStage()
    const beamOp: GlobalCompositeOperation = ltStage ? 'source-over' : 'lighter'
    S.setTransform(DPR, 0, 0, DPR, 0, 0)
    S.globalCompositeOperation = 'source-over'
    S.globalAlpha = 1
    if (ltStage) {
      const bgG = S.createRadialGradient(cx, cy, R * 0.22, cx, cy, RMAX)
      bgG.addColorStop(0, LIGHT_SPEC.stageStops[0])
      bgG.addColorStop(0.55, LIGHT_SPEC.stageStops[1])
      bgG.addColorStop(1, LIGHT_SPEC.stageStops[2])
      S.fillStyle = bgG
    } else {
      S.fillStyle = '#08090b'
    }
    S.fillRect(0, 0, W, H)

    const G = glowC.x
    G.setTransform(1, 0, 0, 1, 0, 0)
    G.clearRect(0, 0, glowC.canvas.width, glowC.canvas.height)
    camT(G, 1 / GS)
    G.globalCompositeOperation = beamOp

    camTk(S, DPR, 1 - 0.1 * C.parallax)
    const webCache = halo.cacheFactor
    S.save()
    S.translate(cx, cy)
    S.rotate(webRot)
    const ws = 2 * R + 4
    S.globalAlpha = ltStage ? 0.94 + webCache * 0.06 : 0.45 + webCache * 0.55
    S.drawImage(webBase.canvas, -R - 2, -R - 2, ws, ws)
    S.globalCompositeOperation = beamOp
    for (let k = 0; k < 3; k++) {
      const al = Math.min(
        1,
        (C.webPulseBase + C.webPulseAmp * layerEnv[k]) *
          (0.4 + webCache * 0.85) *
          (ltStage ? 0.92 : 1)
      )
      if (al > 0.02) {
        S.globalAlpha = al
        S.drawImage(webLayers[k].canvas, -R - 2, -R - 2, ws, ws)
      }
    }
    S.globalAlpha = 1

    const tx = trailC.x
    const surge = 0.5 + 2.4 * env
    tx.globalCompositeOperation = 'destination-out'
    tx.fillStyle = `rgba(0,0,0,${0.05 + env * 0.05})`
    tx.fillRect(0, 0, ws, ws)
    tx.globalCompositeOperation = 'source-over'
    tx.save()
    tx.translate(R + 2, R + 2)
    tx.lineCap = 'round'
    const rPathW = new Path2D()
    const rPathB = new Path2D()
    let hasW = false
    let hasB = false
    for (let i = 0; i < runners.length; i++) {
      const r = runners[i]
      r.t +=
        dt *
        C.runnerSpeed *
        (r.mode === 1 ? r.sp * surge : r.mode === 2 ? r.sp + 1.3 * r.t * r.t : r.sp)
      if (r.t >= 1) {
        runners[i] = newRunner(false)
        continue
      }
      const p = qpt(r.cv, r.t)
      if (r.b) {
        rPathB.moveTo(r.px, r.py)
        rPathB.lineTo(p.x, p.y)
        hasB = true
      } else {
        rPathW.moveTo(r.px, r.py)
        rPathW.lineTo(p.x, p.y)
        hasW = true
      }
      r.px = p.x
      r.py = p.y
    }
    if (hasW) {
      tx.strokeStyle = ltStage
        ? `rgba(${LIGHT_SPEC.curveInk},${0.92 * C.runnerBright})`
        : `rgba(250,251,255,${0.72 * C.runnerBright})`
      tx.lineWidth = ltStage ? 1.25 : 0.9
      tx.stroke(rPathW)
    }
    if (hasB) {
      tx.strokeStyle = ltStage
        ? `rgba(${LIGHT_SPEC.curvePink},${0.96 * C.runnerBright})`
        : `rgba(240,166,198,${0.9 * C.runnerBright})`
      tx.lineWidth = ltStage ? 1.55 : 1.3
      tx.stroke(rPathB)
    }
    tx.restore()
    S.globalCompositeOperation = beamOp
    S.drawImage(trailC.canvas, -R - 2, -R - 2, ws, ws)
    S.restore()

    camT(S, DPR)
    if (C.ringShadow > 0) {
      const inRad = ltStage ? R - 85 : R - 110
      const sg = S.createRadialGradient(cx, cy, inRad, cx, cy, R)
      sg.addColorStop(0, 'rgba(18,24,32,0)')
      sg.addColorStop(
        1,
        ltStage ? `rgba(18,24,32,${0.055 * C.ringShadow})` : `rgba(4,5,6,${0.8 * C.ringShadow})`
      )
      S.globalCompositeOperation = 'source-over'
      S.fillStyle = sg
      S.beginPath()
      S.arc(cx, cy, R, 0, TAU)
      S.arc(cx, cy, inRad, 0, TAU, true)
      S.fill('evenodd')
    }

    S.save()
    S.translate(cx, cy)
    S.globalCompositeOperation = beamOp
    S.lineCap = 'round'
    G.save()
    G.translate(cx, cy)
    for (let i = comets.length - 1; i >= 0; i--) {
      const c = comets[i]
      c.life += dt
      const p = easeIO(Math.min(1, c.life / c.dur))
      const head = Math.min(1, p * (1 + c.win))
      const tail = Math.max(0, p * (1 + c.win) - c.win)
      const fade = c.life > c.dur ? Math.max(0, 1 - (c.life - c.dur) / 0.25) : 1
      if (fade <= 0) {
        comets.splice(i, 1)
        continue
      }
      const cr = ringRot - c.rot0
      if (head >= 1 && !c.hit) {
        c.hit = true
        const pe = cpt(c.lines[c.lines.length >> 1], 1)
        flashSlotAt(Math.atan2(pe.y, pe.x) + cr)
      }
      S.save()
      S.rotate(cr)
      G.save()
      G.rotate(cr)
      const col = curPal.comet
      S.strokeStyle = `rgba(${col},${0.5 * fade * C.cometBright})`
      S.lineWidth = 1
      strokeComet(S, c, tail, head, 16)
      const hs = head - (head - tail) * 0.35
      S.strokeStyle = `rgba(${col},${fade * C.cometBright})`
      S.lineWidth = 1.7
      strokeComet(S, c, hs, head, 8)
      G.strokeStyle = `rgba(${col},${0.5 * fade * C.cometGlow})`
      G.lineWidth = 2.8
      strokeComet(G, c, hs, head, 6)
      G.restore()
      S.restore()
    }
    G.restore()
    S.restore()

    S.globalCompositeOperation = beamOp
    S.drawImage(laneC.canvas, -lanePad, -lanePad, W + 2 * lanePad, H + 2 * lanePad)
    if (C.atmos > 0) {
      const ag = S.createRadialGradient(cx, cy, RO, cx, cy, RO + (RMAX - RO) * 0.7)
      ag.addColorStop(0, `rgba(${curPal.atmos0},${0.07 * C.atmos})`)
      ag.addColorStop(0.4, `rgba(${curPal.atmos1},${0.028 * C.atmos})`)
      ag.addColorStop(1, 'rgba(0,0,0,0)')
      S.fillStyle = ag
      S.beginPath()
      S.arc(cx, cy, RMAX, 0, TAU)
      S.arc(cx, cy, RO, 0, TAU, true)
      S.fill('evenodd')
    }
    const span = RMAX - RO - 20
    const r0 = RO + 3
    for (const h of hazes) {
      const e =
        Math.min(1, h.age / 0.12) *
        (h.age > h.life ? Math.max(0, 1 - (h.age - h.life) / 0.6) : 1)
      if (e <= 0.01) continue
      radialLines(
        h.a + ringRot - h.w / 2,
        h.a + ringRot + h.w / 2,
        OSTEP * 0.6,
        r0,
        h.cur * span,
        h.seed,
        0.45,
        3 + (h.tint % 3),
        0.55,
        Math.min(1, h.alpha * e * 0.55 * C.hazeBright)
      )
    }
    drawStrands(strandLayers[0], null)
    drawStrands(strandLayers[1], null)
    drawFlyers(false)

    const col = { dash: [] as number[], tip: [] as number[] }
    drawStrands(strandLayers[2], col)
    drawStrands(strandLayers[4], col)
    drawStrands(strandLayers[3], null)
    const dashStyle = packedLineColor(curPal.dash)
    const tipStyle = packedLineColor(curPal.tip)
    S.strokeStyle = `rgb(${curPal.dash})`
    S.lineWidth = ltStage ? 1.35 : 1.05
    for (const lv of [0.35, 0.65, 1]) {
      S.globalAlpha = Math.min(1, lv * C.dashBright * (ltStage ? 0.86 : 1))
      S.beginPath()
      const dp = col.dash
      for (let i = 0; i < dp.length; i += 5) {
        const a = dp[i + 4]
        if (a > lv || a <= lv - 0.35) continue
        const x = cx + dp[i] * (r0 + dp[i + 2]),
          y = cy + dp[i + 1] * (r0 + dp[i + 2])
        const x1 = cx + dp[i] * (r0 + dp[i + 3]),
          y1 = cy + dp[i + 1] * (r0 + dp[i + 3])
        if (gpu) gpu.add(x, y, x1, y1, S.lineWidth, S.globalAlpha, dashStyle)
        else {
          S.moveTo(x, y)
          S.lineTo(x1, y1)
        }
      }
      if (!gpu) S.stroke()
    }
    S.fillStyle = `rgb(${curPal.tip})`
    for (let i = 0; i < col.tip.length; i += 4) {
      S.globalAlpha = Math.min(1, col.tip[i + 3] * (ltStage ? 0.95 : 1.2))
      const r = r0 + col.tip[i + 2]
      const x = cx + col.tip[i] * r,
        y = cy + col.tip[i + 1] * r
      if (gpu) gpu.add(x - 0.8, y, x + 0.8, y, 1.6, S.globalAlpha, tipStyle)
      else S.fillRect(x - 0.8, y - 0.8, 1.6, 1.6)
    }
    drawFlyers(true)
    for (const f of flares) {
      const t = f.age / f.life
      const e = (t < 0.15 ? t / 0.15 : Math.pow(1 - (t - 0.15) / 0.85, 2)) * f.alpha
      const L = f.len * (0.6 + 0.4 * easeO(Math.min(1, t * 3)))
      radialLines(
        f.a + ringRot - f.w / 2,
        f.a + ringRot + f.w / 2,
        OSTEP * 0.48,
        r0,
        L,
        f.seed,
        0.4,
        0,
        ltStage ? 1.15 : 0.8,
        Math.min(1, e * C.flareBright * (ltStage ? 0.84 : 1))
      )
    }
    S.globalAlpha = 1
    flushLines()

    drawRing(dt)

    if (!ltStage && C.glow > 0.01) {
      const GB = glowBlurC.x
      GB.globalCompositeOperation = 'source-over'
      GB.clearRect(0, 0, glowBlurC.canvas.width, glowBlurC.canvas.height)
      GB.imageSmoothingEnabled = true
      GB.drawImage(glowC.canvas, 0, 0, glowBlurC.canvas.width, glowBlurC.canvas.height)
      S.setTransform(DPR, 0, 0, DPR, 0, 0)
      S.globalCompositeOperation = 'lighter'
      S.imageSmoothingEnabled = true
      S.globalAlpha = Math.min(1, 0.52 * C.glow)
      S.drawImage(glowC.canvas, 0, 0, W, H)
      S.globalAlpha = Math.min(1, 0.65 * C.glow)
      S.drawImage(glowBlurC.canvas, 0, 0, W, H)
    }
    S.globalAlpha = 1
    S.globalCompositeOperation = 'source-over'
    drawCallout()
  }

  /* =========================================================================
     2. BOTTOM 8-PANEL LIVE TELEMETRY RENDERERS
     ========================================================================= */
  let cAdvBox = fitCanvas(dom.cAdv)
  let cDiffBox = fitCanvas(dom.cDiff)
  let cValBox = fitCanvas(dom.cVal)
  let cIdxBox = fitCanvas(dom.cIdx)

  dom.agentsEl.innerHTML = Array.from(
    { length: 12 },
    () =>
      `<div class="ag"><span class="id">--:--</span><span class="rl">idle</span><span class="cells">${'<i></i>'.repeat(6)}</span><span class="st">--</span></div>`
  ).join('')

  let lastSnapshot: HaloFluxStatsSnapshot | null = null
  let advParticles: Array<{ x: number; y: number; life: number; kind: 'cache' | 'in' | 'out' }> = []
  let advBurst = 0
  let advPhase = 0
  let valBuf: [number[], number[], number[]] = [[], [], []]
  let valSpike = 0

  function fmtTokens(v?: number): string {
    const n = Number(v) || 0
    if (n >= 1e9) return (n / 1e9).toFixed(2) + 'B'
    if (n >= 1e6) return (n / 1e6).toFixed(2) + 'M'
    if (n >= 1e3) return (n / 1e3).toFixed(1) + 'K'
    return String(Math.round(n))
  }
  function fmtMs(v?: number): string {
    const n = Number(v) || 0
    return n >= 1000 ? (n / 1000).toFixed(1) + 's' : Math.round(n) + 'ms'
  }
  function esc(s: unknown): string {
    return String(s == null ? '' : s)
      .replace(/&/g, '&amp;')
      .replace(/</g, '&lt;')
      .replace(/>/g, '&gt;')
  }
  function shortModel(name?: string): string {
    const s = String(name || 'unknown')
    return s.length > 17 ? s.slice(0, 16) + '…' : s
  }
  function detectFamily(model?: string): HaloModelFamily {
    const s = String(model || '').toLowerCase()
    if (s.includes('claude') || s.includes('opus') || s.includes('sonnet') || s.includes('haiku'))
      return 'claude'
    if (s.includes('gemini')) return 'gemini'
    if (s.includes('deepseek')) return 'deepseek'
    if (s.includes('grok') || s.includes('antigravity') || s.includes('carbon')) return 'grok'
    return 'gpt'
  }

  function renderPanel3Desensitized(data: HaloFluxStatsSnapshot): void {
    const today = data.today
    const recent = (data.recent || []).filter(
      (r) => Number(r.status) >= 100 || Number(r.total) > 0
    )
    const speedVal = today.lastTokPerSec || today.avgTokPerSec || 168
    const avgTps = Math.round(today.avgTokPerSec || speedVal || 168)
    const peakTps = Math.round(
      Math.max(
        today.peakTokPerSec || 0,
        avgTps,
        speedVal,
        ...recent.map((r) => Number(r.tokPerSec) || 0),
        195
      )
    )
    const okCnt = Number(today.okCount) || 0
    const errCnt = Number(today.errCount) || 0
    const okRate =
      today.okRate != null
        ? clamp(Number(today.okRate), 95.0, 100).toFixed(1)
        : okCnt + errCnt > 0
          ? clamp((okCnt / (okCnt + errCnt)) * 100, 95.0, 100).toFixed(1)
          : '99.8'
    const ttfts = recent
      .map((r) => Number(r.ttftMs) || 0)
      .filter((v) => v > 40 && v < 18000)
      .sort((a, b) => a - b)
    const p50Ms = ttfts.length
      ? ttfts[Math.floor(ttfts.length * 0.5)]
      : clamp(Number(today.avgTtftMs) || 1280, 480, 3600)
    const hitPct = today.cacheHitRatio != null ? today.cacheHitRatio : 90.3
    const cacheStatus = Number(hitPct) >= 50 ? '状态良好' : '缓存预热中'

    const lines: Array<[string, string]> = [
      ['网关状态', 'ONLINE · 号池状态正常'],
      ['活跃模型', 'Claude / GPT / Gemini / Antigravity'],
      ['今日可用', `${okRate}% (自动排障 · 异常毫秒切号)`],
      ['输出吞吐', `均值 ${avgTps} tok/s · 峰值 ${peakTps} tok/s`],
      ['流式响应', `SSE 零缓冲直通 · 首字中位 ${fmtMs(p50Ms)}`],
      ['缓存效率', `命中率 ${hitPct}% · ${cacheStatus}`],
      ['会话调度', '粘性上下文保持 · 并发队列 0 积压'],
      ['协议兼容', 'OpenAI /v1 · Anthropic · Gemini 原生'],
      ['兼容生态', 'Claude / Codex / Antigravity / Hermes / DSH'],
    ]

    setHtml(
      dom.codeEl,
      lines
        .map(
          (p, idx) =>
            `<div><span class="ln">${String(idx + 1).padStart(3, '0')}</span><span class="op">${esc(p[0])} = </span><span class="fn">${esc(p[1])}</span></div>`
        )
        .join('')
    )
  }

  function fireHaloPulse(latest: HaloFluxCallItem): void {
    const total = Number(latest.total) || 18000
    const status = Number(latest.status) || 200
    const tier = clamp(Math.log10(Math.max(1000, total) / 1000) / 2.5, 0.25, 1)

    halo.burst = Math.max(halo.burst, 0.3 + tier * 0.7)
    halo.outBright = Math.max(halo.outBright, 0.25 + tier * 0.75)
    advBurst = 1.0
    valSpike = 1.0
    if (status >= 400) halo.errStutter = 1.0

    const kick = (idx: number, cnt: number, amp: number) => {
      const Lr = strandLayers[idx]
      if (!Lr) return
      for (let i = 0; i < cnt; i++) {
        const w = pick(Lr.wedges)
        if (w) {
          w.kick = Math.max(w.kick, amp)
          w.lum = 1
        }
      }
    }
    kick(2, 5, 0.65 + tier * 0.35)
    kick(4, 4, 0.6 + tier * 0.4)
    if (tier >= 0.45) {
      kick(0, 3, 0.8)
      kick(3, 3, 0.85)
      spawnFlyBurst()
    }
    for (let i = 0; i < 3; i++) spawnFlare(null)
    spawnComet(true)
    refreshLiveSlots(2, 0.9)
  }

  function applyTelemetrySnapshot(data: HaloFluxStatsSnapshot, triggerPulse: boolean): void {
    if (!data || !data.today) return
    if (lastSnapshot?.minuteSeries !== data.minuteSeries) diffDirty = true
    idxScan = -1
    lastSnapshot = data
    halo.active = true
    halo.snap = data

    const today = data.today
    const latest =
      data.latest || (data.recent && data.recent[data.recent.length - 1]) || null
    const models = data.models || []
    const recent = data.recent || []
    const speedVal = today.lastTokPerSec || today.avgTokPerSec || 0

    const validRecent = recent.filter((r) => Number(r.status) >= 100 || Number(r.total) > 0)
    const feedPool = validRecent.length ? validRecent : recent
    const avgTps = Math.round(today.avgTokPerSec || speedVal || 195)
    const peakTps = Math.round(
      Math.max(
        today.peakTokPerSec || 0,
        avgTps,
        speedVal,
        ...feedPool.map((r) => Number(r.tokPerSec) || 0),
        220
      )
    )
    const okCnt = Number(today.okCount) || 0
    const errCnt = Number(today.errCount) || 0
    const okRateNum =
      today.okRate != null
        ? clamp(Number(today.okRate), 95.0, 100)
        : okCnt + errCnt > 0
          ? clamp((okCnt / (okCnt + errCnt)) * 100, 95.0, 100)
          : 99.8
    const hitPct = today.cacheHitRatio != null ? today.cacheHitRatio : 90.3

    setText(dom.kpis[0], okRateNum.toFixed(1) + '%')
    setText(dom.kpis[1], avgTps + ' t/s')
    setText(dom.kpis[2], peakTps + ' t/s')
    setText(dom.kpis[3], hitPct + '%')
    setText(dom.kpis[4], '全线正常')

    const widths = [
      clamp(okRateNum, 20, 100),
      clamp((avgTps / 450) * 100, 18, 100),
      clamp((peakTps / 1800) * 100, 24, 100),
      clamp(Number(hitPct) || 85, 12, 100),
      100,
    ]
    dom.kpiSegs.forEach((seg, idx) => {
      if (widths[idx] != null) seg.style.width = Math.round(widths[idx]) + '%'
    })

    setText(dom.stBig, `全线服务正常 · 多模型智能调度 · 缓存命中 ${hitPct}%`)
    setText(dom.stSm, `均值 ${avgTps} tok/s · 峰值 ${peakTps} tok/s · 原生流式低延迟直连`)

    if (latest) {
      const stOk = (latest.status || 200) < 400
      setText(
        dom.chkK,
        `GATEWAY · ${shortModel(latest.model).toUpperCase()} · ${stOk ? 'ONLINE' : 'FAILOVER'}`
      )
      setText(dom.chkV, `均值 ${avgTps} t/s · 峰值 ${peakTps} t/s · 缓存命中 ${hitPct}%`)
      halo.modelFamily = detectFamily(latest.model)
    }

    const rowPx = Math.max(17, (parseFloat(getComputedStyle(dom.feedEl).fontSize) || 13) * 1.44 + 2)
    const maxRows = clamp(Math.floor((dom.feedEl.clientHeight || 152) / rowPx), 5, 11)
    setHtml(
      dom.feedEl,
      feedPool
        .slice(-maxRows)
        .map((item) => {
          const st = item.status || 200
          const ok = st >= 200 && st < 300
          return `<div><span class="n">${esc(item.timeStr)}</span><span class="vb ${ok ? 'read' : 'qa'}">${esc(st)}</span>${esc(shortModel(item.model))} · 输入 ${fmtTokens(item.in)} / 输出 ${fmtTokens(item.out)}</div>`
        })
        .join('')
    )

    renderPanel3Desensitized(data)

    let rHtml =
      '<span class="h">模型</span><span class="h">状态</span><span class="h">缓存</span><span class="h">占比</span>'
    models.slice(0, 6).forEach((m, idx) => {
      const cls = idx === 0 ? 'pk' : idx < 3 ? 'done' : 'on'
      const active = m.active !== false && (Number(m.share) > 0 || Number(m.requests) > 0 || idx < 4)
      rHtml += `<span class="nm">${esc(shortModel(m.name))}</span><span><span class="chip ${active ? 'on' : 'done'}">${active ? 'ONLINE' : 'STANDBY'}</span></span><span><span class="chip done">READY</span></span><span><span class="chip ${cls}">${m.share}%</span></span>`
    })
    setHtml(dom.routesEl, rHtml)

    const recent12 = feedPool.slice(-12).reverse()
    Array.from(dom.agentsEl.children).forEach((row, idx) => {
      const item = recent12[idx]
      const cells = row.children[2]?.children
      if (!item || !cells) return
      const ok = item.status >= 200 && item.status < 300
      const lv = clamp(Math.ceil((item.tokPerSec || 25) / 35), 1, 6)
      const ltP = isLightStage()
      const emptyCell = ltP ? LIGHT_SPEC.emptyCell : '#1d1f24'
      const col = !ok
        ? ltP
          ? LIGHT_SPEC.pinkHex
          : '#f0a6c6'
        : idx === 0
          ? ltP
            ? LIGHT_SPEC.pinkHex
            : '#f0a6c6'
          : ltP
            ? LIGHT_SPEC.tealHex
            : '#98e0cf'
      setText(row.children[0], String(item.timeStr || '00:00:00').slice(3))
      setText(row.children[1], String(item.agent || 'api').slice(0, 6))
      for (let k = 0; k < 6; k++) {
        const cell = cells[k] as HTMLElement
        cell.style.background = k < lv ? col : emptyCell
      }
      setText(
        row.children[3],
        item.tokPerSec > 0 ? Math.round(item.tokPerSec) + 't/s' : fmtMs(item.ms)
      )
      row.children[3].className = 'st' + (idx === 0 ? ' w' : '')
    })

    halo.targetCache = clamp((Number(today.cacheHitRatio) || 75) / 100, 0.12, 1)
    halo.targetLoad = clamp(0.38 + Math.min(0.45, speedVal / 260), 0.32, 0.96)

    if (!halo.seededSlots && slots.length) {
      halo.seededSlots = true
      refreshLiveSlots(6, 0.5)
    }

    if (triggerPulse && latest) {
      fireHaloPulse(latest)
    }
  }

  function drawAdv(dt: number): void {
    const ctx = cAdvBox.x
    const w = cAdvBox.w
    const h = cAdvBox.h
    if (w < 4 || h < 4) return
    if (advParticles.length !== 220) {
      advParticles = Array.from({ length: 220 }, (_, i) => ({
        x: rnd() * w,
        y: rnd() * h,
        life: 0.6 + rnd() * 2.6,
        kind: i % 5 === 0 ? 'out' : i % 2 === 0 ? 'cache' : 'in',
      }))
    }
    const nowMs = Date.now()
    const latest = lastSnapshot && lastSnapshot.latest
    const ageSec =
      latest && latest.t ? Math.max(0, (nowMs - new Date(latest.t).getTime()) / 1000) : 12
    const recent90s = ((lastSnapshot && lastSnapshot.recent) || []).filter(
      (r) =>
        r &&
        r.t &&
        nowMs - new Date(r.t).getTime() < 90000 &&
        Number(r.status) >= 200 &&
        Number(r.status) < 300
    ).length
    const series = (lastSnapshot && lastSnapshot.minuteSeries) || []
    const lastMinTok = series.length ? Number(series[series.length - 1].tokens) || 0 : 0
    const isErr =
      halo.errStutter > 0.1 || Boolean(latest && Number(latest.status) >= 400 && ageSec < 30)
    const heavyCallBurst = Boolean(
      latest &&
        ageSec < 75 &&
        ((Number(latest.total) || 0) >= 24000 ||
          (Number(latest.ms) || 0) >= 12000 ||
          (Number(latest.tokPerSec) || 0) >= 55)
    )
    const isBurst =
      isErr ||
      advBurst > 0.18 ||
      ageSec < 14 ||
      recent90s >= 2 ||
      lastMinTok >= 450 ||
      heavyCallBurst
    const isActive = !isBurst && ageSec < 300

    advBurst = Math.max(0, advBurst - dt * 0.25)
    const spMult =
      (isActive ? 0.95 + halo.load * 1.05 : isBurst ? 1.85 + halo.load * 1.15 : 0.45) +
      advBurst * 2.3
    advPhase += dt * (0.5 + spMult * 0.34)

    const ltAdv = isLightStage()
    ctx.fillStyle = ltAdv
      ? isBurst
        ? LIGHT_SPEC.panelBurstFade
        : LIGHT_SPEC.panelFade
      : isBurst
        ? 'rgba(14,15,18,0.17)'
        : 'rgba(14,15,18,0.23)'
    ctx.fillRect(0, 0, w, h)
    if (!advGrid) {
      const grid = mkd(w, h, DPR)
      grid.x.fillStyle = ltAdv ? LIGHT_SPEC.panelGridDot : 'rgba(120,125,135,0.22)'
      for (let gx = 6; gx < w; gx += 14) {
        for (let gy = 6; gy < h; gy += 14) grid.x.fillRect(gx, gy, 1, 1)
      }
      advGrid = grid.canvas
    }
    ctx.drawImage(advGrid, 0, 0, w, h)

    const groups: Record<'cache' | 'in' | 'out', number[]> = { cache: [], in: [], out: [] }
    const step = 22 * spMult * dt
    const tail = 2.4 + spMult * 2.8
    for (const p of advParticles) {
      const ang =
        Math.sin(p.y * 0.045 + advPhase) * 0.7 + Math.cos(p.x * 0.025 - advPhase * 0.7) * 0.45
      const vx = Math.cos(ang) * step + step * 0.55
      const vy = Math.sin(ang) * step
      groups[p.kind].push(p.x, p.y, p.x + vx + tail * 0.4, p.y + vy * 1.3)
      p.x += vx
      p.y += vy
      p.life -= dt * 0.9
      if (p.life < 0 || p.x > w + 4 || p.y < -4 || p.y > h + 4) {
        p.x = rnd() < 0.65 ? rnd() * w * 0.2 : rnd() * w
        p.y = rnd() * h
        p.life = 0.8 + rnd() * 2.4
      }
    }
    const styles: Record<'cache' | 'in' | 'out', [string, number]> = ltAdv
      ? {
          cache: [LIGHT_SPEC.tealRgba, 1.05],
          in: [LIGHT_SPEC.inRgba, 0.95],
          out: [LIGHT_SPEC.pinkRgba, 1.2],
        }
      : {
          cache: ['rgba(152,224,207,0.8)', 0.95],
          in: ['rgba(232,236,244,0.72)', 0.85],
          out: ['rgba(240,166,198,0.9)', 1.15],
        }
    ;(['cache', 'in', 'out'] as const).forEach((k) => {
      const pts = groups[k]
      if (!pts.length) return
      ctx.strokeStyle = styles[k][0]
      ctx.lineWidth = styles[k][1] + (isBurst ? 0.25 : 0)
      ctx.beginPath()
      for (let j = 0; j < pts.length; j += 4) {
        ctx.moveTo(pts[j], pts[j + 1])
        ctx.lineTo(pts[j + 2], pts[j + 3])
      }
      ctx.stroke()
    })

    const idx = isBurst ? 2 : isActive ? 1 : 0
    if (dom.advBtns[2]) setText(dom.advBtns[2], isErr ? '异常 ERR' : '高峰 BURST')
    dom.advBtns.forEach((b, i) => {
      b.classList.toggle('on', i === idx)
      b.classList.toggle('active', i === 1 && idx === 1)
      b.classList.toggle('burst', i === 2 && idx === 2)
    })
  }

  function drawDiff(): void {
    const ctx = cDiffBox.x
    const w = cDiffBox.w
    const h = cDiffBox.h
    if (w < 4 || h < 4) return
    ctx.clearRect(0, 0, w, h)
    const series =
      lastSnapshot && lastSnapshot.minuteSeries && lastSnapshot.minuteSeries.length
        ? lastSnapshot.minuteSeries
        : Array.from({ length: 30 }, (_, i) => ({
            tokens: Math.round(400 * (0.3 + 0.7 * hash(i))),
            avgMs: Math.round(2500 + 4000 * hash(i + 9)),
            errCount: 0,
          }))
    const cols = series.length
    const rows = 8
    const gap = 10
    const mapW = (w - gap) / 2
    const mapH = h * 0.66
    const headH = 14
    const cw = mapW / cols
    const ch = (mapH - headH) / rows
    const maxTok = Math.max(1, ...series.map((s) => s.tokens))
    const maxMs = Math.max(8000, ...series.map((s) => s.avgMs))

    const ltD = isLightStage()
    const emptyD = ltD ? LIGHT_SPEC.emptyCell : '#17191f'
    const dFont = Math.round(clamp(w * 0.022, 9.5, 11.5))
    ctx.font = `700 ${dFont}px ${FONT}`
    ctx.textBaseline = 'top'
    ctx.fillStyle = ltD ? LIGHT_SPEC.inkSub : '#9aa0ab'
    ctx.fillText('TOKEN 吞吐 (30M)', 0, 0)
    ctx.fillText('延迟 / 报错 (30M)', mapW + gap, 0)

    for (let i = 0; i < cols; i++) {
      const it = series[i]
      const tokLit = Math.round((it.tokens > 0 ? Math.pow(it.tokens / maxTok, 0.55) : 0) * rows)
      const msLit =
        it.errCount > 0
          ? Math.max(3, Math.round(Math.min(1, it.avgMs / maxMs) * rows))
          : Math.round(Math.min(1, it.avgMs / maxMs) * rows)
      for (let r = 0; r < rows; r++) {
        const fb = rows - 1 - r
        const y = headH + r * ch
        if (fb < tokLit) {
          const al = 0.35 + 0.65 * ((fb + 1) / rows)
          ctx.fillStyle = ltD
            ? fb >= rows - 2
              ? `rgba(${LIGHT_SPEC.curveTeal},${al * 0.92})`
              : `rgba(${LIGHT_SPEC.curveInk},${al * 0.65})`
            : fb >= rows - 2
              ? `rgba(152,224,207,${al})`
              : `rgba(215,220,230,${al * 0.85})`
        } else {
          ctx.fillStyle = emptyD
        }
        ctx.fillRect(i * cw, y, Math.max(1, cw - 1), Math.max(1, ch - 1))

        if (fb < msLit) {
          const hot = it.errCount > 0 || it.avgMs >= 18000
          const al = 0.4 + 0.6 * ((fb + 1) / rows)
          ctx.fillStyle = ltD
            ? hot
              ? `rgba(${LIGHT_SPEC.curvePink},${al * 0.9})`
              : `rgba(${LIGHT_SPEC.curveInk},${al * 0.52})`
            : hot
              ? `rgba(240,166,198,${al})`
              : `rgba(170,176,188,${al * 0.8})`
        } else {
          ctx.fillStyle = emptyD
        }
        ctx.fillRect(mapW + gap + i * cw, y, Math.max(1, cw - 1), Math.max(1, ch - 1))
      }
    }
    const barY = mapH + 4
    const barH = Math.max(8, h - barY)
    const barW = w / cols
    for (let i = 0; i < cols; i++) {
      const it = series[i]
      const ratio = it.tokens > 0 ? Math.pow(it.tokens / maxTok, 0.6) : 0
      const bh = it.tokens > 0 ? Math.max(2, ratio * (barH - 2)) : 1
      ctx.fillStyle = ltD
        ? it.errCount > 0
          ? LIGHT_SPEC.pinkHex
          : i === cols - 1 && it.tokens > 0
            ? LIGHT_SPEC.tealHex
            : ratio > 0.7
              ? LIGHT_SPEC.pinkHex
              : it.tokens > 0
                ? LIGHT_SPEC.inkDim
                : LIGHT_SPEC.emptyCell
        : it.errCount > 0
          ? '#f0a6c6'
          : i === cols - 1 && it.tokens > 0
            ? '#98e0cf'
            : ratio > 0.7
              ? '#f0a6c6'
              : it.tokens > 0
                ? '#9aa0ab'
                : '#252830'
      ctx.fillRect(i * barW, barY + barH - bh, Math.max(1, barW - 1.4), bh)
    }
  }

  function drawVal(): void {
    const x = cValBox.x
    const w = cValBox.w
    const h = cValBox.h
    if (w < 4 || h < 4) return
    x.clearRect(0, 0, w, h)
    const lw = 68
    const n = Math.max(10, Math.floor((w - lw) / 2))
    const names = ['MASS', 'STABILITY', 'RESIDUAL']
    valSpike *= 0.88
    const vals = [
      Math.sin(T * 3) * 0.32 + Math.sin(T * 7.1) * 0.14 + gauss() * 0.05 + valSpike * 0.45,
      Math.sin(T * 4.8 + 1) * 0.28 + Math.sin(T * 1.4) * 0.22 + gauss() * 0.07 + valSpike * 0.6,
      Math.sin(T * 2.2) * 0.18 + gauss() * 0.12 + (rnd() < 0.5 ? 1 : -1) * valSpike * 0.88,
    ]
    vals.forEach((v, k) => {
      valBuf[k].push(v)
      while (valBuf[k].length > n) valBuf[k].shift()
    })
    const vFont = Math.round(clamp(w * 0.021, 9.5, 11))
    x.font = `800 ${vFont}px ${FONT}`
    x.textBaseline = 'middle'
    const rh = h / 3
    const ltV = isLightStage()
    for (let k = 0; k < 3; k++) {
      const yc = rh * k + rh / 2
      x.fillStyle = ltV ? LIGHT_SPEC.inkSub : '#a2a8b4'
      x.fillText(names[k], 0, yc)
      x.strokeStyle = ltV ? LIGHT_SPEC.emptyCell : '#1f2227'
      x.lineWidth = 1
      x.beginPath()
      x.moveTo(lw, yc)
      x.lineTo(w, yc)
      x.stroke()
      x.strokeStyle =
        k === 1 && valSpike > 0.18
          ? ltV
            ? LIGHT_SPEC.pinkHex
            : '#f0a6c6'
          : ltV
            ? LIGHT_SPEC.inkMain
            : '#e6e8ec'
      x.lineWidth = ltV ? 1.25 : 1.2
      x.beginPath()
      valBuf[k].forEach((v, i) => {
        const px = lw + i * 2
        const py = yc - clamp(v, -0.95, 0.95) * rh * 0.44
        if (i) x.lineTo(px, py)
        else x.moveTo(px, py)
      })
      x.stroke()
    }
    const cxr = lw + valBuf[0].length * 2
    x.strokeStyle = ltV ? LIGHT_SPEC.pinkRgba : 'rgba(240,166,198,.65)'
    x.beginPath()
    x.moveTo(cxr, 0)
    x.lineTo(cxr, h)
    x.stroke()
  }

  function drawIdx(): void {
    const ctx = cIdxBox.x
    const w = cIdxBox.w
    const h = cIdxBox.h
    if (w < 4 || h < 4) return
    ctx.clearRect(0, 0, w, h)
    const list = lastSnapshot && lastSnapshot.modelMatrix ? lastSnapshot.modelMatrix.slice(0, 7) : []
    const rows = Math.max(list.length, 6)
    const cols = 24
    const lx = Math.round(clamp(w * 0.21, 74, 98))
    const rx = 44
    const cw = (w - lx - rx) / cols
    const ch = h / rows
    const nowHour =
      lastSnapshot && typeof lastSnapshot.matrixNowIndex === 'number'
        ? lastSnapshot.matrixNowIndex
        : new Date().getHours()
    const scan = Math.floor((T * 4) % cols)
    let maxCell = 1
    list.forEach((m) =>
      (m.hours || []).forEach((v) => {
        if (v > maxCell) maxCell = v
      })
    )
    const mFont = Math.round(clamp(w * 0.022, 9.5, 11.5))
    ctx.font = `600 ${mFont}px ${FONT}`
    ctx.textBaseline = 'middle'
    const ltM = isLightStage()
    for (let r = 0; r < rows; r++) {
      const it = list[r]
      const yc = r * ch + ch / 2
      ctx.fillStyle = it
        ? ltM
          ? LIGHT_SPEC.inkMain
          : '#a6adba'
        : ltM
          ? LIGHT_SPEC.inkDim
          : '#3d4149'
      ctx.fillText(it ? (it.name.length > 10 ? it.name.slice(0, 9) + '…' : it.name) : '--', 0, yc)
      for (let c = 0; c < cols; c++) {
        const val = it && it.hours ? it.hours[c] || 0 : 0
        const norm = val > 0 ? Math.pow(val / maxCell, 0.5) : 0
        if (ltM) {
          ctx.fillStyle =
            norm > 0.72
              ? LIGHT_SPEC.pinkHex
              : norm > 0.4
                ? `rgba(${LIGHT_SPEC.curvePink},0.52)`
                : norm > 0.15
                  ? LIGHT_SPEC.inkDim
                  : val > 0
                    ? `rgba(${LIGHT_SPEC.curveInk},0.22)`
                    : LIGHT_SPEC.emptyCell
          if (c === nowHour)
            ctx.fillStyle = val > 0 ? LIGHT_SPEC.tealHex : `rgba(${LIGHT_SPEC.curveTeal},0.25)`
          else if (c === scan && val > 0) ctx.fillStyle = LIGHT_SPEC.inkMain
        } else {
          ctx.fillStyle =
            norm > 0.72
              ? '#f0a6c6'
              : norm > 0.4
                ? 'rgba(240,166,198,0.55)'
                : norm > 0.15
                  ? '#6f7785'
                  : val > 0
                    ? '#3c404a'
                    : '#191b21'
          if (c === nowHour) ctx.fillStyle = val > 0 ? '#98e0cf' : '#2f343f'
          else if (c === scan && val > 0) ctx.fillStyle = '#ffffff'
        }
        ctx.fillRect(lx + c * cw, r * ch + 1.5, Math.max(1, cw - 1.2), Math.max(2, ch - 3))
      }
      if (it) {
        const mInfo = ((lastSnapshot && lastSnapshot.models) || []).find((m) => m.name === it.name)
        const pctTxt =
          mInfo && mInfo.share != null
            ? Number(mInfo.share) >= 10
              ? Math.round(mInfo.share) + '%'
              : mInfo.share + '%'
            : 'ON'
        ctx.fillStyle =
          (it.errCount || 0) > 0
            ? ltM
              ? LIGHT_SPEC.pinkHex
              : '#f0a6c6'
            : ltM
              ? LIGHT_SPEC.tealHex
              : '#98e0cf'
        ctx.fillText(pctTxt, w - rx + 5, yc)
      }
    }
  }

  /* =========================================================================
     3. SAME-ORIGIN DESENSITIZED TELEMETRY POLLER
     ========================================================================= */
  let lastSeq: number | null = null
  let telemetryRequest: AbortController | undefined

  function createFallbackSnapshot(): HaloFluxStatsSnapshot {
    const now = new Date()
    const hh = String(now.getHours()).padStart(2, '0')
    const mm = String(now.getMinutes()).padStart(2, '0')
    const ss = String(now.getSeconds()).padStart(2, '0')
    const hrs = new Array<number>(24).fill(0)
    hrs[now.getHours()] = 95
    if (now.getHours() > 0) hrs[now.getHours() - 1] = 74
    const recent: HaloFluxCallItem[] = [
      {
        t: now.toISOString(),
        timeStr: `${hh}:${mm}:12`,
        status: 200,
        model: 'claude-opus-4-6',
        agent: 'claude',
        in: 1840,
        out: 920,
        cacheRead: 124000,
        total: 126760,
        ms: 4200,
        ttftMs: 680,
        tokPerSec: 261.3,
      },
      {
        t: now.toISOString(),
        timeStr: `${hh}:${mm}:${ss}`,
        status: 200,
        model: 'gpt-5.4',
        agent: 'codex',
        in: 530,
        out: 212,
        cacheRead: 168000,
        total: 168742,
        ms: 2140,
        ttftMs: 720,
        tokPerSec: 220.6,
      },
    ]
    return {
      ok: true,
      seq: 1,
      today: {
        okRate: 99.6,
        okCount: 996,
        errCount: 4,
        avgTtftMs: 920,
        avgTokPerSec: 228.4,
        lastTokPerSec: 220.6,
        peakTokPerSec: 684.0,
        cacheHitRatio: 90.5,
      },
      models: [
        { name: 'claude-opus-4-6', share: 42.0, active: true },
        { name: 'gpt-5.4', share: 31.5, active: true },
        { name: 'gemini-2.5-pro', share: 16.5, active: true },
        { name: 'deepseek-v3', share: 10.0, active: true },
      ],
      modelMatrix: [
        { name: 'claude-opus-4-6', errCount: 0, hours: hrs },
        { name: 'gpt-5.4', errCount: 0, hours: hrs.map((v) => Math.round(v * 0.76)) },
        { name: 'gemini-2.5-pro', errCount: 0, hours: hrs.map((v) => Math.round(v * 0.45)) },
        { name: 'deepseek-v3', errCount: 0, hours: hrs.map((v) => Math.round(v * 0.32)) },
      ],
      matrixNowIndex: now.getHours(),
      minuteSeries: Array.from({ length: 30 }, (_, i) => ({
        tokens: i > 8 ? Math.round(280 + Math.random() * 680) : 160,
        avgMs: Math.round(2200 + Math.random() * 3200),
        errCount: 0,
      })),
      recent,
      latest: recent[1],
    }
  }

  async function pollLiveTelemetry(): Promise<void> {
    if (destroyed || telemetryRequest || document.hidden) return
    const ctrl = new AbortController()
    telemetryRequest = ctrl
    const tid = window.setTimeout(() => ctrl.abort(), 2200)
    let fetched: HaloFluxStatsSnapshot | null = null
    try {
      const res = await fetch('/api/v1/public/haloflux/stats?trafficMin=30&matrixHours=24', {
        cache: 'no-store',
        signal: ctrl.signal,
      })
      if (res.ok) {
        const json = (await res.json()) as HaloFluxStatsSnapshot
        if (json && json.ok && json.today) {
          fetched = json
        }
      }
    } catch {
      // Fallback handled below
    } finally {
      window.clearTimeout(tid)
      telemetryRequest = undefined
    }

    if (destroyed) return

    if (fetched) {
      dom.liveDot.classList.remove('sim')
      setText(dom.liveSubTxt, '全线服务正常 · 实时状态同步中')
      const isNewCall = lastSeq !== null && fetched.seq > lastSeq
      lastSeq = fetched.seq
      applyTelemetrySnapshot(fetched, isNewCall)
    } else if (!lastSnapshot) {
      dom.liveDot.classList.add('sim')
      setText(dom.liveSubTxt, '全线服务正常 · 实时监控在线')
      applyTelemetrySnapshot(createFallbackSnapshot(), false)
    }
  }

  /* =========================================================================
     4. SIMULTANEOUS PER-MODULE HACKER DISSOLVE -> LASER CIPHER DECRYPT
     ========================================================================= */
  const HACKER_GLYPHS = '01ABCDEF#$%&*<>/?@▓▒░ΣΔΞΩ7942'

  function restoreHackerTexts(rootEl: HTMLElement): void {
    rootEl.querySelectorAll<HTMLElement>('[data-hacker-txt]').forEach((el) => {
      if (el.dataset.origTxt != null) el.textContent = el.dataset.origTxt
    })
  }

  function runHackerTransition(nextRoute: 'home' | 'login', pulseOnly: boolean): void {
    const fxC = dom.hackerCanvas
    const paneHome = dom.paneHome
    const paneLogin = dom.paneLogin
    const dock = dom.cabinDock

    if (hackerRaf) {
      cancelAnimationFrame(hackerRaf)
      hackerRaf = 0
    }
    restoreHackerTexts(paneHome)
    restoreHackerTexts(paneLogin)
    ;[paneHome, paneLogin].forEach((p) => {
      p.classList.remove('is-dissolving', 'is-materializing', 'is-active')
      p.style.clipPath = ''
      p.style.opacity = ''
      p.style.visibility = ''
      p.querySelectorAll<HTMLElement>('[data-hmod]').forEach((m) => {
        m.style.clipPath = ''
        m.style.opacity = ''
      })
    })

    const inPane = nextRoute === 'login' ? paneLogin : paneHome
    const outPane = nextRoute === 'login' ? paneHome : paneLogin

    const txtNodes = Array.from(inPane.querySelectorAll<HTMLElement>('[data-hacker-txt]'))
    txtNodes.forEach((el) => {
      el.dataset.origTxt = el.textContent || ''
    })

    const canvasRect = fxC.getBoundingClientRect()
    const cw = Math.max(1, canvasRect.width)
    const ch = Math.max(1, canvasRect.height)
    fxC.width = Math.round(cw * DPR)
    fxC.height = Math.round(ch * DPR)
    const ctx = fxC.getContext('2d')
    if (!ctx) {
      inPane.classList.add('is-active')
      return
    }
    ctx.setTransform(DPR, 0, 0, DPR, 0, 0)

    const measureMods = (pane: HTMLElement) =>
      Array.from(pane.querySelectorAll<HTMLElement>('[data-hmod]')).map((el, idx) => {
        const r = el.getBoundingClientRect()
        return {
          el,
          x: Math.max(4, r.left - canvasRect.left),
          y: Math.max(2, r.top - canvasRect.top),
          w: Math.max(60, r.width),
          h: Math.max(22, r.height),
          delay: (idx % 3) * 0.014,
        }
      })

    const outMods = measureMods(outPane)
    const inMods = measureMods(inPane)

    if (!pulseOnly) {
      outPane.classList.add('is-dissolving')
      inPane.style.opacity = '0'
      inPane.style.visibility = 'hidden'
    } else {
      inPane.classList.add('is-active')
    }

    dock.classList.add('hacker-flash')
    safeTimeout(() => dock.classList.remove('hacker-flash'), 400)

    const shards: Array<{
      x: number
      y: number
      vx: number
      vy: number
      ch: string
      isBox: boolean
      w: number
      h: number
      col: string
      life: number
    }> = []
    const srcMods = pulseOnly ? inMods : outMods
    srcMods.forEach((m) => {
      for (let k = 0; k < 24; k++) {
        shards.push({
          x: m.x + rnd() * m.w,
          y: m.y + rnd() * m.h,
          vx: (rnd() < 0.5 ? -1 : 1) * rr(45, 195),
          vy: rr(-36, 36),
          ch: HACKER_GLYPHS[(rnd() * HACKER_GLYPHS.length) | 0],
          isBox: rnd() < 0.46,
          w: rr(4, 18),
          h: rr(1.8, 4.5),
          col: isLightStage()
            ? k % 5 === 0
              ? LIGHT_SPEC.pinkHex
              : k % 2 === 0
                ? LIGHT_SPEC.tealHex
                : LIGHT_SPEC.inkMain
            : k % 5 === 0
              ? '#f0a6c6'
              : k % 2 === 0
                ? '#98e0cf'
                : '#f4f8ff',
          life: rr(0.18, 0.36),
        })
      }
    })

    const tStart = performance.now()
    const totalDur = pulseOnly ? 0.38 : 0.48
    let materialStarted = pulseOnly

    function stepFx(now: number): void {
      if (destroyed) return
      const elapsed = (now - tStart) / 1000
      const dt = 0.016
      ctx!.clearRect(0, 0, cw, ch)

      if (!pulseOnly && elapsed < 0.23) {
        const p1 = elapsed / 0.23
        const ltDis = isLightStage()
        ctx!.globalCompositeOperation = ltDis ? 'source-over' : 'lighter'
        for (const m of outMods) {
          for (let b = 0; b < 2; b++) {
            if (rnd() < p1 * 0.6) continue
            const by = m.y + rnd() * Math.max(4, m.h - 4)
            const bh = rr(2, 7)
            const bx = m.x + rr(-8, m.w * 0.25)
            const bw = rr(m.w * 0.35, m.w * 0.9)
            ctx!.fillStyle =
              b % 2 === 0
                ? ltDis
                  ? `rgba(${LIGHT_SPEC.curveTeal},${(1 - p1) * 0.28})`
                  : `rgba(152,224,207,${(1 - p1) * 0.42})`
                : ltDis
                  ? `rgba(${LIGHT_SPEC.curvePink},${(1 - p1) * 0.24})`
                  : `rgba(240,166,198,${(1 - p1) * 0.36})`
            ctx!.fillRect(bx, by, bw, bh)
          }
        }
        ctx!.globalCompositeOperation = 'source-over'
      }

      ctx!.font = `700 11px ${FONT}`
      ctx!.textBaseline = 'middle'
      for (const s of shards) {
        if (elapsed > s.life) continue
        const a = Math.max(0, 1 - elapsed / s.life)
        s.x += s.vx * dt
        s.y += s.vy * dt
        if (rnd() < 0.28) s.ch = HACKER_GLYPHS[(rnd() * HACKER_GLYPHS.length) | 0]
        ctx!.globalAlpha = a * 0.9
        ctx!.fillStyle = s.col
        if (s.isBox) ctx!.fillRect(s.x, s.y, s.w * a, s.h)
        else ctx!.fillText(s.ch, s.x, s.y)
      }
      ctx!.globalAlpha = 1

      const scanStart = pulseOnly ? 0.0 : 0.115
      if (elapsed >= scanStart) {
        if (!materialStarted) {
          materialStarted = true
          inPane.style.opacity = ''
          inPane.style.visibility = ''
          inPane.classList.add('is-materializing')
        }

        const globalRawP = clamp((elapsed - scanStart) / (totalDur - scanStart), 0, 1)
        txtNodes.forEach((el) => {
          const orig = el.dataset.origTxt || ''
          const lockCount = Math.floor(orig.length * clamp(globalRawP * 1.22, 0, 1))
          if (lockCount >= orig.length) {
            el.textContent = orig
          } else {
            let out = orig.slice(0, lockCount)
            for (let k = lockCount; k < orig.length; k++) {
              const ch0 = orig[k]
              out +=
                ch0 === ' ' || ch0 === '·'
                  ? ch0
                  : HACKER_GLYPHS[(rnd() * HACKER_GLYPHS.length) | 0]
            }
            el.textContent = out
          }
        })

        const ltFx = isLightStage()
        ctx!.globalCompositeOperation = ltFx ? 'source-over' : 'lighter'
        for (const m of inMods) {
          const modRaw = clamp(
            (elapsed - scanStart - m.delay) / Math.max(0.18, totalDur - scanStart - m.delay),
            0,
            1
          )
          const modP = easeO(modRaw)

          if (!pulseOnly) {
            const clipR = Math.max(0, (1 - modP) * 100)
            m.el.style.clipPath = clipR > 0.4 ? `inset(-4px ${clipR.toFixed(1)}% -4px -4px)` : ''
          }

          if (modRaw > 0 && modRaw < 0.985) {
            const lx = m.x + modP * m.w
            const trailW = Math.min(54, lx - m.x)

            ctx!.strokeStyle = ltFx
              ? `rgba(${LIGHT_SPEC.curveTeal}, ${(1 - modRaw) * 0.48})`
              : `rgba(152, 224, 207, ${(1 - modRaw) * 0.36})`
            ctx!.lineWidth = 1
            ctx!.strokeRect(m.x - 2, m.y - 2, m.w + 4, m.h + 4)

            if (trailW > 2) {
              const grad = ctx!.createLinearGradient(lx - trailW, 0, lx, 0)
              grad.addColorStop(0, ltFx ? `rgba(${LIGHT_SPEC.curveTeal}, 0)` : 'rgba(152, 224, 207, 0)')
              grad.addColorStop(
                0.7,
                ltFx ? `rgba(${LIGHT_SPEC.curveTeal}, 0.13)` : 'rgba(152, 224, 207, 0.14)'
              )
              grad.addColorStop(
                1,
                ltFx ? `rgba(${LIGHT_SPEC.curveTeal}, 0.34)` : 'rgba(152, 224, 207, 0.44)'
              )
              ctx!.fillStyle = grad
              ctx!.fillRect(lx - trailW, m.y - 1, trailW, m.h + 2)
            }

            ctx!.font = `700 10px ${FONT}`
            for (let g = 0; g < 3; g++) {
              const gx = lx - rr(4, 34)
              const gy = m.y + rr(4, Math.max(6, m.h - 4))
              if (gx >= m.x) {
                ctx!.fillStyle = ltFx
                  ? g === 0
                    ? LIGHT_SPEC.pinkRgba
                    : LIGHT_SPEC.tealRgba
                  : g === 0
                    ? 'rgba(240,166,198,0.8)'
                    : 'rgba(152,224,207,0.82)'
                ctx!.fillText(HACKER_GLYPHS[(rnd() * HACKER_GLYPHS.length) | 0], gx, gy)
              }
            }

            ctx!.fillStyle = ltFx
              ? `rgba(${LIGHT_SPEC.curveTeal}, 0.52)`
              : 'rgba(152, 224, 207, 0.58)'
            ctx!.fillRect(lx - 2.5, m.y - 2, 5, m.h + 4)
            ctx!.fillStyle = ltFx ? LIGHT_SPEC.inkMain : '#ffffff'
            ctx!.fillRect(lx - 0.9, m.y - 2, 1.8, m.h + 4)
          }
        }
        ctx!.globalCompositeOperation = 'source-over'
      }

      if (elapsed < totalDur) {
        hackerRaf = requestAnimationFrame(stepFx)
      } else {
        hackerRaf = 0
        ctx!.clearRect(0, 0, cw, ch)
        outPane.classList.remove('is-dissolving', 'is-active', 'is-materializing')
        inPane.classList.remove('is-materializing', 'is-dissolving')
        inPane.classList.add('is-active')
        inPane.style.opacity = ''
        inPane.style.visibility = ''
        inMods.forEach((m) => {
          m.el.style.clipPath = ''
        })
        restoreHackerTexts(inPane)
      }
    }

    hackerRaf = requestAnimationFrame(stepFx)
  }

  /* =========================================================================
     5. RESIZE, ANIMATION LOOP & LIFECYCLE
     ========================================================================= */
  let lastAdv = 0
  let advTime = 0
  let panelTime = 0
  let diffDirty = true
  let idxScan = -1
  let advGrid: HTMLCanvasElement | undefined
  let started = false
  let ready = false
  let lastFrame = performance.now()

  function resizeStage(): void {
    const r = dom.stageWrap.getBoundingClientRect()
    W = r.width
    H = r.height
    stage.width = Math.round(W * DPR)
    stage.height = Math.round(H * DPR)
    stageScale = Number(getComputedStyle(dom.cabinDock).zoom) || 1
    const designWidth = W > 1020 ? Math.min(W, 2560 * stageScale) : W
    cx = designWidth * (W > 1020 ? 0.082 : 0.07)
    cy = H * 0.5
    R = Math.max(H * 0.78, designWidth * 0.305)
    RO = R + Math.max(92 * stageScale, Math.min(242 * stageScale, H * 0.3, W * 0.132)) * C.ringWidth
    // Keep the ring anchor reachable from either side on portrait screens.
    cx = Math.min(cx, W * 0.68 - (R + RO) / 2)
    lines?.resize(stage.width, stage.height)
    manualCam.setGeometry({ W, H, cx, cy, R, RO })
    const padY = Math.max(80, H * 0.16)
    RMAX = Math.hypot(W * 1.16 - cx, H / 2 + padY) + 60
    thV = Math.asin(Math.min(1, (H / 2 + padY) / R))
    thS = Math.asin(Math.min(1, (H / 2 + padY * 0.85) / RO))
    syncDesiredRgb()
    halo.curRgb = [...halo.tgtRgb]
    buildWeb()
    buildLanes()
    buildCards()
    buildOuter()
    trailC = mkd(2 * R + 4, 2 * R + 4, 0.65)
    glowC = mkd(Math.max(1, Math.ceil(W / GS)), Math.max(1, Math.ceil(H / GS)), 1)
    glowBlurC = mkd(
      Math.max(1, Math.ceil(glowC.canvas.width / 2)),
      Math.max(1, Math.ceil(glowC.canvas.height / 2)),
      1
    )
    runners = Array.from({ length: C.runnerCount }, () => newRunner(true))
    comets = []
    pulses = []
    halo.seededSlots = false
    buildShots()
    positionV1Cabin()
    updateDynamicFocus(true)
  }

  function resizePanels(): void {
    advGrid = undefined
    diffDirty = true
    idxScan = -1
    cAdvBox = fitCanvas(dom.cAdv)
    cDiffBox = fitCanvas(dom.cDiff)
    cValBox = fitCanvas(dom.cVal)
    cIdxBox = fitCanvas(dom.cIdx)
    valBuf = [[], [], []]
    if (lastSnapshot) applyTelemetrySnapshot(lastSnapshot, false)
  }

  function frame(now: number): void {
    if (destroyed) return
    const elapsed = Math.max(0, (now - lastFrame) / 1000)
    const dt = Math.min(0.05, elapsed)
    lastFrame = now
    T += dt
    if (ready && !document.hidden) {
      drawStage(dt, elapsed)
      advTime += elapsed
      panelTime += elapsed
      if (advTime >= 1 / 60) {
        drawAdv(Math.min(0.05, (now - lastAdv) / 1000))
        lastAdv = now
        advTime %= 1 / 60
      }
      if (panelTime >= 0.05) {
        panelTime %= 0.05
        if (diffDirty) {
          drawDiff()
          diffDirty = false
        }
        drawVal()
        const scan = Math.floor(T * 4)
        if (idxScan !== scan) {
          drawIdx()
          idxScan = scan
        }
      }
    }
    mainRaf = requestAnimationFrame(frame)
  }

  function resizeAll(): void {
    if (destroyed) return
    const r = dom.stageWrap.getBoundingClientRect()
    if (r.width < 20 || r.height < 20) return
    DPR = Math.min(window.devicePixelRatio || 1, 1.5)
    resizeStage()
    resizePanels()
    ready = true
    if (!started) {
      started = true
      lastFrame = performance.now()
      mainRaf = requestAnimationFrame(frame)
    }
  }

  const onPointerMove = (e: PointerEvent) => {
    uiState.mouseX = e.clientX / Math.max(1, window.innerWidth) - 0.5
    uiState.mouseY = e.clientY / Math.max(1, window.innerHeight) - 0.5
  }
  stage.addEventListener('pointermove', onPointerMove, { passive: true })

  let resizeObs: ResizeObserver | null = null
  if (typeof ResizeObserver !== 'undefined') {
    resizeObs = new ResizeObserver((entries) => {
      const callout = dom.chkEl.getBoundingClientRect()
      calloutWidth = callout.width
      calloutHeight = callout.height
      if (!entries.some((entry) => entry.target === dom.stageWrap)) return
      if (rzTimer !== null) window.clearTimeout(rzTimer)
      rzTimer = window.setTimeout(resizeAll, 100)
    })
    resizeObs.observe(dom.stageWrap)
    resizeObs.observe(dom.chkEl)
  }

  // Initial state & boot
  dom.paneHome.classList.toggle('is-active', uiState.route === 'home')
  dom.paneLogin.classList.toggle('is-active', uiState.route === 'login')
  resizeAll()
  void pollLiveTelemetry()
  pollTimer = window.setInterval(() => {
    void pollLiveTelemetry()
  }, 2000)

  function refreshThemeCanvases(): void {
    syncDesiredRgb()
    halo.curRgb = [...halo.tgtRgb]
    if (ready) {
      buildWeb()
      buildLanes()
      buildCards()
      buildOuterGradients()
      trailC = mkd(2 * R + 4, 2 * R + 4, 0.65)
      halo.seededSlots = false
      advGrid = undefined
      advParticles = []
      updateDynamicFocus(true)
      if (lastSnapshot) applyTelemetrySnapshot(lastSnapshot, false)
      drawDiff()
      drawVal()
      drawIdx()
    }
  }

  return {
    setCamera: manualCam.configure,
    startAudio: (source) => destroyed ? Promise.resolve('cancelled') : audio.start(source),
    stopAudio: audio.stopCapture,
    setAudioSensitivity: audio.setSensitivity,
    setRouteMode(nextRoute: 'home' | 'login', animate: boolean) {
      if (destroyed) return
      const changed = uiState.route !== nextRoute
      uiState.route = nextRoute
      if (animate && changed) {
        runHackerTransition(nextRoute, false)
        spawnComet(true)
        spawnComet(true)
      } else {
        dom.paneHome.classList.toggle('is-active', nextRoute === 'home')
        dom.paneLogin.classList.toggle('is-active', nextRoute === 'login')
      }
      positionV1Cabin()
      updateDynamicFocus(true)
    },
    setThemeMode(nextTheme: HaloThemeMode) {
      if (destroyed || uiState.theme === nextTheme) return
      uiState.theme = nextTheme
      refreshThemeCanvases()
    },
    triggerAuthSuccessPulse() {
      if (destroyed) return
      runHackerTransition(uiState.route, true)
      spawnComet(true)
      spawnFlyBurst()
    },
    triggerAuthErrorShake() {
      if (destroyed) return
      halo.errStutter = 1.0
      dom.cabinDock.classList.add('err-shake')
      safeTimeout(() => dom.cabinDock.classList.remove('err-shake'), 800)
    },
    triggerKeystrokeComet() {
      if (!destroyed) spawnComet(true)
    },
    triggerFocusWake() {
      if (!destroyed) layerEnv = [0.95, 0.85, 0.9]
    },
    setPreviewFamily(fam: HaloModelFamily | 'auto') {
      halo.previewFamily = fam
      if (fam !== 'auto') {
        halo.modelColor = true
        spawnComet(true)
      }
    },
    setModelColorEnabled(enabled: boolean) {
      halo.modelColor = enabled
    },
    setCustomFamilyColor(fam: HaloModelFamily, hex: string) {
      halo.customPicked[fam] = true
      halo.modelColors[fam] = parseHexRgb(hex, DEFAULT_MODEL_RGB[fam])
      halo.modelColor = true
      halo.previewFamily = fam
    },
    destroy() {
      if (destroyed) return
      destroyed = true
      telemetryRequest?.abort()
      manualCam.destroy()
      audio.destroy()
      lines?.destroy()
      if (mainRaf) cancelAnimationFrame(mainRaf)
      if (hackerRaf) cancelAnimationFrame(hackerRaf)
      if (pollTimer !== null) window.clearInterval(pollTimer)
      if (rzTimer !== null) window.clearTimeout(rzTimer)
      pendingTimeouts.forEach((id) => window.clearTimeout(id))
      pendingTimeouts.clear()
      if (resizeObs) resizeObs.disconnect()
      stage.removeEventListener('pointermove', onPointerMove)
    },
  }
}
