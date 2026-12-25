<template>
  <canvas
    v-show="effectiveSnowDensity !== 'off'"
    ref="canvasRef"
    class="winter-snow-canvas pointer-events-none fixed inset-0 z-[45]"
    aria-hidden="true"
  />
</template>

<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { useWinterTheme, type SnowDensity } from '@/composables/useWinterTheme'

interface Flake {
  x: number
  y: number
  r: number
  layer: 0 | 1 | 2 // 0: far bokeh, 1: mid snow pellet, 2: near 6-point hexagonal crystal
  vy: number
  vx: number
  swayAmp: number
  swayFreq: number
  phase: number
  rot: number
  vRot: number
  alpha: number
}

const { effectiveSnowDensity } = useWinterTheme()
const canvasRef = ref<HTMLCanvasElement | null>(null)

let rafId: number | null = null
let width = 0
let height = 0
let dpr = 1
let snowScale = 1
let flakes: Flake[] = []
let lastTime = 0
let isDarkTheme = false
let themeObserver: MutationObserver | null = null

const DENSITY_COUNTS: Record<SnowDensity, number> = {
  off: 0,
  light: 38,
  medium: 82,
  heavy: 158,
}

function detectDarkTheme(): boolean {
  if (typeof document === 'undefined') return false
  return document.documentElement.classList.contains('dark')
}

function createFlake(randomY = true): Flake {
  const roll = Math.random()
  const layer: 0 | 1 | 2 = roll < 0.42 ? 0 : roll < 0.78 ? 1 : 2
  // Scaled +50% (x1.5) across all 3 depth layers per review feedback
  const r =
    layer === 0
      ? 2.25 + Math.random() * 2.1
      : layer === 1
        ? 3.6 + Math.random() * 2.7
        : 7.8 + Math.random() * 5.7
  const speedScale = effectiveSnowDensity.value === 'heavy' ? 1.24 : 1
  return {
    x: Math.random() * Math.max(width, 1200),
    y: randomY ? Math.random() * Math.max(height, 800) : -r * 2 - Math.random() * 60,
    r,
    layer,
    vy: (layer === 0 ? 18 + Math.random() * 15 : layer === 1 ? 28 + Math.random() * 22 : 38 + Math.random() * 26) * speedScale,
    vx: (layer === 0 ? 5 : layer === 1 ? 9 : 14) * (Math.random() * 0.8 + 0.4) * (Math.random() < 0.25 ? -0.5 : 1),
    swayAmp: layer === 0 ? 13 + Math.random() * 12 : layer === 1 ? 20 + Math.random() * 16 : 28 + Math.random() * 22,
    swayFreq: 0.45 + Math.random() * 0.65,
    phase: Math.random() * Math.PI * 2,
    rot: Math.random() * Math.PI * 2,
    vRot: (Math.random() - 0.5) * 0.52,
    alpha: layer === 0 ? 0.52 + Math.random() * 0.22 : layer === 1 ? 0.72 + Math.random() * 0.2 : 0.82 + Math.random() * 0.16,
  }
}

function rebuildFlakes() {
  const target = Math.round(DENSITY_COUNTS[effectiveSnowDensity.value] * snowScale)
  if (target === 0) {
    flakes = []
    clearCanvas()
    return
  }
  if (flakes.length < target) {
    const addCount = target - flakes.length
    const initial = flakes.length === 0
    for (let i = 0; i < addCount; i++) {
      flakes.push(createFlake(initial))
    }
  } else if (flakes.length > target) {
    flakes.length = target
  }
}

function clearCanvas() {
  const canvas = canvasRef.value
  if (!canvas) return
  const ctx = canvas.getContext('2d')
  if (!ctx) return
  ctx.clearRect(0, 0, canvas.width, canvas.height)
}

function resizeCanvas() {
  if (typeof window === 'undefined') return
  const canvas = canvasRef.value
  if (!canvas) return
  width = window.innerWidth
  height = window.innerHeight
  dpr = Math.min(window.devicePixelRatio || 1, 2)
  canvas.width = Math.floor(width * dpr)
  canvas.height = Math.floor(height * dpr)
  canvas.style.width = `${width}px`
  canvas.style.height = `${height}px`
  snowScale = width < 768 ? 0.5 : 1
  rebuildFlakes()
}

