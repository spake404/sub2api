import axios, { type InternalAxiosRequestConfig } from 'axios'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { apiClient } from '../client'
import { openChat } from '../webChat'
import { clearAuthToken, logout } from '../auth'

describe('主站与工作台的本地会话', () => {
  const adapter = apiClient.defaults.adapter
  beforeEach(() => {
    localStorage.clear()
    localStorage.setItem('auth_token', 'site')
    localStorage.setItem('auth_user', '{"id":7}')
    localStorage.setItem('token', 'workspace')
    window.history.replaceState({}, '', '/login')
  })
  afterEach(() => {
    apiClient.defaults.adapter = adapter
    vi.restoreAllMocks()
    vi.unstubAllGlobals()
    localStorage.clear()
    sessionStorage.clear()
    window.history.replaceState({}, '', '/')
  })

  it('无刷新凭证也通知主站退出并清理工作台', async () => {
    const post = vi.spyOn(apiClient, 'post').mockRejectedValue(new Error('offline'))
    await logout()
    expect(post).toHaveBeenCalledWith('/auth/logout', {})
    expect(localStorage.getItem('token')).toBeNull()
    expect(localStorage.getItem('auth_user')).toBeNull()
  })

  it('有刷新凭证时只发送一次退出请求', async () => {
    localStorage.setItem('refresh_token', 'refresh')
    const post = vi.spyOn(apiClient, 'post').mockResolvedValue({})
    await logout()
    expect(post).toHaveBeenCalledTimes(1)
    expect(post).toHaveBeenCalledWith('/auth/logout', { refresh_token: 'refresh' })
    expect(localStorage.getItem('token')).toBeNull()
  })

  it('直接清除认证时移除工作台本地状态', () => {
    localStorage.setItem('chat.workspace', 'old')
    clearAuthToken()
    expect(localStorage.getItem('chat.workspace')).toBeNull()
    expect(localStorage.getItem('token')).toBeNull()
  })

  it('等待设备登出期间主站令牌已清除时不再请求授权', async () => {
    localStorage.setItem('chat.pendingLogout', 'builtin:old')
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ status: 204 }))
    const post = vi.spyOn(apiClient, 'post').mockResolvedValue({})
    const pending = openChat()
    localStorage.removeItem('auth_token')
    await expect(pending).rejects.toThrow()
    expect(post).not.toHaveBeenCalled()
  })

  it('授权请求已发出后换号，迟到的令牌和版本均不落盘', async () => {
    const post = vi.spyOn(apiClient, 'post').mockImplementation(async () => {
      localStorage.setItem('auth_user', '{"id":8}')
      localStorage.setItem('auth_token', 'new')
      localStorage.setItem('token', 'new-chat')
      localStorage.setItem('chat.workspace', 'new-workspace')
      return { data: { owner: 7, token: 'late', revision: 'old' } }
    })
    await expect(openChat()).rejects.toThrow()
    expect(post).toHaveBeenCalledOnce()
    expect(localStorage.getItem('token')).toBe('new-chat')
    expect(localStorage.getItem('chat.workspace')).toBe('new-workspace')
  })

  it('退出请求返回前其他标签页已换号时保留新身份', async () => {
    vi.spyOn(apiClient, 'post').mockResolvedValue({})
    const pending = logout()
    localStorage.setItem('auth_user', '{"id":8}')
    localStorage.setItem('auth_token', 'other')
    localStorage.setItem('token', 'other-chat')
    await pending
    expect(localStorage.getItem('auth_token')).toBe('other')
    expect(localStorage.getItem('token')).toBe('other-chat')
  })

  it.each(['TOKEN_REVOKED', 'USER_INACTIVE', 'USER_NOT_FOUND', 'SESSION_BINDING_MISMATCH'])(
    '主站终态 %s 不刷新也不重试',
    async code => {
      localStorage.setItem('refresh_token', 'refresh')
      const refresh = vi.spyOn(axios, 'post').mockRejectedValue(new Error('unexpected refresh'))
      const handler = vi.fn(async (config: InternalAxiosRequestConfig) => {
        throw { config, response: { status: 401, headers: {}, data: { code } } }
      })
      apiClient.defaults.adapter = handler
      await expect(apiClient.get('/auth/me')).rejects.toMatchObject({ status: 401, code })
      expect(handler).toHaveBeenCalledTimes(1)
      expect(refresh).not.toHaveBeenCalled()
      expect(localStorage.getItem('token')).toBeNull()
    }
  )

  it('旧请求的终态响应不能清除另一标签页的新会话', async () => {
    apiClient.defaults.adapter = async config => {
      localStorage.setItem('auth_token', 'next')
      localStorage.setItem('token', 'next-chat')
      throw { config, response: { status: 401, headers: {}, data: { reason: 'TOKEN_REVOKED' } } }
    }
    await expect(apiClient.get('/auth/me')).rejects.toMatchObject({ code: 'AUTH_SESSION_CHANGED' })
    expect(localStorage.getItem('token')).toBe('next-chat')
  })
})

describe('独立工作台的条件登出', () => {
  afterEach(() => {
    vi.unstubAllGlobals()
    vi.restoreAllMocks()
    localStorage.clear()
  })

  it.each([204, 409, 503])('没有刷新凭证时仍发送设备登出，状态 %s', async status => {
    localStorage.setItem('chat.logoutRef', 'current')
    vi.spyOn(apiClient, 'post').mockResolvedValue({})
    const send = vi.fn().mockResolvedValue({ status })
    vi.stubGlobal('fetch', send)
    await logout()
    expect(send).toHaveBeenCalledWith('/chat/sub2api/sso/logout', expect.objectContaining({
      method: 'POST', headers: { 'X-Chat-Logout-Ref': 'current' }
    }))
    expect(localStorage.getItem('chat.pendingLogout')).toBe(status === 503 ? 'current' : null)
  })
})
