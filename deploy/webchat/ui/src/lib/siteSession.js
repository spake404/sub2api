import { refreshAuthTokens } from './siteRefresh.js'

const read = (key) => localStorage.getItem(key)
const owner = () => {
  try {
    const id = Number(JSON.parse(read('auth_user'))?.id)
    return Number.isSafeInteger(id) && id > 0 ? id : 0
  } catch {
    return 0
  }
}
export const failure = (status) =>
  Object.assign(
    new Error(
      {
        401: '主站登录已失效，请重新登录后返回本会话。',
        403: '当前账号或分组无此权限，请核对授权。',
        409: '登录身份已变化，请返回主站重新进入聊天。',
        412: '分组未确认，请重新选择后再发送。',
        429: '操作频繁，请稍后重试。',
      }[status] || '网络或授权服务暂不可用，请稍后重试。',
    ),
    { status },
  )
const same = (a, b) =>
  !!a && !!b && a.trim().toLowerCase() === b.trim().toLowerCase()
// Lock release and cross-process localStorage propagation are separate browser events.
// A contending tab briefly waits for the previous writer before taking its own snapshot.
async function coordinate(name, changed, work) {
  if (!globalThis.navigator?.locks) {
    if (typeof localStorage.removeItem !== 'function') return work()
    const key = 'lease:' + name,
      nonce = crypto.randomUUID(),
      end = Date.now() + 45000
    const pause = () =>
      new Promise((r) => setTimeout(r, 40 + Math.random() * 30))
    const current = () => {
      try {
        return JSON.parse(read(key))
      } catch {
        return null
      }
    }
    while (Date.now() < end) {
      if (current()?.until > Date.now()) {
        await pause()
        continue
      }
      const marker = JSON.stringify({ nonce, until: Date.now() + 40000 })
      localStorage.setItem(key, marker)
      await pause()
      if (read(key) !== marker) continue
      try {
        return await work()
      } finally {
        if (read(key) === marker) localStorage.removeItem(key)
      }
    }
    throw failure(503)
  }
  const result = await navigator.locks.request(
    name,
    { ifAvailable: true },
    async (lock) => {
      if (!lock) return null
      await work()
      return true
    },
  )
  if (result) return
  await navigator.locks.request(name, async () => {
    for (let i = 0; i < 12 && !changed(); i++)
      await new Promise((resolve) => setTimeout(resolve, 20))
    await work()
  })
}
export function siteExpiry() {
  const stored = Number(read('token_expires_at'))
  if (stored > 0) return stored
  try {
    const payload = read('auth_token')
      .split('.')[1]
      .replace(/-/g, '+')
      .replace(/_/g, '/')
    return Number(JSON.parse(atob(payload)).exp) * 1000 || 0
  } catch {
    return 0
  }
}
const changed = Symbol('rotation')
export function sessionManager(
  send,
  refresh = refreshAuthTokens,
  now = Date.now,
) {
  let bound = owner(),
    stopped = false,
    pending,
    forced = false,
    queued,
    synced,
    web,
    webUntil = 0,
    lastRead = 0
  function check() {
    if (
      stopped ||
      (bound && owner() !== bound) ||
      (!read('auth_token') && !read('refresh_token'))
    ) {
      stopped = true
      throw failure(owner() && bound && owner() !== bound ? 409 : 401)
    }
  }
  async function call(url, init = {}) {
    check()
    let r
    try {
      r = await send(url, {
        credentials: 'same-origin',
        cache: 'no-store',
        redirect: 'error',
        signal: AbortSignal.timeout(20000),
        ...init,
      })
    } catch {
      throw failure(503)
    }
    check()
    if (!r.ok) {
      if (r.status===401 && (url==='/api/v1/auth/me'||url==='/chat/sub2api/sso/exchange')) {
        const body = await r.json().catch(() => null)
        const reasons = [body?.code, body?.reason].map((v) =>
          String(v || '')
            .trim()
            .toUpperCase(),
        )
        if (
          reasons.some((reason) =>
            [
              'TOKEN_REVOKED',
              'USER_INACTIVE',
              'USER_NOT_FOUND',
              'SESSION_BINDING_MISMATCH',
            ].includes(reason),
          )
        ) {
          stopped = true
          throw failure(401)
        }
      }
      throw failure(r.status)
    }
    if (r.status === 204) return {}
    try {
      return await r.json()
    } catch {
      throw failure(503)
    }
  }
  async function rotate(old) {
    check()
    if (!read('refresh_token')) throw failure(401)
    try {
      const adopted = () =>
        read('auth_token') &&
        read('auth_token') !== old &&
        Number(read('token_expires_at')) > now() + 120000
      await coordinate('sub2api-chat-rotation', adopted, async () => {
        check()
        if (!adopted()) await refresh({ failedAccessToken: old })
      })
    } catch (e) {
      check()
      throw failure(e.response?.status || 503)
    }
    check()
  }
  const bearer = (t) => ({ Authorization: 'Bearer ' + t })
  async function sync(entry, force) {
    check()
    let t = read('auth_token'),
      rotated = false
    const exp = siteExpiry()
    if (!t || (read('refresh_token') && exp > 0 && exp <= now() + 120000)) {
      await rotate(t)
      rotated = true
      t = read('auth_token')
    }
    for (;;) {
      check()
      if (!t || t !== read('auth_token')) throw changed
      let siteStage = true
      try {
        const me = (await call('/api/v1/auth/me', { headers: bearer(t) })).data
        if (
          !me?.email ||
          !Number.isSafeInteger(Number(me.id)) ||
          Number(me.id) < 1
        )
          throw failure(403)
        if (!bound) {
          if (t !== read('auth_token')) throw changed
          if (owner() && owner() !== Number(me.id)) throw failure(409)
          if (!owner()) localStorage.setItem('auth_user', JSON.stringify(me))
          bound = Number(me.id)
        }
        if (Number(me.id) !== bound) throw failure(409)
        if (t !== read('auth_token')) throw changed
        if (force || synced !== t) {
          const exchange=await call('/chat/sub2api/sso/exchange',{method:'POST',headers:bearer(t)})
          if(exchange?.logout_ref && read('auth_token')===t) localStorage.setItem('chat.logoutRef',exchange.logout_ref)
          if (t !== read('auth_token')) throw changed
          synced = t
        }
        siteStage = false
        if (entry) return
        const bindWeb = async () => {
          check()
          let previous = read('token')
          if (
            !web ||
            web.token !== previous ||
            webUntil <= now() + 120000 ||
            force
          ) {
            let u
            if (previous)
              try {
                u = await call('/chat/api/v1/auths/', {
                  headers: bearer(previous),
                })
              } catch (e) {
                if (e.status !== 401) throw e
              }
            if (u && !same(me.email, u.email)) {
              if (web) throw failure(409)
              check()
              if (previous !== read('token') || t !== read('auth_token'))
                throw changed
              localStorage.removeItem?.('token')
              previous = read('token')
              u = null
            }
            if (!u || (u.expires_at && u.expires_at * 1000 <= now() + 120000)) {
              u = await call('/chat/api/v1/auths/signin', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({ email: '', password: '' }),
              })
              if (!u.token || u.challenge_token || u.next_step)
                throw failure(401)
            }
            check()
            if (t !== read('auth_token') || previous !== read('token'))
              throw changed
            if (!same(me.email, u.email) || (web && web.id !== u.id) || !u.id)
              throw failure(409)
            webUntil = u.expires_at ? u.expires_at * 1000 : Infinity
            if (webUntil <= now()) throw failure(401)
            web = { ...u, token: u.token || previous }
            if (web.token !== previous) localStorage.setItem('token', web.token)
          }
        }
        if (!web || webUntil <= now() + 120000 || force) {
          const prior = read('token')
          await coordinate(
            'sub2api-chat-web-renew',
            () => read('token') !== prior,
            bindWeb,
          )
        } else await bindWeb()
        if (!same(me.email, web.email)) throw failure(409)
        check()
        if (t !== read('auth_token')) throw changed
        lastRead = now()
        return web
      } catch (e) {
        if (stopped || e.status !== 401 || rotated || !siteStage) throw e
        await rotate(t)
        rotated = true
        t = read('auth_token')
      }
    }
  }
  function ready(force = false, entry = false, readOnly = false) {
    if(read('chat.pendingLogout'))return flushLogout(send).then(()=>ready(force,entry,readOnly))

    try {
      check()
    } catch (e) {
      return Promise.reject(e)
    }
    if (pending) {
      if (!force || forced) return pending
      if (!queued)
        queued = pending
          .then(() => ready(true, entry))
          .finally(() => {
            queued = null
          })
      return queued
    }
    if (
      readOnly &&
      !force &&
      web &&
      web.token === read('token') &&
      synced === read('auth_token') &&
      now() - lastRead < 15000 &&
      webUntil > now() + 120000
    )
      return Promise.resolve(web)
    forced = force
    pending = (async () => {
      for (let i = 0; i < 4; i++) {
        try {
          return await sync(entry, force || i > 0)
        } catch (e) {
          if (e !== changed) throw e
          check()
        }
      }
      throw failure(503)
    })().finally(() => {
      forced = false
      pending = null
    })
    return pending
  }
  async function groups(model, group) {
    await ready(false,false,!model)
    const req = (path, init) =>
      call('/chat/sub2api/' + path, {
        headers: {
          ...bearer(read('auth_token')),
          'Content-Type': 'application/json',
        },
        ...init,
      })
    if (model)
      await req('model-group', {
        method: 'POST',
        body: JSON.stringify({ model, group_id: group }),
      })
    const result = await req('model-groups')
    if (model && Number(result.selected_groups?.[model]) !== group)
      throw failure(412)
    return result
  }
  return {
    ready,
    groups,
    check,
    stop() {
      stopped = true
      web = null
      synced = null
    },
    get owner() {
      return bound
    },
  }
}

