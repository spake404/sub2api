import type { ApiKey } from '@/types'

export type ConnectClient = 'codex' | 'claude' | 'antigravity'
export type ConnectImportMethod = 'magpie' | 'ccswitch'

export const CONNECT_CLIENTS: ConnectClient[] = ['codex', 'claude', 'antigravity']

export function isConnectKeyUsable(key: ApiKey, now = Date.now()): boolean {
  return key.status === 'active' && !!key.key?.trim() && !!key.group &&
    key.group.status === 'active' &&
    (!key.expires_at || Date.parse(key.expires_at) > now) &&
    (!key.quota || key.quota_used < key.quota)
}

export function supportsConnectClient(key: ApiKey, client: ConnectClient): boolean {
  const platform = key.group?.platform
  if (!platform || platform === 'typesafe') return false
  if (client === 'antigravity') return platform === 'gemini' || platform === 'antigravity'
  if (client === 'claude' && platform === 'openai') return !!key.group?.allow_messages_dispatch
  if (client === 'claude' && platform === 'gemini') return false
  return true
}

export function resolveManualInitialClient(
  key: ApiKey,
  selectedClient: ConnectClient
): 'claude' | 'codex' | 'gemini' {
  const platform = key.group?.platform
  if (platform === 'openai') return 'codex'
  if (platform === 'gemini') return 'gemini'
  if (platform === 'antigravity') return selectedClient === 'antigravity' ? 'gemini' : 'claude'
  if (platform === 'anthropic') return 'claude'
  return selectedClient === 'antigravity' ? 'gemini' : selectedClient
}
