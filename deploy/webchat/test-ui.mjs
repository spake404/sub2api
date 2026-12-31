import assert from 'node:assert/strict';
import {referenceImages as refs} from './ui/src/lib/components/chat/referenceImages.ts';
const input = {type:'file',content_type:'image/jpeg',file:{id:'drawing'},status:'uploaded'};
const output = {id:'result',type:'image',reference_edit:true};
const history={messages:{q:{role:'user',files:[input]},a:{role:'assistant',parentId:'q',files:[output]},b:{role:'user',parentId:'a'},c:{role:'assistant',parentId:'b',files:[{...output,id:'latest'}]},d:{role:'user',parentId:'c'},sibling:{role:'assistant',files:[{...output,id:'foreign'}]}}};
assert.deepEqual(refs(history,'q','帮我完成这个题目'),['drawing']);
assert.deepEqual(refs(history,'b','改成蓝色'),['result','drawing']);
assert.deepEqual(refs(history,'d','继续修改标注'),['latest','drawing']);
assert.deepEqual(refs(history,'d','画一座雪山'),[]);
assert.throws(()=>refs(history,'b','修改','sibling'));
assert.throws(()=>refs({messages:{q:{files:[{type:'image'}]}}},'q','题目'));
assert.throws(()=>refs({messages:{q:{}}},'q','按原图绘制'));
console.log('UI branch tests OK');
// Execute the exact Svelte media submit block with stubbed state, persistence and network.
import fs from 'node:fs';
import ts from './ui/node_modules/typescript/lib/typescript.js';
const source=fs.readFileSync('ui/src/lib/components/chat/Chat.svelte','utf8');
const branch=source.slice(source.indexOf('if ((imageGenerationEnabled || videoGenerationEnabled) && primaryResponseMessageId)'),source.indexOf('if (primaryModel && primaryResponseMessageId) {'));
const js=ts.transpileModule('async function run(){'+branch+'}',{compilerOptions:{target:ts.ScriptTarget.ES2022}}).outputText;
const simulate = async ({video=false,image=true,file=null,fail=false,change=false,prompt='画雪山',model='sub2api-webchat-image:gpt-image-2'}={})=>{
 const reqs=[],stored=[];
 let $chatId='',_chatId='',history={currentId:'ra',messages:{q:{role:'user',files:file?[file]:[],content:prompt},ra:{parentId:'q',role:'assistant',done:false}}};
 const target=history;
 const scope={prepareEdit:async()=>{},imageGenerationEnabled:image,videoGenerationEnabled:video,primaryResponseMessageId:'ra',parentId:'q',target,
 selectedVideoModelId:'test:grok-imagine-video',selectedImageModelId:model,primaryModelId:'gpt-6.3-astra',
 mediaOptions:{imageSize:'auto',videoSeconds:8,videoResolution:'480p'},regenerationMessageId:null,regenerationPrompt:null,
 $temporaryChat:false,isShared:false,queued:false,autoScroll:false,localStorage:{token:'fake'},
 VIDEOS_API_BASE_URL:'/videos',IMAGES_API_BASE_URL:'/images',isRasterImageContentType:s=>s?.startsWith('image/'),
 referenceImages:refs,history,$chatId,_chatId,generatingMedia:false,
 initChatHandler:async h=>{stored.push(structuredClone(h));return scope.$chatId='chat-a'},
 saveChatHandler:async (cid,h)=>stored.push(structuredClone(h)),
 fetch:async (url,args)=>{
  reqs.push([url,JSON.parse(args.body)]);
  if(change){scope.$chatId='another';scope.history={messages:{other:{}}}}
  return {ok:!fail,json:async()=>fail?{detail:'编辑失败'}:[{id:'out-ra',image_model:'gpt-image-2',vision_model:file&&!video?'gpt-6.3-astra':null}]}
 }};
 await Function('s','with(s){'+js+';return run()}')(scope);
 return {reqs,stored,target,scope};
};
const mechanical='看一下这张图片 这个是我的题目，帮我完成这个题目并且输出图片给我';
const file={...input,id:'in-a',file:{id:'in-a',meta:{content_type:'image/jpeg'}}};
const run=await simulate({file,prompt:mechanical});
assert.equal(run.reqs[0][0],'/images/chat-edit');
assert.deepEqual(run.reqs[0][1].refs,['in-a']);
assert.match(run.target.messages.ra.model,/识题.*绘图/);
assert.equal(run.stored[0].messages.ra.done,false);
const changed=await simulate({file,change:true});
assert.equal(changed.stored.length,1);
assert.deepEqual(changed.scope.history,{messages:{other:{}}});
const failure=await simulate({file,fail:true});
assert.equal(failure.reqs.length,1);
assert.equal(failure.target.messages.ra.error.content,'编辑失败');
assert.equal((await simulate({file,model:'other'})).reqs.length,0);
assert.equal((await simulate({image:false})).reqs.length,0);
assert.deepEqual((await simulate()).reqs,[['/images/generations',{model:'sub2api-webchat-image:gpt-image-2',prompt:'画雪山',size:'auto'}]]);
assert.deepEqual((await simulate({video:true,file})).reqs,[['/videos/generations',{model:'test:grok-imagine-video',prompt:'画雪山',seconds:8,size:'480p',image:'/api/v1/files/in-a/content'}]]);
console.log('Svelte submit block: plain, video, chat bypass, reference, failure and switch OK');
fs.writeFileSync('ui-request.json', JSON.stringify({body:run.reqs[0][1],history:run.stored[0]}));
