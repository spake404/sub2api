import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createPinia } from 'pinia'
import zh from '@/i18n/locales/zh'
import en from '@/i18n/locales/en'
import QQBotSkillsSettings from '../QQBotSkillsSettings.vue'
import type { QQSkillDetail, QQSkillImportPreview, QQSkillSummary } from '@/api/qqbot'

const api = vi.hoisted(() => ({
  listSkills: vi.fn(),
  getSkill: vi.fn(),
  previewGitHubSkill: vi.fn(),
  confirmGitHubSkill: vi.fn(),
  previewZipSkill: vi.fn(),
  confirmZipSkill: vi.fn(),
  createManualSkill: vi.fn(),
  updateSkill: vi.fn(),
  syncSkill: vi.fn(),
  deleteSkill: vi.fn()
}))
vi.mock('@/api/qqbot', () => ({ qqbotAPI: api }))

const wrappers: VueWrapper[] = []

const sampleSkill: QQSkillSummary = {
  id: 'skill_1',
  app_id: 'app-1',
  slug: 'speak-like-naruto-mobile-player',
  name: '火影手游玩家说话风格',
  description: '像火影手游玩家一样说话',
  source_type: 'github',
  source_url: 'https://github.com/bbbbbbc66/speak-like-naruto-mobile-player',
  source_repo: 'bbbbbbc66/speak-like-naruto-mobile-player',
  source_ref: 'main',
  source_subdir: 'skills/speak-like-naruto-mobile-player',
  source_commit: 'a1b2c3d4e5f6',
  enabled: true,
  load_mode: 'always_lite',
  suppress_on_site_qa: true,
  priority: 100,
  group_scope: 'all',
  group_ids: [],
  trigger_keywords: ['火影', '决斗场'],
  max_tokens: 1200,
  lite_digest_custom: false,
  token_estimate: 5100,
  lite_token_estimate: 780,
  total_bytes: 78000,
  file_count: 3,
  ignored_files: [{ path: 'scripts/lint.py', reason: 'script_or_executable_blocked' }],
  security_warnings: [],
  content_sha256: 'abc',
  created_at: '2027-01-03T00:00:00Z',
  updated_at: '2027-01-03T00:00:00Z'
}

const samplePreview: QQSkillImportPreview = {
  preview_token: 'tok-123',
  source_type: 'github',
  source_url: 'https://github.com/bbbbbbc66/speak-like-naruto-mobile-player',
  source_repo: 'bbbbbbc66/speak-like-naruto-mobile-player',
  source_ref: 'main',
  source_commit: 'a1b2c3d4e5f6',
  candidates: [{
    slug: 'speak-like-naruto-mobile-player',
    name: '火影手游玩家说话风格',
    description: '像火影手游玩家一样说话',
    subdir: 'skills/speak-like-naruto-mobile-player',
    recommended_load_mode: 'always_lite',
    trigger_keywords: ['火影'],
    lite_digest: '轻量摘要',
    token_estimate: 5100,
    lite_token_estimate: 780,
    total_bytes: 78000,
    files: [
      { rel_path: 'references/glossary.md', kind: 'reference', media_type: 'text/markdown', priority_rank: 1, chunk_count: 10, byte_size: 30457, token_estimate: 12000, sha256: '1' },
      { rel_path: 'data/glossary.json', kind: 'data', media_type: 'application/json', priority_rank: 2, chunk_count: 6, byte_size: 28733, token_estimate: 11500, sha256: '2' }
    ],
    ignored_files: [{ path: 'scripts/lint.py', reason: 'script_or_executable_blocked' }],
    security_warnings: [],
    content_sha256: 'abc',
    already_installed: false
  }]
}

function mountSkills(locale: 'zh' | 'en' = 'zh') {
  const wrapper = mount(QQBotSkillsSettings, {
    props: { appId: 'app-1', groups: ['g1', 'g2'], names: { g1: '闲聊群', g2: '客服群' } },
    global: {
      plugins: [createPinia(), createI18n({ legacy: false, locale, messages: { zh, en } })]
    }
  })
  wrappers.push(wrapper)
  return wrapper
}

describe('QQBotSkillsSettings', () => {
  beforeEach(() => {
    vi.resetAllMocks()
    api.listSkills.mockResolvedValue({ items: [] })
  })
  afterEach(() => wrappers.splice(0).forEach(w => w.unmount()))

  it.each(['zh', 'en'] as const)('previews GitHub import, shows ignored scripts, and confirms installation in %s', async locale => {
    api.previewGitHubSkill.mockResolvedValue(samplePreview)
    api.confirmGitHubSkill.mockResolvedValue({ ...sampleSkill, skill_md: '# body', lite_digest: 'lite' } as QQSkillDetail)
    api.listSkills.mockResolvedValueOnce({ items: [] }).mockResolvedValueOnce({ items: [sampleSkill] })

    const wrapper = mountSkills(locale)
    await flushPromises()
    expect(wrapper.find('[data-testid="skills-empty"]').exists()).toBe(true)

    await wrapper.get('[data-testid="skills-open-import"]').trigger('click')
    await wrapper.get('[data-testid="skill-github-url"]').setValue('https://github.com/bbbbbbc66/speak-like-naruto-mobile-player')
    await wrapper.get('[data-testid="skill-github-preview-btn"]').trigger('click')
    await flushPromises()

    expect(api.previewGitHubSkill).toHaveBeenCalledWith('https://github.com/bbbbbbc66/speak-like-naruto-mobile-player')
    expect(wrapper.get('[data-testid="skill-preview-ignored"]').text()).toContain('scripts/lint.py')

    await wrapper.get('[data-testid="skill-confirm-install-btn"]').trigger('click')
    await flushPromises()

    expect(api.confirmGitHubSkill).toHaveBeenCalledWith(expect.objectContaining({
      preview_token: 'tok-123',
      slug: 'speak-like-naruto-mobile-player',
      load_mode: 'always_lite',
      suppress_on_site_qa: true
    }))
    expect(wrapper.find('[data-testid="skill-card-speak-like-naruto-mobile-player"]').exists()).toBe(true)
  })

  it('toggles skill enabled state immediately', async () => {
    api.listSkills.mockResolvedValue({ items: [sampleSkill] })
    api.updateSkill.mockResolvedValue({ ...sampleSkill, enabled: false })
    const wrapper = mountSkills('zh')
    await flushPromises()

    await wrapper.get('[data-testid="skill-toggle-speak-like-naruto-mobile-player"]').setValue(false)
    await flushPromises()
    expect(api.updateSkill).toHaveBeenCalledWith('skill_1', { enabled: false })
  })
})
