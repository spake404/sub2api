import assert from 'node:assert/strict'
import { createRequire } from 'node:module'
import { resolve } from 'node:path'
import { pathToFileURL } from 'node:url'

const base = process.argv[2] || 'http://localhost:3000'
const playwright = process.argv[3] ? resolve(process.argv[3]) : createRequire(import.meta.url).resolve('playwright')
const { chromium } = await import(pathToFileURL(playwright).href)
const browser = await chromium.launch()
const viewports = [
  [2560, 1440], [1920, 1080], [1920, 960], [1536, 864], [1440, 804],
  [1366, 680], [1280, 720], [1024, 768], [1920, 580], [390, 844],
  [3440, 1440], [3840, 2160], [2560, 1080], [2048, 1152], [1600, 900],
  [1366, 780], [1366, 781], [1536, 850], [1536, 851], [1600, 1000], [1600, 1001]
]

try {
  for (const [route, colorScheme, deviceScaleFactor] of [['home', 'dark', 1], ['login', 'light', 1.25]]) {
    const page = await browser.newPage({ colorScheme, deviceScaleFactor })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.goto(new URL(`/${route}`, base).href, { waitUntil: 'domcontentloaded' })
    await page.locator(`.hud-pane-${route}.is-active`).waitFor()
    await page.locator(`.hf-theme-seg button`).nth(colorScheme === 'dark' ? 1 : 0).click()
    await page.locator('.agents .ag').first().waitFor()
    await page.evaluate(() => document.fonts.ready)
    let previous
    for (const [width, height] of viewports) {
      await page.setViewportSize({ width, height })
      await page.waitForFunction(() => {
        const canvas = document.querySelector('.hf-stage-canvas')
        const stage = document.querySelector('.stage').getBoundingClientRect()
        const density = Math.min(window.devicePixelRatio, 1.5)
        return Math.abs(canvas.width - stage.width * density) <= 1 &&
          Math.abs(canvas.height - stage.height * density) <= 1
      })
      const metrics = await page.evaluate(() => {
        const one = selector => document.querySelector(selector)
        const bounds = selector => one(selector).getBoundingClientRect()
        const stage = bounds('.stage')
        const card = bounds('.hf-cabin')
        const panels = bounds('.panels')
        const root = one('.hf-portal-root')
        const clipped = [...document.querySelectorAll('.p, .routes, .hf-p3-code, .agents, .hf-header, .hud-meta-links')]
          .filter(element => element.scrollHeight > element.clientHeight + 2 || element.scrollWidth > element.clientWidth + 2)
          .map(element => element.className)
        return {
          clearance: Math.min(card.top - stage.top, stage.bottom - card.bottom, card.left, innerWidth - card.right),
          cardWidth: card.width,
          cardHeight: card.height,
          stageHeight: stage.height,
          panelHeight: panels.height,
          inputFont: parseFloat(getComputedStyle(one('.hud-input')).fontSize) * Number(getComputedStyle(one('.hf-cabin')).zoom),
          bottom: panels.bottom + root.scrollTop,
          available: root.scrollHeight,
          overflow: root.scrollWidth - root.clientWidth,
          panelCount: document.querySelectorAll('.panels .p').length,
          clipped
        }
      })
      const label = `${route} ${width}x${height}`
      assert.equal(metrics.panelCount, 8, label)
      assert.ok(metrics.clearance >= 6, `${label} card outside stage`)
      assert.ok(metrics.bottom <= metrics.available + 1, `${label} unreachable panels`)
      assert.ok(metrics.overflow <= 1, `${label} horizontal overflow`)
      assert.deepEqual(metrics.clipped, [], label)
      if (width > 1020) {
        const scale = Math.max(0.6, Math.min(1.5, width / 2560, height / 1440))
        assert.ok(Math.abs(metrics.cardWidth - 564 * scale) < 1, `${label} card scale`)
        assert.ok(Math.abs(metrics.panelHeight - 445 * scale) < 3, `${label} panel scale`)
        assert.ok(metrics.inputFont >= 11.99, `${label} input font`)
        if (width / height >= 1.77 && height >= 864) {
          assert.ok(Math.abs(metrics.cardHeight / metrics.stageHeight - 0.653) < 0.04, `${label} card proportion`)
        }
        if (previous?.width === width && previous.height + 1 === height) {
          assert.ok(Math.abs(metrics.cardHeight - previous.cardHeight) <= 3, `${label} card height jump`)
          assert.ok(Math.abs(metrics.stageHeight - previous.stageHeight) <= 3, `${label} stage height jump`)
        }
      }
      previous = { width, height, ...metrics }
      if (width >= 1024 && height >= 720) assert.ok(metrics.bottom <= height + 1, `${label} unnecessary scroll`)
      console.log(`${label} passed`)
    }
    await page.setViewportSize({ width: 1440, height: 804 })
    await page.locator('.v1-tab').nth(route === 'home' ? 1 : 0).click()
    await page.locator(`.hud-pane-${route === 'home' ? 'login' : 'home'}.is-active`).waitFor()
    assert.deepEqual(errors, [])
    await page.close()
  }
} finally {
  await browser.close()
}
