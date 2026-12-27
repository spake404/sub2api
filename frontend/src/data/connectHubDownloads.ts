import { buildApiUrl } from '@/api/url'

export type DownloadTarget = 'codex' | 'claude' | 'antigravity' | 'magpie' | 'ccswitch'
export type DetectedOs = 'win' | 'mac' | 'linux' | 'mobile' | 'other'
export type DetectedArch = '' | 'arm' | 'x64'

export interface DownloadVariant {
  id: string
  labelKey: string
  descKey: string
  patterns: RegExp[]
}

export interface ReleaseAsset {
  name: string
  displayName?: string
  size: number
  browser_download_url: string
}

export interface ReleaseData {
  tag_name: string
  published_at: string
  html_url: string
  assets: ReleaseAsset[]
}

export interface ReleaseState {
  busy?: boolean
  staticOfficial?: boolean
  repo?: string
  portalUrl?: string
  publishedLabelKey?: string
  buttonLabelKey?: string
  extraLinks?: { href: string; labelKey: string }[]
  data?: ReleaseData
  error?: string
}

export const CODEX_STORE_PRODUCT_ID = '9PLM9XGG6VKS'
export const CLAUDE_STORE_PRODUCT_ID = '9P6K58THS811'
export const ANTIGRAVITY_BASE_URL =
  'https://storage.googleapis.com/antigravity-public/antigravity-hub/2.43.1-4643048328658944'

export const GITHUB_RELEASE_REPOS: Record<'codex' | 'magpie' | 'ccswitch', string[]> = {
  codex: ['Wangnov/codex-app-mirror'],
  magpie: ['yetone/magpie-releases', 'yetone/magpie'],
  ccswitch: ['farion1231/cc-switch']
}

