const {chromium}=require('playwright-core')
const assert=require('node:assert/strict')
const fs=require('node:fs')
;(async()=>{
 const b=await chromium.launch({executablePath:process.env.CHROME_PATH,headless:true})
 try{
 const c=await b.newContext({serviceWorkers:'block'})
 await c.route('**/*',r=>{
  const u=new URL(r.request().url())
  if(u.pathname==='/chat/sub2api/sso/loader.js')return r.fulfill({contentType:'application/javascript',body:fs.readFileSync('original-bridge/loader.js')})
  if(u.pathname==='/chat/c/fixture')return r.fulfill({contentType:'text/html',body:'<body><script src="/chat/sub2api/sso/loader.js"></script></body>'})
  return r.abort()
 })
 const page=await c.newPage()
 const path='/chat/c/fixture?group_id=53&ref=case%20test#response'
 await page.goto('https://site.test'+path)
 const link=await page.locator('a').getAttribute('href',{timeout:3000})
 const url=new URL(link,page.url())
 assert.equal(url.pathname,'/login');assert.equal(url.searchParams.get('redirect'),path)
 console.log('PASS embedded loader preserves chat pathname, query and fragment')
 }finally{await b.close()}
})().catch(e=>{console.error(e);process.exitCode=1})
