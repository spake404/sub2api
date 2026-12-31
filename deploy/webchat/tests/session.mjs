import assert from 'node:assert/strict'
import {
  siteExpiry,sessionManager,flushLogout,
  guarded,
  prepareEdit,
} from '../ui/src/lib/siteSession.js'
let clock = Date.UTC(2026, 0, 1),
  day = 86400000
globalThis.location = { origin: 'https://test.invalid' }
let store = {}
globalThis.localStorage = {
  getItem: (k) => store[k] || null,
  removeItem: (key) => {delete store[key]},
  setItem: (k, v) => (store[k] = v),
}
let count = 0
function mock() {
  store = {
    auth_user: '{"id":1}',
    auth_token: 'a',
    refresh_token: 'r',
    token_expires_at: clock + day,
    token: 'w',
  }
  const m = {
    calls: [],
    fail: {},
    refresh: 0,
    email: 'a@test',
    id: 1,
    group: 53,
    end: clock + 28 * day,
  }
  const send = async (path, opts) => {
    m.calls.push(path)
    if(m.hook)await m.hook(path)
    if(m.code&&path==='/api/v1/auth/me')return Response.json(m.code,{status:401})
    if (m.offline) throw Error('offline')
    if (m.fail[path]) return Response.json({}, { status: m.fail[path] })
    if (path === '/api/v1/auth/me')
      return Response.json({ data: { id: m.id, email: 'a@test' } })
    if (path === '/chat/sub2api/sso/exchange')
      return new Response(null, { status: 204 })
    if (path === '/chat/api/v1/auths/' && m.stale)return Response.json({id:'old',email:'old@test',expires_at:m.end/1000})
    if (path === '/chat/api/v1/auths/')
      return Response.json({
        id: 'web1',
        email: m.email,
        expires_at: m.end / 1000,
      })
    if (path === '/chat/api/v1/auths/signin')
      return Response.json({
        id: 'web1',
        email: m.email,
        expires_at: (clock + 28 * day) / 1000,
        token: 'renewed',
      })
    if (path === '/chat/sub2api/model-group')
      return new Response(null, { status: 204 })
    if (path === '/chat/sub2api/model-groups')
      return Response.json({ selected_groups: { model: m.group } })
    throw Error('unexpected route')
  }
  m.client = sessionManager(
    send,
    async () => {
      m.refresh++
      store.auth_token = 'new' + m.refresh
      store.token_expires_at = clock + day
    },
    () => clock,
  )
  return m
}
async function run(name, test) {
  await test(mock())
  console.log('PASS', name)
  count++
}
await run('24h + 32 concurrent wakeups', async (m) => {
  await m.client.ready()
  clock += day + 1
  await Promise.all(Array.from({ length: 32 }, () => m.client.ready(true)))
  assert.equal(m.refresh, 1)
  assert.equal(m.calls.filter((x) => x.endsWith('exchange')).length, 2)
})
await run('4 weeks trusted sign-in with same account', async (m) => {
  await m.client.ready()
  clock += 28 * day + 1
  await m.client.ready(true)
  assert.equal(store.token, 'renewed')
  assert.equal(m.refresh, 1)
})
await run('entry only refresh available', async (m) => {
  delete store.auth_token
  await m.client.ready(true, true)
  assert.equal(m.refresh, 1)
  assert.equal(m.calls.length, 2)
})
await run('no refresh available', async (m) => {
  delete store.auth_token
  delete store.refresh_token
  await assert.rejects(m.client.ready(), { status: 401 })
  assert.equal(m.calls.length, 0)
})
await run('network recovery', async (m) => {
  m.offline = true
  await assert.rejects(m.client.ready(), { status: 503 })
  m.offline = false
  await m.client.ready(true)
  assert.equal(m.refresh, 0)
})
await run('site blocked', async (m) => {
  m.fail['/api/v1/auth/me'] = 403
  await assert.rejects(m.client.ready(), { status: 403 })
  assert.equal(m.refresh, 0)
})
await run('revoked after refresh', async (m) => {
  m.fail['/api/v1/auth/me'] = 401
  await assert.rejects(m.client.ready(), { status: 401 })
  assert.equal(m.refresh, 1)
})
await run('logout during request', async (m) => {
  const p = m.client.ready()
  m.client.stop()
  await assert.rejects(p, { status: 401 })
  assert.equal(m.calls.length, 1)
})
await run('account changed in another tab', async (m) => {
  await m.client.ready()
  store.auth_user = '{"id":2}'
  await assert.rejects(m.client.ready(), { status: 409 })
})
await run('site identity mismatch', async (m) => {
  m.id = 2
  await assert.rejects(m.client.ready(), { status: 409 })
  assert.equal(m.calls.length, 1)
})
await run('trusted identity mismatch', async (m) => {
  m.email = 'other@test'
  await assert.rejects(m.client.ready(), { status: 409 })
  assert.equal(store.token, undefined)
})
await run('group readback and rollback', async (m) => {
  await m.client.groups('model', 53)
  m.group = 41
  await assert.rejects(m.client.groups('model', 53), { status: 412 })
  m.fail['/chat/sub2api/model-group'] = 403
  await assert.rejects(m.client.groups('model', 53), { status: 403 })
})
await run('only safe check may retry', async (m) => {
  let n = 0
  await prepareEdit(m.client, async (path) => {
    assert.ok(path.endsWith('/preflight'))
    return Response.json({ ready: true }, { status: ++n === 1 ? 401 : 200 })
  })
  assert.equal(n, 2)
})
await run('permission denial never retries', async (m) => {
  let n = 0
  await assert.rejects(
    prepareEdit(m.client, async () => {
      n++
      return Response.json({}, { status: 403 })
    }),
    { status: 403 },
  )
  assert.equal(n, 1)
})
await run(
  'history upload chat generation edit no automatic resubmission',
  async (m) => {
    for (const path of [
      'v1/chats/1',
      'v1/files/',
      'chat/completions',
      'v1/images/generations',
      'v1/images/chat-edit',
    ]) {
      let n = 0
      await assert.rejects(
        guarded(
          async () => {
            n++
            throw Error('ambiguous')
          },
          '/chat/api/' + path,
          { method: 'POST', headers: { Authorization: 'Bearer w' } },
          m.client,
        ),
        /ambiguous/,
      )
      assert.equal(n, 1)
    }
  },
)
for (const reason of ['TOKEN_REVOKED','USER_INACTIVE','USER_NOT_FOUND','SESSION_BINDING_MISMATCH']){
 await run('terminal '+reason,async m=>{
   m.code={code:' '+reason.toLowerCase()+' ',message:'test'}
   await assert.rejects(m.client.ready(),{status:401})
   await assert.rejects(m.client.ready(),{status:401})
   assert.equal(m.refresh,0);assert.equal(m.calls.length,1)
 })
}
await run('legacy reason',async m=>{m.code={code:401,reason:'TOKEN_REVOKED'};await assert.rejects(m.client.ready(),{status:401});assert.equal(m.refresh,0)})
await run('fresh context removes previous identity',async m=>{m.stale=true;await m.client.ready();assert.equal(store.token,'renewed')})
await run('rotation during me and web auth',async m=>{
 let rotated=false,w=false
 m.hook=async p=>{
   if(!rotated&&p.endsWith('/me')){rotated=true;store.auth_token='rotated'}
   if(!w&&p.endsWith('/auths/')){w=true;store.token='replacement'}
 }
 const u=await m.client.ready()
 assert.equal(u.token,'replacement')
 await guarded(async(url,init)=>{assert.equal(init.headers.get('authorization'),'Bearer replacement')},'/chat/api/v1/chats',{headers:{Authorization:'Bearer w'}},m.client)
})
await run('forced sync not swallowed, 20 callers coalesce',async m=>{
 await m.client.ready()
 const p=m.client.ready()
 await Promise.all([p,...Array.from({length:20},()=>m.client.ready(true))])
 assert.equal(m.calls.filter(x=>x.endsWith('exchange')).length,2)
})
await run('permission and upstream errors never retry',async m=>{
 for (const status of [403,503]){
  let n=0
  await assert.rejects(prepareEdit(m.client,async()=>{n++;return Response.json({},{status})}),{status})
  assert.equal(n,1)
  m.fail['/chat/sub2api/model-group']=status
  await assert.rejects(m.client.groups('model',53),{status})
 }
})
await run('expiry fallback only for scheduling',async m=>{
 delete store.token_expires_at;store.auth_token='fake.'+btoa(JSON.stringify({exp:12345}))+'.test'
 assert.equal(siteExpiry(),12345000)
})
await run('POST 503 never replay chat, file, media, edits',async m=>{
 for(const path of ['v1/files/','chat/completions','v1/images/generations','v1/images/chat-edit']){
 let hits=0
 const res=await guarded(async()=>{hits++;return Response.json({},{status:503})},'/chat/api/'+path,{method:'POST'},m.client)
 assert.equal(res.status,503);assert.equal(hits,1)
 }
})
await run('offline logout survives failure and recovers once', async () => {
  store['chat.pendingLogout'] = store['chat.logoutRef'] = 'previous'
  await assert.rejects(flushLogout(async () => {throw new Error('offline')}), {status:503})
  assert.equal(store['chat.pendingLogout'],'previous')
  let calls = 0
  const post = async (path,options) => {
    assert.equal(path,'/chat/sub2api/sso/logout')
    assert.equal(options.headers['X-Chat-Logout-Ref'],'previous')
    calls++
    return {status:204}
  }
  await Promise.all([flushLogout(post),flushLogout(post)])
  assert.equal(calls,1)
  assert.equal(store['chat.pendingLogout'],undefined)
  assert.equal(store['chat.logoutRef'],undefined)
})
await run('stale logout 409 preserves replacement identity', async () => {
  store['chat.pendingLogout']='previous'
  store['chat.logoutRef']='current'
  await flushLogout(async () => ({status:409}))
  assert.equal(store['chat.pendingLogout'],undefined)
  assert.equal(store['chat.logoutRef'],'current')
})
await run('temporary failure retains the queued logout', async () => {
  store['chat.pendingLogout']='old'
  await assert.rejects(flushLogout(async () => ({status:503})),{status:503})
  assert.equal(store['chat.pendingLogout'],'old')
})
console.log('passed',count)