export const DOWNLOAD_VARIANTS: Record<DownloadTarget, DownloadVariant[]> = {
  codex: [
    {
      id: 'win',
      labelKey: 'connectHub.variants.win',
      descKey: 'connectHub.variants.winDesc',
      patterns: [/^OpenAI\.Codex_.*_x64.*\.Msix$/i]
    },
    {
      id: 'winarm',
      labelKey: 'connectHub.variants.winarm',
      descKey: 'connectHub.variants.winarmDesc',
      patterns: [/^OpenAI\.Codex_.*_arm64.*\.Msix$/i]
    },
    {
      id: 'macarm',
      labelKey: 'connectHub.variants.macarm',
      descKey: 'connectHub.variants.macarmDesc',
      patterns: [/^Codex-mac-arm64\.dmg$/i, /^Codex-darwin-arm64.*\.zip$/i]
    },
    {
      id: 'mac',
      labelKey: 'connectHub.variants.mac',
      descKey: 'connectHub.variants.macDesc',
      patterns: [/^Codex-mac-x64\.dmg$/i, /^Codex-darwin-x64.*\.zip$/i]
    }
  ],
  claude: [
    {
      id: 'win',
      labelKey: 'connectHub.variants.win',
      descKey: 'connectHub.variants.winDesc',
      patterns: [/^ClaudeSetup-x64\.exe$/i]
    },
    {
      id: 'winarm',
      labelKey: 'connectHub.variants.winarm',
      descKey: 'connectHub.variants.winarmDesc',
      patterns: [/^ClaudeSetup-arm64\.exe$/i]
    },
    {
      id: 'mac',
      labelKey: 'connectHub.variants.macUniversal',
      descKey: 'connectHub.variants.macUniversalDesc',
      patterns: [/^Claude-universal\.dmg$/i]
    }
  ],
  antigravity: [
    {
      id: 'win',
      labelKey: 'connectHub.variants.win',
      descKey: 'connectHub.variants.winDesc',
      patterns: [/^Antigravity-x64\.exe$/i]
    },
    {
      id: 'winarm',
      labelKey: 'connectHub.variants.winarm',
      descKey: 'connectHub.variants.winarmDesc',
      patterns: [/^Antigravity-arm64\.exe$/i]
    },
    {
      id: 'macarm',
      labelKey: 'connectHub.variants.macarm',
      descKey: 'connectHub.variants.macarmDesc',
      patterns: [/^Antigravity-darwin-arm\.dmg$/i]
    },
    {
      id: 'mac',
      labelKey: 'connectHub.variants.mac',
      descKey: 'connectHub.variants.macDesc',
      patterns: [/^Antigravity-darwin-x64\.dmg$/i]
    },
    {
      id: 'linux',
      labelKey: 'connectHub.variants.linuxAppImage',
      descKey: 'connectHub.variants.linuxAppImageDesc',
      patterns: [/^Antigravity-linux-x64\.AppImage$/i]
    },
    {
      id: 'linuxdeb',
      labelKey: 'connectHub.variants.linuxDeb',
      descKey: 'connectHub.variants.linuxDebDesc',
      patterns: [/^Antigravity-linux-x64\.deb$/i]
    },
    {
      id: 'linuxarm',
      labelKey: 'connectHub.variants.linuxArmAppImage',
      descKey: 'connectHub.variants.linuxArmAppImageDesc',
      patterns: [/^Antigravity-linux-arm\.AppImage$/i]
    }
  ],
  magpie: [
    {
      id: 'win',
      labelKey: 'connectHub.variants.win',
      descKey: 'connectHub.variants.magpieWinDesc',
      patterns: [/^magpie-windows-amd64\.exe$/i]
    },
    {
      id: 'winarm',
      labelKey: 'connectHub.variants.winarm',
      descKey: 'connectHub.variants.magpieWinArmDesc',
      patterns: [/^magpie-windows-arm64\.exe$/i]
    },
    {
      id: 'macarm',
      labelKey: 'connectHub.variants.macarmShort',
      descKey: 'connectHub.variants.macarmDesc',
      patterns: [/^magpie-darwin-arm64\.dmg$/i]
    },
    {
      id: 'mac',
      labelKey: 'connectHub.variants.mac',
      descKey: 'connectHub.variants.macDesc',
      patterns: [/^magpie-darwin-amd64\.dmg$/i]
    },
    {
      id: 'linux',
      labelKey: 'connectHub.variants.linux',
      descKey: 'connectHub.variants.linuxDesc',
      patterns: [/^magpie-linux-amd64$/i]
    },
    {
      id: 'linuxarm',
      labelKey: 'connectHub.variants.linuxarm',
      descKey: 'connectHub.variants.linuxarmDesc',
      patterns: [/^magpie-linux-arm64$/i]
    }
  ],
  ccswitch: [
    {
      id: 'win',
      labelKey: 'connectHub.variants.ccsWinMsi',
      descKey: 'connectHub.variants.ccsWinMsiDesc',
      patterns: [/^CC-Switch-.*-Windows\.msi$/i]
    },
    {
      id: 'portable',
      labelKey: 'connectHub.variants.ccsWinZip',
      descKey: 'connectHub.variants.ccsWinZipDesc',
      patterns: [/^CC-Switch-.*-Windows-Portable\.zip$/i]
    },
    {
      id: 'winarm',
      labelKey: 'connectHub.variants.winarm',
      descKey: 'connectHub.variants.ccsWinArmDesc',
      patterns: [/^CC-Switch-.*-Windows-arm64\.msi$/i]
    },
    {
      id: 'mac',
      labelKey: 'connectHub.variants.macUniversal',
      descKey: 'connectHub.variants.macUniversalDesc',
      patterns: [/^CC-Switch-.*-macOS\.dmg$/i]
    },
    {
      id: 'linux',
      labelKey: 'connectHub.variants.linux',
      descKey: 'connectHub.variants.linuxDesc',
      patterns: [/^CC-Switch-.*-Linux-x86_64\.AppImage$/i]
    },
    {
      id: 'linuxarm',
      labelKey: 'connectHub.variants.linuxarm',
      descKey: 'connectHub.variants.linuxarmDesc',
      patterns: [/^CC-Switch-.*-Linux-arm64\.AppImage$/i]
    }
  ]
}