// One manager for the whole Chat document. The real fetch is captured before the UI wrapper.
export const site =
  typeof window === 'undefined'
    ? null
    : sessionManager(window.fetch.bind(window))
export async function guarded(send, input, init, manager = site) {
  const req = input instanceof Request ? input : null
  const url = new URL(req?.url || input, location.origin)
  if (
    url.origin !== location.origin ||
    !/^\/chat\/(api|openai|ollama)\//.test(url.pathname) ||
    /\/auths\/(signin|signout)\/?$/.test(url.pathname)
  )
    return send(input, init)
  const headers = new Headers(init?.headers || req?.headers)

  const method = (init?.method || req?.method || 'GET').toUpperCase()
  const auth = headers.get('authorization')
  manager.check()
  const u = await manager.ready(
    false,
    false,
    method === 'GET' || method === 'HEAD',
  )
  manager.check()
  if (auth) headers.set('Authorization', 'Bearer ' + u.token)
  // Never repeat a submitted request, including on an ambiguous transport failure.
  return send(input, { ...init, headers })
}

// This method only repeats the dedicated read-only probe. Never pass a generation URL to it.
export async function prepareEdit(
  manager = site,
  send = window.fetch.bind(window),
) {
  for (let attempt = 0; attempt < 2; attempt++) {
    const u = await manager.ready(attempt === 1)
    const result = await send('/chat/api/v1/images/chat-edit/preflight', {
      headers: { Authorization: 'Bearer ' + u.token },
      credentials: 'same-origin',
      redirect: 'error',
      method: 'POST',
      signal: AbortSignal.timeout(25000),
    })
    if (result.ok && (await result.json()).ready === true) return
    if (result.status === 401 && attempt === 1)
      throw new Error('编辑授权未同步，未提交绘图，请稍后重试。')
    if (result.status !== 401) throw failure(result.status)
  }
}

// Only the bridge-issued, non-authorizing logout reference may survive a local sign-out.
let logoutFlight
export function flushLogout(send) {
  const ref=read('chat.pendingLogout')
  if(!ref)return Promise.resolve()
  if(logoutFlight)return logoutFlight
  logoutFlight=(async()=>{
    let r
    try {
      r=await send('/chat/sub2api/sso/logout',{method:'POST',credentials:'same-origin',redirect:'error',signal:AbortSignal.timeout(6000),headers:{'X-Chat-Logout-Ref':ref}})
    } catch {throw failure(503)}
    if(r.status!==204 && r.status!==409)throw failure(r.status)
    if(read('chat.pendingLogout')===ref)localStorage.removeItem('chat.pendingLogout')
    if(read('chat.logoutRef')===ref)localStorage.removeItem('chat.logoutRef')
  })().finally(()=>{logoutFlight=null})
  return logoutFlight
}
