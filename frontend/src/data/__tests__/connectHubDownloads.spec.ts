import { afterEach, expect, it, vi } from 'vitest'
import { fetchLatestRelease } from '../connectHubDownloads'

afterEach(() => {
  vi.unstubAllGlobals()
  vi.useRealTimers()
})

const published = '2026-01-01T00:00:00Z'
const json = (data: unknown) => ({ ok: true, json: async () => data })

it('uses the same-origin manifest and builds only official CC Switch URLs', async () => {
  const sizes = Object.fromEntries([
    'Windows.msi', 'Windows-arm64.msi', 'Windows-Portable.zip', 'Windows-arm64-Portable.zip',
    'macOS.dmg', 'Linux-x86_64.AppImage', 'Linux-arm64.AppImage', '../other'
  ].map(name => [name, 42]))
  const fetch = vi.fn().mockResolvedValue(json({ version: '9.8.7', published, sizes }))
  vi.stubGlobal('fetch', fetch)
  const { data } = await fetchLatestRelease('ccswitch')
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(fetch).toHaveBeenCalledWith('/api/v1/settings/ccswitch-manifest',
    expect.objectContaining({ credentials: 'omit', referrerPolicy: 'no-referrer', redirect: 'error' }))
  expect(data?.assets).toHaveLength(7)
  expect(data?.assets.every(a => a.browser_download_url === 'https://dl.ccswitch.io/v9.8.7/' + a.name)).toBe(true)
})

it('uses Magpie desktop entry points and rejects unexpected file hosts', async () => {
  const assets = Object.fromEntries([
    'windows-amd64.exe', 'windows-arm64.exe', 'darwin-amd64.dmg', 'darwin-arm64.dmg', 'linux-amd64', 'linux-arm64'
  ].map(file => ['magpie-' + file, { size: 42, url: 'https://usemagpie.ai/files/v9.8.7/magpie-' + file }]))
  const fetch = vi.fn().mockResolvedValue(json({ version: '9.8.7', published, assets }))
  vi.stubGlobal('fetch', fetch)
  const { data } = await fetchLatestRelease('magpie')
  expect(fetch).toHaveBeenCalledTimes(1)
  expect(data?.assets.map(a => a.browser_download_url)).toEqual(
    ['windows-amd64', 'windows-arm64', 'mac-intel', 'mac-arm64', 'linux-amd64', 'linux-arm64']
      .map(id => 'https://usemagpie.ai/download/' + id))
  assets['magpie-windows-amd64.exe'].url = 'https://usemagpie.ai.invalid/other'
  expect((await fetchLatestRelease('magpie')).error).toBeTruthy()
  expect(fetch.mock.calls[2][0]).toContain('api.github.com/repos/yetone/magpie-releases/')
})

it('falls back after a timeout but never after unmount', async () => {
  vi.useFakeTimers()
  const repo = 'farion1231/cc-switch'
  const fetch = vi.fn().mockImplementation((_url, { signal }) =>
    new Promise((_, reject) => signal.addEventListener('abort', () => reject(new Error('abort')))))
  vi.stubGlobal('fetch', fetch)
  const controller = new AbortController()
  const cancelled = fetchLatestRelease('ccswitch', controller.signal)
  controller.abort()
  expect(await cancelled).toEqual({})
  expect(fetch).toHaveBeenCalledTimes(1)
  const timedOut = fetchLatestRelease('ccswitch')
  fetch.mockResolvedValueOnce(json({
    tag_name: 'v1', published_at: published, html_url: `https://github.com/${repo}/releases/tag/v1`, assets: []
  }))
  await vi.advanceTimersByTimeAsync(6001)
  expect((await timedOut).repo).toBe(repo)
  expect(fetch.mock.calls[2][0]).toBe(`https://api.github.com/repos/${repo}/releases/latest`)
})