export function createInitialReleases(): Record<DownloadTarget, ReleaseState> {
  return {
    codex: {},
    magpie: {},
    ccswitch: {},
    claude: {
      staticOfficial: true,
      repo: 'claude.com',
      portalUrl: 'https://claude.com/download',
      publishedLabelKey: 'connectHub.releases.claudePublished',
      buttonLabelKey: 'connectHub.releases.downloadClaudeLatest',
      extraLinks: [
        { href: 'https://code.claude.com/docs/en/desktop-linux', labelKey: 'connectHub.releases.claudeLinuxGuide' },
        { href: 'https://claude.com/download', labelKey: 'connectHub.releases.claudeOfficialPage' }
      ],
      data: {
        tag_name: 'v20.3155.1+',
        published_at: '2026-12-27T00:00:00Z',
        html_url: 'https://claude.com/download',
        assets: [
          {
            name: 'ClaudeSetup-x64.exe',
            displayName: 'ClaudeSetup.exe (Windows x64)',
            size: 8228000,
            browser_download_url: 'https://claude.ai/api/desktop/win32/x64/setup/latest/redirect'
          },
          {
            name: 'ClaudeSetup-arm64.exe',
            displayName: 'ClaudeSetup.exe (Windows ARM64)',
            size: 7565472,
            browser_download_url: 'https://claude.ai/api/desktop/win32/arm64/setup/latest/redirect'
          },
          {
            name: 'Claude-universal.dmg',
            displayName: 'Claude.dmg (macOS Universal)',
            size: 436325091,
            browser_download_url: 'https://claude.ai/api/desktop/darwin/universal/dmg/latest/redirect'
          }
        ]
      }
    },
    antigravity: {
      staticOfficial: true,
      repo: 'antigravity.google',
      portalUrl: 'https://antigravity.google/download/',
      publishedLabelKey: 'connectHub.releases.antigravityPublished',
      buttonLabelKey: 'connectHub.releases.downloadSuitable',
      extraLinks: [
        { href: 'https://antigravity.google/download/#antigravity-ide', labelKey: 'connectHub.releases.antigravityIde' },
        { href: 'https://antigravity.google/download/', labelKey: 'connectHub.releases.antigravityAll' }
      ],
      data: {
        tag_name: 'v2.43.1',
        published_at: '2026-12-24T00:00:00Z',
        html_url: 'https://antigravity.google/download/',
        assets: [
          {
            name: 'Antigravity-x64.exe',
            size: 196003072,
            browser_download_url: `${ANTIGRAVITY_BASE_URL}/windows-x64/Antigravity-x64.exe`
          },
          {
            name: 'Antigravity-arm64.exe',
            size: 176921832,
            browser_download_url: `${ANTIGRAVITY_BASE_URL}/windows-arm/Antigravity-arm64.exe`
          },
          {
            name: 'Antigravity-darwin-arm.dmg',
            displayName: 'Antigravity.dmg (Apple Silicon)',
            size: 262079070,
            browser_download_url: `${ANTIGRAVITY_BASE_URL}/darwin-arm/Antigravity.dmg`
          },
          {
            name: 'Antigravity-darwin-x64.dmg',
            displayName: 'Antigravity.dmg (Intel)',
            size: 269891116,
            browser_download_url: `${ANTIGRAVITY_BASE_URL}/darwin-x64/Antigravity.dmg`
          },
          {
            name: 'Antigravity-linux-x64.AppImage',
            displayName: 'Antigravity.AppImage (x64)',
            size: 245853658,
            browser_download_url: `${ANTIGRAVITY_BASE_URL}/linux-x64/Antigravity.AppImage`
          },
          {
            name: 'Antigravity-linux-x64.deb',
            displayName: 'Antigravity.deb (x64)',
            size: 204266044,
            browser_download_url: `${ANTIGRAVITY_BASE_URL}/linux-x64/Antigravity.deb`
          },
          {
            name: 'Antigravity-linux-arm.AppImage',
            displayName: 'Antigravity.AppImage (ARM64)',
            size: 237775473,
            browser_download_url: `${ANTIGRAVITY_BASE_URL}/linux-arm/Antigravity.AppImage`
          }
        ]
      }
    }
  }
}

