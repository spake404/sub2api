import assert from 'node:assert/strict'
import fs from 'node:fs'
import ts from '../ui/node_modules/typescript/lib/typescript.js'
const code=file=>fs.readFileSync('ui/src/lib/components/chat/'+file,'utf8')
const chat=code('Chat.svelte'),select=code('ModelSelector/Selector.svelte')
const part=(s,a,b)=>s.slice(s.indexOf(a),s.indexOf(b,s.indexOf(a)))
function compile(s,scope,name) {
 const js=ts.transpileModule(s,{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText
 return Function('s','with(s){'+js+';return '+name+'}')(scope)
}
const keys=part(chat,'const getChatInputKey =','const getEmbeddedDraft =')
const key=id=>compile(keys,{site:{owner:id},embedded:false,mainChatHref:''},'getChatInputKey')
const store=new Map()
const scope={site:{owner:1},embedded:false,mainChatHref:'',saveDraftTimeout:null,MAX_DRAFT_LENGTH:1024,sessionStorage:{setItem:(k,v)=>store.set(k,v)},getChatInputKey:key(1)}
const save=compile(part(chat,'const saveDraft =','const oauthRedirectHandler ='),scope,'saveDraft')
await save({prompt:'synthetic',files:[{id:'file-1'}]},'thread',false)
assert.equal(JSON.parse(store.get(key(1)('thread'))).prompt,'synthetic')
assert.equal(store.get(key(2)('thread')),undefined)
assert.notEqual(key(1)(),key(2)())
assert.notEqual(key(1)('thread'),key(1)('other'))
console.log('PASS Svelte draft key by owner & thread, same-account return')
let applied=0
const selection={site:{groups:async()=>{throw new Error('denied')}},selectingGroup:false,selectedModelGroups:{m:41},pendingModelForGroup:{},applySelectItem:()=>applied++,toast:{error:()=>{}}}
const commit=compile(part(select,'const commitGroupAndSelect =','const selectItem ='),selection,'commitGroupAndSelect')
await commit({value:'m'},0,53)
assert.equal(applied,0);assert.equal(selection.selectedModelGroups.m,41);assert.equal(selection.selectingGroup,false)
selection.site.groups=async()=>({selected_groups:{m:53}})
await commit({value:'m'},0,53)
assert.equal(applied,1);assert.equal(selection.selectedModelGroups.m,53)
console.log('PASS Svelte failed switch preserves previous selection, confirmed switch applies')
import {referenceImages} from '../ui/src/lib/components/chat/referenceImages.ts'
const file={type:'file',file:{id:'in-a',meta:{content_type:'image/jpeg'}},name:'mock.jpg',status:'uploaded'}
const restore=part(chat,'const restoreChatInput =','const withSelectedText =')
const getDraft=part(chat,'const getChatInputDraft =','const saveDraft =')
const submit=part(chat,'let checkingSubmit=','const submitAuthorizedPrompt=')+part(chat,'const submitHandler =','const submitAuthorizedHandler =')
const ask=part(chat,'const askFile =','// Adds text')
assert.ok(!ask.includes('inputContent')&&!ask.includes('inputFiles'))
let network=0
const testScope={...scope,site:{owner:1,ready:async()=>{throw new Error('offline')}},history:{},$chatId:'thread',getDraftChatId:()=>'thread',files:[file],prompt:'draft',messageInput:{setText(){ }},$temporaryChat:false,applyChatInputControls(){},getChatInputControls:()=>({}),toast:{error(){}},fullWidthTabs:false,selectedModels:['m'],submitAuthorizedPrompt:async()=>network++,submitAuthorizedHandler:async()=>network++,saveDraft:save}
const hooks=compile(getDraft+restore+submit+ask,testScope,'({submitHandler,submitPrompt,restoreChatInput,askFile})')
for(const send of [()=>hooks.submitHandler('draft'),()=>hooks.submitPrompt('draft',[file]),()=>hooks.askFile('draft',file)]){
 await send()
 assert.equal(network,0)
 const saved=store.get(key(1)('thread'))
 assert.equal(store.get(key(2)('thread')),undefined)
 testScope.files=[];testScope.prompt=''
 await hooks.restoreChatInput(saved)
 assert.equal(testScope.prompt,'draft')
 const f=testScope.files[0]
 assert.deepEqual([f.id,f.file.id,f.content_type,f.status,f.url],['in-a','in-a','image/jpeg','uploaded','/chat/api/v1/files/in-a/content'])
 const refs=referenceImages({messages:{q:{files:testScope.files}}},'q','draft')
 assert.deepEqual(refs,['in-a'])
}
console.log('PASS actual submitHandler, submitPrompt, askFile offline: no upload/clear, draft roundtrip -> referenceImages')
const layout=fs.readFileSync('ui/src/routes/+layout.svelte','utf8')
let connect=0,join=0
const socket={connected:false,connect:()=>connect++,emit:()=>join++}
const recover=compile(part(layout,'const recover=','import { setTheme'),{site:{ready:async()=>({id:1,token:'new',expires_at:null})},$socket:socket,$user:{id:1,token:'old',expires_at:null},user:{set(){}},notifyAuth(e){throw e}},'recover')
await recover(true)
assert.equal(connect,1);assert.equal(join,1)
console.log('PASS actual recovery reconnect + token changed with same expiry -> user-join')

const sidebar = fs.readFileSync('ui/src/lib/components/layout/Sidebar.svelte', 'utf8')
const handlers = part(sidebar, 'const sidebarLinkClickHandler =', 'const newChatHandler =')
class Anchor {
  constructor(path) {
    this.href = new URL(path, 'https://fixture.invalid').href
    this.pathname = new URL(this.href).pathname
    this.search = ''
  }
  closest(selector) { return selector.includes('a[href]') ? this : null }
  hasAttribute() { return false }
  getAttribute() { return null }
}
let tabs = 0
const browser = {
  Element: Anchor,
  location: {origin:'https://fixture.invalid'},
  $chatId: 'current',
  openSidebarPage: () => {tabs++; return false},
  pageTabKey: () => true
}
const {sidebarLinkClickHandler, sidebarPageDragHandler} = compile(
  handlers, browser, '({sidebarLinkClickHandler,sidebarPageDragHandler})'
)
for(const path of ['/chat/c/other', '/chat/', '/chat']){
  const target = new Anchor(path)
  sidebarLinkClickHandler({button:0,target})
  sidebarPageDragHandler({target,dataTransfer:{setData(){tabs++}}})
}
assert.equal(tabs,0)
sidebarLinkClickHandler({button:0,target:new Anchor('/chat/notes')})
assert.equal(tabs,1)
const menu = fs.readFileSync('ui/src/lib/components/layout/Sidebar/UserMenu.svelte','utf8')
assert.doesNotMatch(menu,/href="\/chat\/(admin|workspace|automations|playground)/)
console.log('PASS sidebar conversation/home links, drag and menu scope')
