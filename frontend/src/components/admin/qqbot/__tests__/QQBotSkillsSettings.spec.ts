import { mount, flushPromises, type VueWrapper } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { createI18n } from 'vue-i18n'
import { createPinia } from 'pinia'
import zh from '@/i18n/locales/zh'
import en from '@/i18n/locales/en'
import QQBotSkillsSettings from '../QQBotSkillsSettings.vue'
import NewFeatureBadge from '@/components/common/NewFeatureBadge.vue'
import { NEW_FEATURE_NOTICES } from '@/constants/newFeatureNotices'
import { useNewFeatureNoticeStore } from '@/stores/newFeatureNotices'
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
  slug: 'example-chat-style',
  name: '示例群聊表达风格',
  description: '简洁轻快的群聊表达风格',
  source_type: 'github',
  source_url: 'https://github.com/example-org/example-agent-skill',
  source_repo: 'example-org/example-agent-skill',
  source_ref: 'main',
  source_subdir: 'skills/example-chat-style',
  source_commit: 'a1b2c3d4e5f6',
  enabled: true,
  load_mode: 'always_lite',
  suppress_on_site_qa: true,
  priority: 100,
  group_scope: 'all',
  group_ids: [],
  trigger_keywords: ['写作', '总结'],
  max_tokens: 1600,
  lite_digest_custom: false,
  token_estimate: 5100,
  lite_token_estimate: 740,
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
  source_url: 'https://github.com/example-org/example-agent-skill',
  source_repo: 'example-org/example-agent-skill',
  source_ref: 'main',
  source_commit: 'a1b2c3d4e5f6',
  candidates: [{
    slug: 'example-chat-style',
    name: '示例群聊表达风格',
    description: '简洁轻快的群聊表达风格',
    subdir: 'skills/example-chat-style',
    recommended_load_mode: 'always_lite',
    trigger_keywords: ['写作'],
    lite_digest: '轻量摘要',
    token_estimate: 5100,
    lite_token_estimate: 740,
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
    props: { appId: 'app-1', groups: ['g1', 'g2'], names: { g1: '闲聊群', g2: '通知群' } },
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
    window.localStorage.clear()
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
    await wrapper.get('[data-testid="skill-github-url"]').setValue('https://github.com/example-org/example-agent-skill')
    await wrapper.get('[data-testid="skill-github-preview-btn"]').trigger('click')
    await flushPromises()

    expect(api.previewGitHubSkill).toHaveBeenCalledWith('https://github.com/example-org/example-agent-skill')
    expect(wrapper.get('[data-testid="skill-preview-ignored"]').text()).toContain('scripts/lint.py')

    await wrapper.get('[data-testid="skill-confirm-install-btn"]').trigger('click')
    await flushPromises()

    expect(api.confirmGitHubSkill).toHaveBeenCalledWith(expect.objectContaining({
      preview_token: 'tok-123',
      slug: 'example-chat-style',
      load_mode: 'always_lite',
      suppress_on_site_qa: true
    }))
    expect(wrapper.find('[data-testid="skill-card-example-chat-style"]').exists()).toBe(true)
  })

  it('toggles skill enabled state immediately and reverts checkbox on error', async () => {
    api.listSkills
      .mockResolvedValueOnce({ items: [sampleSkill] })
      .mockResolvedValueOnce({ items: [{ ...sampleSkill, enabled: false }] })
    api.updateSkill.mockResolvedValueOnce({ ...sampleSkill, enabled: false })
    const wrapper = mountSkills('zh')
    await flushPromises()

    await wrapper.get('[data-testid="skill-toggle-example-chat-style"]').setValue(false)
    await flushPromises()
    expect(api.updateSkill).toHaveBeenCalledWith('skill_1', { enabled: false })

    api.updateSkill.mockRejectedValueOnce(new Error('limit reached'))
    const input = wrapper.get('[data-testid="skill-toggle-example-chat-style"]')
    expect((input.element as HTMLInputElement).checked).toBe(false)
    await input.setValue(true)
    await flushPromises()
    expect(api.updateSkill).toHaveBeenLastCalledWith('skill_1', { enabled: true })
    expect((input.element as HTMLInputElement).checked).toBe(false)
  })

  it('NewFeatureBadge A->B->C regression for qqbotAgentSkills syncs across entries and persists', async () => {
    const adminId = 42
    const pinia = createPinia()
    const i18n = createI18n({ legacy: false, locale: 'zh', messages: { zh, en } })
    const store = useNewFeatureNoticeStore(pinia)
    // A dismissed before upgrading to B (qqbotAgentSkills): B stays visible.
    store.dismiss(adminId, NEW_FEATURE_NOTICES.qqbotWebSearch)
    expect(store.isDismissed(adminId, NEW_FEATURE_NOTICES.qqbotWebSearch)).toBe(true)
    expect(store.isDismissed(adminId, NEW_FEATURE_NOTICES.qqbotAgentSkills)).toBe(false)

    // Two entries sharing B (sidebar + tab/panel) sync dismissal when either is clicked.
    const entry1 = mount(NewFeatureBadge, { props: { noticeId: NEW_FEATURE_NOTICES.qqbotAgentSkills, userId: adminId }, global: { plugins: [pinia, i18n] } })
    const entry2 = mount(NewFeatureBadge, { props: { noticeId: NEW_FEATURE_NOTICES.qqbotAgentSkills, userId: adminId }, global: { plugins: [pinia, i18n] } })
    wrappers.push(entry1, entry2)
    expect(entry1.find('button').exists()).toBe(true)
    expect(entry2.find('button').exists()).toBe(true)

    await entry1.get('button').trigger('click')
    await flushPromises()
    expect(entry1.find('button').exists()).toBe(false)
    expect(entry2.find('button').exists()).toBe(false)

    // Remounting with a fresh Pinia store (simulating refresh/re-login with persisted localStorage) keeps B dismissed.
    const freshPinia = createPinia()
    const remounted = mount(NewFeatureBadge, { props: { noticeId: NEW_FEATURE_NOTICES.qqbotAgentSkills, userId: adminId }, global: { plugins: [freshPinia, i18n] } })
    wrappers.push(remounted)
    expect(remounted.find('button').exists()).toBe(false)

    // Subsequent feature C displays normally without reviving A or B.
    const futureC = mount(NewFeatureBadge, { props: { noticeId: 'future-feature-c-v1', userId: adminId }, global: { plugins: [freshPinia, i18n] } })
    wrappers.push(futureC)
    expect(futureC.find('button').exists()).toBe(true)
    const freshStore = useNewFeatureNoticeStore(freshPinia)
    expect(freshStore.isDismissed(adminId, NEW_FEATURE_NOTICES.qqbotWebSearch)).toBe(true)
    expect(freshStore.isDismissed(adminId, NEW_FEATURE_NOTICES.qqbotAgentSkills)).toBe(true)
  })
})