export function detectClientOs(): DetectedOs {
  if (typeof navigator === 'undefined') return 'win'
  const uaData = (navigator as Navigator & { userAgentData?: { platform?: string } }).userAgentData
  const info = [uaData?.platform, navigator.platform, navigator.userAgent].filter(Boolean).join(' ')
  if (/Android|iPhone|iPad|Mobile/i.test(info)) return 'mobile'
  if (/Windows|Win32/i.test(info)) return 'win'
  if (/Mac/i.test(info)) return 'mac'
  if (/Linux/i.test(info)) return 'linux'
  return 'other'
}

export function detectInitialArch(): DetectedArch {
  if (typeof navigator === 'undefined') return ''
  return /arm64|aarch64/i.test(navigator.userAgent || '') ? 'arm' : ''
}

export async function detectClientArchAsync(os: DetectedOs): Promise<DetectedArch> {
  if (typeof navigator === 'undefined') return ''
  try {
    const uaData = (
      navigator as Navigator & {
        userAgentData?: { getHighEntropyValues?: (hints: string[]) => Promise<{ architecture?: string }> }
      }
    ).userAgentData
    const hints = await uaData?.getHighEntropyValues?.(['architecture', 'bitness'])
    if (hints?.architecture) {
      return hints.architecture.toLowerCase().includes('arm') ? 'arm' : 'x64'
    }
    if (os === 'mac' && typeof document !== 'undefined') {
      const ctx = document.createElement('canvas').getContext('webgl')
      const ext = ctx?.getExtension('WEBGL_debug_renderer_info')
      if (ctx && ext) {
        const renderer = String(ctx.getParameter(ext.UNMASKED_RENDERER_WEBGL) || '')
        if (/Apple M|Apple GPU/i.test(renderer)) return 'arm'
        if (/Intel/i.test(renderer)) return 'x64'
      }
    }
  } catch {
    // Ignore capability probes blocked by privacy settings or jsdom.
  }
  return detectInitialArch()
}

export function resolvePreferredVariant(
  target: DownloadTarget,
  activeOs: DetectedOs,
  activeArch: DetectedArch
): DownloadVariant | undefined {
  const preferredId =
    activeOs === 'mac'
      ? target === 'ccswitch' || target === 'claude'
        ? 'mac'
        : activeArch === 'x64'
          ? 'mac'
          : 'macarm'
      : activeOs + (activeArch === 'arm' ? 'arm' : '')
  return DOWNLOAD_VARIANTS[target].find((v) => v.id === preferredId)
}

export function orderVariants(
  target: DownloadTarget,
  autoId: string | undefined,
  activeOs: DetectedOs
): DownloadVariant[] {
  const sameFamily = (id: string) =>
    activeOs === 'win'
      ? ['win', 'winarm', 'portable'].includes(id)
      : activeOs === 'mac'
        ? ['macarm', 'mac'].includes(id)
        : activeOs === 'linux'
          ? ['linux', 'linuxdeb', 'linuxarm'].includes(id)
          : false
  return DOWNLOAD_VARIANTS[target]
    .map((item, idx) => ({ item, rank: item.id === autoId ? 0 : sameFamily(item.id) ? 1 : 2, idx }))
    .sort((a, b) => a.rank - b.rank || a.idx - b.idx)
    .map((x) => x.item)
}

const magpieDownloads: Record<string, string> = {
  'magpie-windows-amd64.exe': 'windows-amd64',
  'magpie-windows-arm64.exe': 'windows-arm64',
  'magpie-darwin-amd64.dmg': 'mac-intel',
  'magpie-darwin-arm64.dmg': 'mac-arm64',
  'magpie-linux-amd64': 'linux-amd64',
  'magpie-linux-arm64': 'linux-arm64'
}

const ccFiles = [
  'Windows.msi', 'Windows-arm64.msi', 'Windows-Portable.zip', 'Windows-arm64-Portable.zip',
  'macOS.dmg', 'Linux-x86_64.AppImage', 'Linux-arm64.AppImage'
]

export const officialPortals = {
  magpie: 'https://usemagpie.ai/zh/',
  ccswitch: 'https://ccswitch.io/'
}

