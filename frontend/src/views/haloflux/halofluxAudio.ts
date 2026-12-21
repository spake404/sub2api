export type AudioSource = 'system' | 'mic'
export type CaptureResult = 'ok' | 'unsupported' | 'missing' | 'cancelled' | 'failed'
export function createHaloAudio(onStop: () => void) {
  let capture:
    | { stream: MediaStream; ctx: AudioContext; node: MediaStreamAudioSourceNode; read: () => void }
    | undefined
  let request = 0,
    activity = 0,
    sensitivity = 1
  const raw = new Float32Array(64),
    bins = new Float32Array(64)
  const tilt = Array.from({ length: 64 }, (_, i) => 1 + 1.55 * Math.pow(i / 63, 1.15))
  const mix = (a: number, b: number, t: number) => a + (b - a) * t
  let peakLow = 0.035,
    peakMid = 0.025,
    peakHigh = 0.02
  const previous = new Float32Array(16)
  let baseline = 0, cooldown = 0, beatPulse = 0
  let peak = 0.05
  function analyser(ctx: AudioContext, node: AudioNode) {
    const fft = ctx.createAnalyser()
    fft.fftSize = 1024
    fft.smoothingTimeConstant = 0.55
    fft.maxDecibels = -10
    node.connect(fft) // Terminal analysis branch. Never monitor a capture.
    const data = new Uint8Array(fft.frequencyBinCount)
    const edges = Array.from({ length: 65 }, (_, i) =>
      Math.min(
        data.length - 1,
        Math.max(1, Math.round((40 * Math.pow(200, i / 64) * fft.fftSize) / ctx.sampleRate))
      )
    )
    return function read() {
      fft.getByteFrequencyData(data)
      for (let i = 0; i < 64; i++) {
        let max = data[edges[i]]
        for (let j = edges[i] + 1; j < edges[i + 1]; j++) max = Math.max(max, data[j])
        raw[i] = (max / 255) ** 2
      }
    }
  }

  function stopCapture() {
    request++
    if (!capture) return
    const { stream, ctx, node } = capture
    capture = undefined
    stream.getTracks().forEach((t) => {
      t.onended = null
      t.stop()
    })
    node.disconnect()
    ctx.close().catch(() => {})
    onStop()
  }

  async function start(mode: AudioSource): Promise<CaptureResult> {
    stopCapture()
    const id = request
    const audio = { echoCancellation: false, noiseSuppression: false, autoGainControl: false }
    let owned = false
    let stream: MediaStream | undefined, ctx: AudioContext | undefined
    try {
      const devices = navigator.mediaDevices
      const AC =
        window.AudioContext ||
        (window as Window & { webkitAudioContext?: typeof AudioContext }).webkitAudioContext
      if (!AC || !devices || !(mode === 'mic' ? devices.getUserMedia : devices.getDisplayMedia))
        return 'unsupported'
      const display = {
        audio,
        video: true,
        systemAudio: 'include',
        surfaceSwitching: 'include',
        selfBrowserSurface: 'exclude',
      }
      stream = await (mode === 'mic'
        ? devices.getUserMedia({ audio })
        : devices.getDisplayMedia(display))
      if (id !== request) return 'cancelled'
      if (!stream.getAudioTracks().length) return 'missing'
      stream.getVideoTracks().forEach((track) => {
        track.enabled = false
      })
      ctx = new AC()
      const node = ctx.createMediaStreamSource(stream)
      capture = { stream, ctx, node, read: analyser(ctx, node) }
      owned = true
      stream.getTracks().forEach((track) => {
        track.onended = () => {
          if (id === request) stopCapture()
        }
      })
      await ctx.resume()
      return id === request ? 'ok' : 'cancelled'
    } catch (error) {
      if (id === request && capture) stopCapture()
      return error instanceof Error && ['NotAllowedError', 'AbortError'].includes(error.name)
        ? 'cancelled'
        : 'failed'
    } finally {
      if (stream && !owned) {
        stream.getTracks().forEach((track) => track.stop())
        if (ctx && ctx.state !== 'closed') void ctx.close().catch(() => {})
      }
    }
  }
  window.addEventListener('pagehide', stopCapture)
  function update(dt: number) {
    if (!capture && !activity) return
    if (capture) capture.read()
    else raw.fill(0)
    const decay = Math.exp(-dt / 3.5)
    let lowMax = 0,
      midMax = 0,
      highMax = 0
    for (let i = 0; i < 16; i++) lowMax = Math.max(lowMax, raw[i])
    for (let i = 16; i < 42; i++) midMax = Math.max(midMax, raw[i])
    for (let i = 42; i < 64; i++) highMax = Math.max(highMax, raw[i])
    const loudest = Math.max(lowMax, midMax, highMax)
    peak = Math.max(0.035, loudest, peak * decay)
    peakLow = Math.max(0.035, lowMax, peakLow * decay)
    peakMid = Math.max(0.025, midMax, peakMid * decay)
    peakHigh = Math.max(0.02, highMax, peakHigh * decay)
    activity =
      loudest > 0.015 ? 1 - (1 - activity) * Math.exp(-dt / 0.12) : Math.max(0, activity - dt / 2)
    let flux = 0
    const attack = 1 - Math.exp(-dt / 0.038),
      release = 1 - Math.exp(-dt / 0.19)
    for (let i = 0; i < 64; i++) {
      // Interpolate regional peaks between their centers to avoid gain steps.
      const regional =
        i < 29
          ? mix(peakLow, peakMid, Math.max(0, i - 8) / 21)
          : mix(peakMid, peakHigh, Math.min(24, i - 29) / 24)
      const refPeak = 0.42 * peak + 0.58 * regional
      const gain = tilt[i] * ((1.45 * sensitivity) / refPeak)

      const value = Math.tanh(Math.max(0, raw[i] - 0.01) * gain)
      if (i < 16) {
        flux += Math.max(0, value - previous[i]) ** 2
        previous[i] = value
      }
      bins[i] += (value - bins[i]) * (value > bins[i] ? attack : release)
    }
    // Same low-frequency onset detector as the balanced browser profile.
    flux = Math.sqrt(flux / 16)
    cooldown -= dt
    beatPulse *= Math.exp(-dt / 0.18)
    if (activity > 0 && cooldown <= 0 && flux > baseline * 2.2 + 0.048) {
      beatPulse = Math.min(1, 0.24 + (flux - baseline) * 2.4)
      cooldown = 0.14
    }
    baseline += (flux - baseline) * (1 - Math.exp(-dt / 0.45))
  }
  function sampleRim(u: number) {
    const pos = Math.min(1, Math.max(0, u)) * 63,
      i = Math.floor(pos)
    return mix(bins[i], bins[Math.min(i + 1, 63)], pos - i)
  }
  return {
    start,
    stopCapture,
    update,
    sampleRim,
    get beatPulse() { return beatPulse },
    get activity() {
      return activity
    },
    setSensitivity(value: number) {
      sensitivity = Math.min(2.5, Math.max(0.2, value))
    },
    destroy() {
      window.removeEventListener('pagehide', stopCapture)
      stopCapture()
    },
  }
}