function drawHexCrystal(ctx: CanvasRenderingContext2D, r: number) {
  ctx.beginPath()
  for (let i = 0; i < 6; i++) {
    const angle = (i * Math.PI) / 3
    const cos = Math.cos(angle)
    const sin = Math.sin(angle)
    // Main arm
    ctx.moveTo(0, 0)
    ctx.lineTo(cos * r, sin * r)

    // Outer dendritic branch pair
    const b1 = r * 0.6
    const bLen1 = r * 0.33
    const bx1 = cos * b1
    const by1 = sin * b1
    ctx.moveTo(bx1, by1)
    ctx.lineTo(bx1 + Math.cos(angle + Math.PI / 3) * bLen1, by1 + Math.sin(angle + Math.PI / 3) * bLen1)
    ctx.moveTo(bx1, by1)
    ctx.lineTo(bx1 + Math.cos(angle - Math.PI / 3) * bLen1, by1 + Math.sin(angle - Math.PI / 3) * bLen1)

    // Tip micro-fork on larger crystals
    if (r > 10.8) {
      const bt = r * 0.82
      const btLen = r * 0.16
      const btx = cos * bt
      const bty = sin * bt
      ctx.moveTo(btx, bty)
      ctx.lineTo(btx + Math.cos(angle + Math.PI / 3) * btLen, bty + Math.sin(angle + Math.PI / 3) * btLen)
      ctx.moveTo(btx, bty)
      ctx.lineTo(btx + Math.cos(angle - Math.PI / 3) * btLen, bty + Math.sin(angle - Math.PI / 3) * btLen)
    }

    // Inner delicate branch pair (threshold scaled x1.5 from 6.4 -> 9.6)
    if (r > 9.6) {
      const b2 = r * 0.34
      const bLen2 = r * 0.22
      const bx2 = cos * b2
      const by2 = sin * b2
      ctx.moveTo(bx2, by2)
      ctx.lineTo(bx2 + Math.cos(angle + Math.PI / 3) * bLen2, by2 + Math.sin(angle + Math.PI / 3) * bLen2)
      ctx.moveTo(bx2, by2)
      ctx.lineTo(bx2 + Math.cos(angle - Math.PI / 3) * bLen2, by2 + Math.sin(angle - Math.PI / 3) * bLen2)
    }
  }

  // Delicate inner hexagonal crystal ring on medium-large flakes
  if (r > 9.2) {
    const hr = r * 0.22
    for (let i = 0; i < 6; i++) {
      const a = (i * Math.PI) / 3
      const hx = Math.cos(a) * hr
      const hy = Math.sin(a) * hr
      if (i === 0) ctx.moveTo(hx, hy)
      else ctx.lineTo(hx, hy)
    }
    ctx.closePath()
  }

  ctx.stroke()

  // Center crystal facet
  ctx.beginPath()
  ctx.arc(0, 0, r * 0.12, 0, Math.PI * 2)
  ctx.fill()
}