async function officialRelease(target: keyof typeof officialPortals, signal?: AbortSignal): Promise<ReleaseState | undefined> {
  const magpie = target === 'magpie'
  const controller = new AbortController()
  const abort = () => controller.abort()
  signal?.addEventListener('abort', abort, { once: true })
  const timeout = setTimeout(abort, 6000)
  try {
    const response = await fetch(magpie ? 'https://usemagpie.ai/api/latest' : buildApiUrl('/settings/ccswitch-manifest'), {
      signal: controller.signal,
      credentials: 'omit',
      referrerPolicy: 'no-referrer',
      redirect: 'error'
    })
    if (!response.ok) return
    const { version, published, assets, sizes } = await response.json()
    if (typeof version !== 'string' || !/^\d+\.\d+\.\d+$/.test(version) ||
        typeof published !== 'string' || !Number.isFinite(Date.parse(published))) return
    const tag = `v${version}`
    const files: ReleaseAsset[] = []
    for (const key of magpie ? Object.keys(magpieDownloads) : ccFiles) {
      const name = magpie ? key : `CC-Switch-${tag}-${key}`
      const size = magpie ? assets?.[name]?.size : sizes?.[key]
      if (!Number.isSafeInteger(size) || size <= 0) return
      if (magpie && assets[name].url !== `https://usemagpie.ai/files/${tag}/${name}`) return
      files.push({
        name, size,
        browser_download_url: magpie
          ? `https://usemagpie.ai/download/${magpieDownloads[name]}`
          : `https://dl.ccswitch.io/${tag}/${name}`
      })
    }
    return { data: { tag_name: tag, published_at: published, html_url: officialPortals[target], assets: files } }
  } catch {
    return undefined
  } finally {
    clearTimeout(timeout)
    signal?.removeEventListener('abort', abort)
  }
}

export async function fetchLatestRelease(
  target: 'codex' | 'magpie' | 'ccswitch',
  signal?: AbortSignal
): Promise<ReleaseState> {
  if (typeof fetch !== 'function') {
    return { error: 'fetch_unavailable' }
  }
  if (target !== 'codex') {
    if (signal?.aborted) return {}
    const official = await officialRelease(target, signal)
    if (signal?.aborted) return {}
    if (official) return official
  }
  const failures: string[] = []
  for (const repo of GITHUB_RELEASE_REPOS[target]) {
    const controller = new AbortController()
    const onParentAbort = () => controller.abort()
    signal?.addEventListener('abort', onParentAbort, { once: true })
    const timeout = setTimeout(() => controller.abort(), 10000)
    try {
      const response = await fetch(`https://api.github.com/repos/${repo}/releases/latest`, {
        signal: controller.signal,
        referrerPolicy: 'no-referrer',
        credentials: 'omit',
        cache: 'no-store'
      })
      if (!response.ok) {
        failures.push(String(response.status))
        continue
      }
      const data = (await response.json()) as Partial<ReleaseData>
      const prefix = `https://github.com/${repo}/releases/`
      if (
        !data.tag_name ||
        !data.published_at ||
        !Number.isFinite(Date.parse(data.published_at)) ||
        !data.html_url?.startsWith(prefix) ||
        !Array.isArray(data.assets)
      ) {
        failures.push('invalid')
        continue
      }
      const assets = data.assets.filter(
        (a): a is ReleaseAsset =>
          !!a &&
          typeof a.name === 'string' &&
          Number.isFinite(a.size) &&
          typeof a.browser_download_url === 'string' &&
          a.browser_download_url.startsWith(`${prefix}download/`)
      )
      if (
        target === 'magpie' &&
        !assets.some((a) => DOWNLOAD_VARIANTS.magpie.some((v) => v.patterns.some((p) => p.test(a.name))))
      ) {
        failures.push('no_desktop_asset')
        continue
      }
      return {
        repo,
        data: {
          tag_name: data.tag_name,
          published_at: data.published_at,
          html_url: data.html_url,
          assets
        }
      }
    } catch {
      if (signal?.aborted) return {}
      failures.push('network')
    } finally {
      clearTimeout(timeout)
      signal?.removeEventListener('abort', onParentAbort)
    }
  }
  return { error: failures[0] || 'network' }
}
