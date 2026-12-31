import { getStoredUserID } from './tokenRefresh'

const terminal = new Set(['TOKEN_REVOKED', 'USER_INACTIVE', 'USER_NOT_FOUND', 'SESSION_BINDING_MISMATCH'])

export function sessionEnded(data: { code?: unknown; reason?: unknown }) {
  return [data.code, data.reason].some(value =>
    typeof value === 'string' && terminal.has(value.trim().toUpperCase())
  )
}

export function removeLoginState() {
  for (const key of ['auth_token', 'refresh_token', 'auth_user', 'token_expires_at', 'token', 'chat.workspace']) {
    localStorage.removeItem(key)
  }
}

// Timers can be suspended in a background tab. Read the committed browser state
// again on resume, without adopting another account's session in this store.
export function watchSessionResume(onResume: () => void) {
  const visible = () => {
    if (document.visibilityState === 'visible') onResume()
  }
  document.addEventListener('visibilitychange', visible)
  window.addEventListener('pageshow', onResume)
  window.addEventListener('online', onResume)
  return () => {
    document.removeEventListener('visibilitychange', visible)
    window.removeEventListener('pageshow', onResume)
    window.removeEventListener('online', onResume)
  }
}

export function storedLoginFor(userID?: number) {
  if (!userID || getStoredUserID() !== userID) return
  const access = localStorage.getItem('auth_token')
  const refresh = localStorage.getItem('refresh_token')
  const expiry = localStorage.getItem('token_expires_at')
  if (!access || !refresh || !expiry || !Number.isFinite(Number(expiry))) return
  return { access, refresh, expiresAt: Number(expiry) }
}

// This branch uses the independent chat bridge. A main-site logout must also
// clear the device cookie, even if there is no refresh credential to revoke.
export async function logoutChatDevice(): Promise<void> {
  const ref = localStorage.getItem('chat.logoutRef')
  if (!ref) return
  localStorage.setItem('chat.pendingLogout', ref)
  try {
    const response = await fetch('/chat/sub2api/sso/logout', {
      method: 'POST',
      credentials: 'same-origin',
      redirect: 'error',
      signal: AbortSignal.timeout(6000),
      headers: { 'X-Chat-Logout-Ref': ref }
    })
    if (response.status !== 204 && response.status !== 409) return
    for (const key of ['chat.pendingLogout', 'chat.logoutRef']) {
      if (localStorage.getItem(key) === ref) localStorage.removeItem(key)
    }
  } catch {
    // The workspace loader retries only this conditional logout when online.
  }
}
