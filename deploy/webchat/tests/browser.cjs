const { chromium } = require('playwright-core')
const assert = require('node:assert/strict')
const fs = require('fs')
;(async () => {
  const browser = await chromium.launch({
    executablePath:
      process.env.CHROME_PATH,
    headless: true,
  })
  try {
    const ctx = await browser.newContext({ serviceWorkers: 'block' })
    if(process.env.NO_LOCKS)await ctx.addInitScript(()=>Object.defineProperty(navigator,'locks',{value:undefined}))
    console.log('Browser mode', process.env.NO_LOCKS?'lease':'locks')
    let n = 0,
      exchange = 0,
      signin = 0,
      forbidden = 0
    let expiredWeb = false
    await ctx.route('**/*', async (route) => {
      const url = new URL(route.request().url())
      if (url.origin !== 'https://chat.test') {
        forbidden++
        return route.abort()
      }
      const p = url.pathname
      const json = (obj) => route.fulfill({ json: obj })
      if (p === '/')
        return route.fulfill({
          contentType: 'text/html',
          body: '<!doctype html><title>isolated</title>',
        })
      if (['/siteSession.js', '/siteRefresh.js'].includes(p))
        return route.fulfill({
          contentType: 'text/javascript',
          body: fs.readFileSync('.work/ui/src/lib' + p),
        })
      if (p === '/api/v1/auth/refresh') {
        n++
        await new Promise((r) => setTimeout(r, 120))
        return json({
          code: 0,
          data: {
            access_token: 'synthetic2',
            refresh_token: 'rotated',
            expires_in: 86400,
            token_type: 'bearer',
          },
        })
      }
      if (p === '/api/v1/auth/me')
        return json({ data: { id: 1, email: 'synthetic@test' } })
      if (p === '/chat/sub2api/sso/exchange') {
        exchange++
        return route.fulfill({ status: 204 })
      }
      if (
        expiredWeb &&
        p === '/chat/api/v1/auths/' &&
        route.request().headers().authorization === 'Bearer web'
      )
        return route.fulfill({ status: 401, json: {} })
      if (p === '/chat/api/v1/auths/')
        return json({
          id: 'w',
          email: 'synthetic@test',
          expires_at: Date.now() / 1000 + 9999,
        })
      if (p === '/chat/api/v1/auths/signin') {
        signin++
        return json({
          id: 'w',
          email: 'synthetic@test',
          token: 'new-web',
          expires_at: Date.now() / 1000 + 9999,
        })
      }
      forbidden++
      return route.abort()
    })
    const tabs = await Promise.all([ctx.newPage(), ctx.newPage()])
    await Promise.all(tabs.map((p) => p.goto('https://chat.test/')))
    await tabs[0].evaluate(() =>
      Object.assign(localStorage, {
        auth_user: '{"id":1}',
        auth_token: 'expired',
        refresh_token: 'synthetic',
        token: 'web',
        token_expires_at: String(Date.now() - 1000),
      }),
    )
    await Promise.all(
      tabs.map((p) =>
        p.evaluate(async () => {
          window.m = (await import('/siteSession.js')).site
        }),
      ),
    )
    await Promise.all(
      tabs.map((p) =>
        p.evaluate(async () => {
          await Promise.all(
            Array.from({ length: 16 }, () => window.m.ready(true)),
          )
        }),
      ),
    )
    assert.equal(n, 1)
    assert.equal(exchange, 2)
    assert.equal(signin, 0)
    assert.ok(
      await tabs[1].evaluate(
        () => Number(localStorage.token_expires_at) > Date.now() + 86000000,
      ),
    )
    expiredWeb = true
    await Promise.all(
      tabs.map((p) =>
        p.evaluate(async () => {
          await window.m.ready(true)
        }),
      ),
    )
    assert.equal(signin, 1)
    assert.equal(n, 1)
    console.log(
      'PASS Chrome 2 tabs simultaneous WebUI expiry: 1 trusted sign-in',
    )
    await tabs[0].evaluate(() => localStorage.clear())
    assert.equal(
      await tabs[1].evaluate(() => window.m.ready().catch((e) => e.status)),
      401,
    )
    assert.equal(forbidden, 0)
    console.log(
      'PASS Chrome localhost mock: two tabs, 32 calls, 1 site rotation, 2 authenticated exchanges, no extra signin, logout blocked',
    )
  } finally {
    await browser.close()
  }
})().catch((e) => {
  console.error(e)
  process.exitCode = 1
})
