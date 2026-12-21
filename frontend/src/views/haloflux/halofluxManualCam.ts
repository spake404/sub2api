export type CameraMode = 'manual' | 'auto_only' | 'hybrid'
type Camera = { x: number; y: number; z: number }
export function createManualCam(
  stage: HTMLCanvasElement,
  cam: Camera,
  changed: (mode: CameraMode, zoom: number) => void
) {
  const MIN_Z = 1,
    MAX_Z = 3,
    RETURN_SEC = 30
  const clamp = (v: number, lo: number, hi: number) => Math.max(lo, Math.min(hi, v))
  let W = 0,
    H = 0,
    refX = 0,
    refY = 0,
    mode: CameraMode = 'hybrid'
  const smooth = 0.55,
    pan = 1
  let nx = 0,
    ny = 0,
    targetZ = 1,
    takeoverRemaining = 0,
    returning = false
  const isManualActive = () => mode === 'manual' || takeoverRemaining > 0
  function configure(next: CameraMode, zoom = cam.z) {
    const active = isManualActive()
    if (next !== mode) takeoverRemaining = 0
    mode = next
    stage.style.touchAction = mode === 'auto_only' ? touchAction : 'none'
    returning = active && !isManualActive()
    if (mode === 'manual') targetZ = clamp(zoom, MIN_Z, MAX_Z)
    changed(mode, targetZ)
  }
  function setGeometry(g: { W: number; H: number; cx: number; cy: number; R: number; RO: number }) {
    W = g.W
    H = g.H
    refX = g.cx + (g.R + g.RO) / 2
    refY = g.cy
  }
  function zoom(scale: number) {
    if (mode === 'auto_only') return
    targetZ = clamp((isManualActive() ? targetZ : cam.z) * scale, MIN_Z, MAX_Z)
    returning = false
    if (mode === 'hybrid') takeoverRemaining = RETURN_SEC
    changed(mode, targetZ)
  }
  function onPointerMove({ clientX, clientY }: MouseEvent) {
    if (!isManualActive()) return
    const rect = stage.getBoundingClientRect()
    if (!rect.width || !rect.height) return
    const u = (clientX - rect.left) / rect.width,
      v = (clientY - rect.top) / rect.height
    const x = u * W,
      y = v * H
    // MouseEvent coordinates can be rounded to integer CSS pixels.
    nx =
      Math.abs(x - refX) < 1
        ? 0
        : clamp((x - refX) / Math.max(120, x < refX ? refX : W - refX), -1, 1)
    ny = Math.abs(y - refY) < 1 ? 0 : clamp((y - refY) / Math.max(80, H / 2), -1, 1)
  }
  function onDrag(dx: number, dy: number) {
    if (!isManualActive() || !W) return
    nx = clamp(nx + (2 * dx) / W, -1, 1)
    ny = clamp(ny + (2 * dy) / H, -1, 1)
  }
  function reset() {
    if (mode === 'hybrid') returning = true
    nx = ny = takeoverRemaining = 0
    targetZ = 1
    changed(mode, targetZ)
  }
  function step(dt: number, elapsed = dt) {
    if (takeoverRemaining > 0) {
      takeoverRemaining -= elapsed
      if (takeoverRemaining <= 1e-9) {
        takeoverRemaining = 0
        returning = true
      }
    }
    if (returning) {
      returning = false
      return 'return_to_auto'
    }
    if (!isManualActive()) return 'auto'
    const rate = 2 + 5 * smooth + 6 * smooth * smooth
    const k = 1 - Math.exp(-dt * rate)
    cam.z *= Math.exp(Math.log(targetZ / cam.z) * k)
    if (Math.abs(cam.z - targetZ) < 1e-7) cam.z = targetZ
    const travel = ((1 - 1 / cam.z) * Math.min(1.15, 0.75 + 0.35 * pan)) / 2
    const maxPanX = W * Math.max(0.13 * pan, travel)
    const maxPanY = H * Math.max(0.09 * pan, travel)
    cam.x += (W / 2 + nx * maxPanX - cam.x) * k
    cam.y += (H / 2 + ny * maxPanY - cam.y) * k
    return 'manual'
  }

  const listeners = new AbortController()
  const { signal } = listeners
  const touchAction = stage.style.touchAction
  stage.style.touchAction = 'none'
  stage.addEventListener(
    'pointermove',
    (e) => {
      if (e.target === stage && e.pointerType !== 'touch') onPointerMove(e)
    },
    { signal }
  )
  stage.addEventListener(
    'wheel',
    (e) => {
      if (e.target !== stage || mode === 'auto_only' || e.defaultPrevented || !e.deltaY) return
      e.preventDefault()
      const dy = e.deltaY * (e.deltaMode === 1 ? 16 : e.deltaMode === 2 ? H : 1)
      zoom(Math.exp(-clamp(dy, -480, 480) * 0.0016))
      onPointerMove(e)
    },
    { signal, passive: false }
  )
  document.addEventListener(
    'keydown',
    (e) => {
      if (e.repeat || e.ctrlKey || e.altKey || e.metaKey || e.defaultPrevented || e.isComposing)
        return
      if (
        e.target instanceof Element &&
        e.target.closest(
          'input,textarea,select,button,[contenteditable],.hf-cabin,.color-pop,.hf-audio-prompt,.panels,.hf-header'
        )
      )
        return
      if (e.key.toLowerCase() === 'v')
        configure(mode === 'hybrid' ? 'auto_only' : mode === 'auto_only' ? 'manual' : 'hybrid')
      if (e.key.toLowerCase() === 'r' && mode !== 'auto_only') reset()
    },
    { signal }
  )
  for (const type of ['mousedown', 'auxclick'] as const)
    stage.addEventListener(
      type,
      (e) => {
        if (e.target !== stage || e.button !== 1 || mode === 'auto_only') return
        e.preventDefault()
        if (type === 'auxclick') reset()
      },
      { signal }
    )
  let previous: Touch[] = []
  const distance = ([a, b]: Touch[]) => Math.hypot(a.clientX - b.clientX, a.clientY - b.clientY)
  for (const type of ['touchstart', 'touchmove', 'touchend', 'touchcancel'] as const)
    stage.addEventListener(
      type,
      (e) => {
        if (e.target !== stage || mode === 'auto_only') return
        const points = Array.from(e.targetTouches).filter((t) => t.target === stage)
        if (type === 'touchmove' && previous.length === points.length) {
          if (points.length === 2 && distance(previous) > 0)
            zoom(distance(points) / distance(previous))
          if (points.length === 1)
            onDrag(points[0].clientX - previous[0].clientX, points[0].clientY - previous[0].clientY)
          if (isManualActive() && e.cancelable) e.preventDefault()
        }
        previous = points
      },
      { signal, passive: false }
    )
  return {
    configure,
    setGeometry,
    step,
    destroy() {
      listeners.abort()
      stage.style.touchAction = touchAction
    },
  }
}