function renderFrame(now: number) {
  if (effectiveSnowDensity.value === 'off') {
    rafId = null
    return
  }
  const canvas = canvasRef.value
  if (!canvas) {
    rafId = requestAnimationFrame(renderFrame)
    return
  }
  const ctx = canvas.getContext('2d')
  if (!ctx) return

  const dt = lastTime ? Math.min((now - lastTime) / 1000, 0.05) : 0.016
  lastTime = now
  const t = now * 0.001

  ctx.setTransform(dpr, 0, 0, dpr, 0, 0)
  ctx.clearRect(0, 0, width, height)

  for (let i = 0; i < flakes.length; i++) {
    const f = flakes[i]
    f.y += f.vy * dt
    f.x += (f.vx + Math.sin(t * f.swayFreq + f.phase) * f.swayAmp * 0.45) * dt
    f.rot += f.vRot * dt

    if (f.y > height + f.r * 2 + 18) {
      f.y = -f.r * 2 - 10
      f.x = Math.random() * width
    }
    if (f.x > width + 36) f.x = -30
    else if (f.x < -36) f.x = width + 30

    ctx.save()
    ctx.translate(f.x, f.y)
    // Keep the original crystal detail thresholds. Canvas shadows ignore transforms.
    if (snowScale !== 1) ctx.scale(snowScale, snowScale)

    if (f.layer === 2) {
      ctx.rotate(f.rot)
      ctx.lineCap = 'round'
      ctx.lineJoin = 'round'
      if (isDarkTheme) {
        // Dark mode: luminous frost-cyan & pearl white crystal (stroke & glow scaled x1.5)
        ctx.shadowColor = 'rgba(156, 214, 255, 0.38)'
        ctx.shadowBlur = 7.5 * snowScale
        ctx.strokeStyle = `rgba(236, 246, 255, ${(f.alpha * 0.88).toFixed(3)})`
        ctx.fillStyle = `rgba(255, 255, 255, ${(f.alpha * 0.94).toFixed(3)})`
        ctx.lineWidth = 1.65
        drawHexCrystal(ctx, f.r)
      } else {
        // Light warm-ivory mode: cool glacier-silver rim + pure white highlight (stroke & shadow scaled x1.5)
        ctx.shadowColor = 'rgba(105, 140, 178, 0.36)'
        ctx.shadowBlur = 5.2 * snowScale
        ctx.strokeStyle = `rgba(136, 170, 204, ${(f.alpha * 0.58).toFixed(3)})`
        ctx.fillStyle = `rgba(136, 170, 204, ${(f.alpha * 0.52).toFixed(3)})`
        ctx.lineWidth = 2.65
        drawHexCrystal(ctx, f.r)

        ctx.shadowBlur = 0
        ctx.strokeStyle = `rgba(255, 255, 255, ${(f.alpha * 0.97).toFixed(3)})`
        ctx.fillStyle = `rgba(255, 255, 255, ${(f.alpha * 0.98).toFixed(3)})`
        ctx.lineWidth = 1.55
        drawHexCrystal(ctx, f.r)
      }
    } else {
      // Soft bokeh / mid snow pellets (radius f.r already scaled x1.5)
      const grad = ctx.createRadialGradient(0, 0, 0, 0, 0, f.r * 1.35)
      if (isDarkTheme) {
        grad.addColorStop(0, `rgba(248, 252, 255, ${(f.alpha * 0.92).toFixed(3)})`)
        grad.addColorStop(0.32, `rgba(235, 246, 255, ${(f.alpha * 0.78).toFixed(3)})`)
        grad.addColorStop(0.62, `rgba(202, 228, 255, ${(f.alpha * 0.45).toFixed(3)})`)
        grad.addColorStop(1, 'rgba(202, 228, 255, 0)')
      } else {
        grad.addColorStop(0, `rgba(255, 255, 255, ${(f.alpha * 0.99).toFixed(3)})`)
        grad.addColorStop(0.36, `rgba(252, 254, 255, ${(f.alpha * 0.92).toFixed(3)})`)
        grad.addColorStop(0.64, `rgba(156, 186, 218, ${(f.alpha * 0.54).toFixed(3)})`)
        grad.addColorStop(1, 'rgba(146, 178, 212, 0)')
      }
      ctx.fillStyle = grad
      ctx.beginPath()
      ctx.arc(0, 0, f.r * 1.35, 0, Math.PI * 2)
      ctx.fill()
    }

    ctx.restore()
  }

  rafId = requestAnimationFrame(renderFrame)
}

function startLoop() {
  if (rafId !== null || effectiveSnowDensity.value === 'off') return
  lastTime = 0
  rafId = requestAnimationFrame(renderFrame)
}

function stopLoop() {
  if (rafId !== null) {
    cancelAnimationFrame(rafId)
    rafId = null
  }
}

watch(effectiveSnowDensity, (next) => {
  resizeCanvas()
  if (next === 'off') {
    stopLoop()
    clearCanvas()
  } else {
    startLoop()
  }
})

onMounted(() => {
  isDarkTheme = detectDarkTheme()
  if (typeof document !== 'undefined') {
    themeObserver = new MutationObserver(() => {
      isDarkTheme = detectDarkTheme()
    })
    themeObserver.observe(document.documentElement, {
      attributes: true,
      attributeFilter: ['class'],
    })
  }
  resizeCanvas()
  window.addEventListener('resize', resizeCanvas, { passive: true })
  startLoop()
})

onBeforeUnmount(() => {
  stopLoop()
  window.removeEventListener('resize', resizeCanvas)
  themeObserver?.disconnect()
})
</script>
