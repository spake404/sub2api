import { apiClient } from './client'

export type QQSkillLoadMode = 'always_lite' | 'on_demand'
export type QQSkillGroupScope = 'all' | 'allowlist' | 'denylist'
export interface QQSkillIgnoredFile { path: string; reason: string }
export interface QQSkillSecurityWarning { path: string; code: string; message: string }
export interface QQSkillFile {
  id?: number
  skill_id?: string
  rel_path: string
  kind: 'reference' | 'data' | 'doc'
  media_type: string
  priority_rank: number
  content?: string
  chunk_count: number
  byte_size: number
  token_estimate: number
  sha256: string
}
export interface QQSkillSummary {
  id: string
  app_id: string
  slug: string
  name: string
  description: string
  source_type: 'github' | 'zip' | 'manual'
  source_url: string
  source_repo: string
  source_ref: string
  source_subdir: string
  source_commit: string
  enabled: boolean
  load_mode: QQSkillLoadMode
  suppress_on_site_qa: boolean
  priority: number
  group_scope: QQSkillGroupScope
  group_ids: string[]
  trigger_keywords: string[]
  max_tokens: number
  lite_digest_custom: boolean
  token_estimate: number
  lite_token_estimate: number
  total_bytes: number
  file_count: number
  ignored_files: QQSkillIgnoredFile[]
  security_warnings: QQSkillSecurityWarning[]
  content_sha256: string
  last_synced_at?: string | null
  created_at: string
  updated_at: string
}
export interface QQSkillDetail extends Omit<QQSkillSummary, 'file_count'> {
  skill_md: string
  lite_digest: string
  files?: QQSkillFile[]
}
export interface QQSkillPreviewCandidate {
  slug: string
  name: string
  description: string
  subdir: string
  recommended_load_mode: QQSkillLoadMode
  trigger_keywords: string[]
  lite_digest: string
  token_estimate: number
  lite_token_estimate: number
  total_bytes: number
  files: QQSkillFile[]
  ignored_files: QQSkillIgnoredFile[]
  security_warnings: QQSkillSecurityWarning[]
  content_sha256: string
  already_installed: boolean
}
export interface QQSkillImportPreview {
  preview_token: string
  source_type: 'github' | 'zip'
  source_url: string
  source_repo?: string
  source_ref?: string
  source_commit?: string
  candidates: QQSkillPreviewCandidate[]
}
export interface QQSkillInstallOptions {
  preview_token: string
  slug?: string
  subdir?: string
  enabled: boolean
  load_mode?: QQSkillLoadMode
  suppress_on_site_qa?: boolean
  priority?: number
  group_scope?: QQSkillGroupScope
  group_ids?: string[]
  trigger_keywords?: string[]
  max_tokens?: number
  lite_digest?: string
}
export interface QQSkillManualCreateRequest {
  slug?: string
  name?: string
  description?: string
  skill_md: string
  enabled: boolean
  load_mode?: QQSkillLoadMode
  suppress_on_site_qa?: boolean
  priority?: number
  group_scope?: QQSkillGroupScope
  group_ids?: string[]
  trigger_keywords?: string[]
  max_tokens?: number
  lite_digest?: string
}
export interface QQSkillUpdateRequest {
  enabled?: boolean
  load_mode?: QQSkillLoadMode
  suppress_on_site_qa?: boolean
  priority?: number
  group_scope?: QQSkillGroupScope
  group_ids?: string[]
  trigger_keywords?: string[]
  max_tokens?: number
  lite_digest?: string
  reset_lite_digest?: boolean
}
export interface QQSkillSyncResult {
  updated: boolean
  previous_commit: string
  current_commit: string
  skill: QQSkillDetail
}

export const qqbotSkillsAPI = {
  listSkills: async () => (await apiClient.get<{ items: QQSkillSummary[] }>('/admin/qqbot/skills')).data,
  getSkill: async (id: string) => (await apiClient.get<QQSkillDetail>(`/admin/qqbot/skills/${encodeURIComponent(id)}`)).data,
  previewGitHubSkill: async (url: string) => (await apiClient.post<QQSkillImportPreview>('/admin/qqbot/skills/import/github/preview', { url }, { timeout: 35000 })).data,
  confirmGitHubSkill: async (opts: QQSkillInstallOptions) => (await apiClient.post<QQSkillDetail>('/admin/qqbot/skills/import/github/confirm', opts)).data,
  previewZipSkill: async (file: File) => {
    const fd = new FormData()
    fd.append('file', file)
    return (await apiClient.post<QQSkillImportPreview>('/admin/qqbot/skills/import/zip/preview', fd, { timeout: 35000 })).data
  },
  confirmZipSkill: async (opts: QQSkillInstallOptions) => (await apiClient.post<QQSkillDetail>('/admin/qqbot/skills/import/zip/confirm', opts)).data,
  createManualSkill: async (req: QQSkillManualCreateRequest) => (await apiClient.post<QQSkillDetail>('/admin/qqbot/skills/manual', req)).data,
  updateSkill: async (id: string, req: QQSkillUpdateRequest) => (await apiClient.patch<QQSkillDetail>(`/admin/qqbot/skills/${encodeURIComponent(id)}`, req)).data,
  syncSkill: async (id: string) => (await apiClient.post<QQSkillSyncResult>(`/admin/qqbot/skills/${encodeURIComponent(id)}/sync`, {}, { timeout: 35000 })).data,
  deleteSkill: async (id: string) => (await apiClient.delete<{ deleted: boolean }>(`/admin/qqbot/skills/${encodeURIComponent(id)}`)).data
}
