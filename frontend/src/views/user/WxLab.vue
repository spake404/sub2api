<script setup lang="ts">
import { onBeforeUnmount, onMounted, ref } from 'vue'
import QRCode from 'qrcode'
import { apiClient } from '@/api/client'
interface State { id:string; face:number; stage:string; online:boolean; scan?:string; action?:string }
const props=defineProps<{ face:number }>()
const current=ref<State>()
const qr=ref('')
const error=ref('')
const busy=ref(false)
let previous='',disposed=false,timer:ReturnType<typeof setTimeout>
async function sync(action='status'){
  if (busy.value||disposed) return
  clearTimeout(timer)
  busy.value=true
  try{
    const {data}=await apiClient.post<State>('/wx-lab/'+action,{face:props.face,id:current.value?.id||''})
    if(disposed)return
    if (data.scan!==previous) {
      qr.value=''
      if(data.scan)qr.value=await QRCode.toDataURL(data.scan,{width:440,margin:4})
      previous=data.scan||''
    }
    current.value=data
    error.value=''
  }catch{
    error.value='暂未连接到测试助手，请确认电脑端已启动。请勿重复付款。'
    previous='';qr.value=''
  }finally{
    busy.value=false
    if(!disposed)timer=setTimeout(()=>sync(),1800)
  }
}
onMounted(()=>sync())
onBeforeUnmount(()=>{disposed=true;clearTimeout(timer)})
</script>
<template>
 <section class="space-y-3 rounded-xl border border-emerald-200 bg-emerald-50 p-4 text-center text-sm text-emerald-950" data-testid="wx-lab">
  <strong>微信扫码模拟 · 不扣款、不计入正式余额</strong>
  <p v-if="error" role="alert">{{error}}</p>
  <p v-else-if="!current">连接测试助手…</p>
  <template v-else>
   <p v-if="current.stage==='credited'" class="text-lg font-semibold" role="status">模拟充值成功 +${{current.face.toFixed(2)}}</p>
   <p v-else-if="current.stage==='cancelled'">测试订单已取消</p>
   <p v-else-if="current.stage==='failed'">本机有其他任务，请在桌面端确认后重试。</p>
   <p v-if="!current.online">测试助手离线，恢复后自动补查。</p>
   <template v-else-if="current.stage==='pending' && !current.action">
    <p class="text-2xl font-bold">¥{{(current.face*1.03).toFixed(2)}}</p>
    <img v-if="qr" :src="qr" alt="模拟付款二维码" class="mx-auto w-52 max-w-full rounded-xl">
    <p v-if="qr">同一局域网内扫码确认，或点击下方模拟付款。此码不用于微信转账。</p>
    <button type="button" class="btn btn-primary w-full" :disabled="busy" @click="sync('pay')">模拟付款</button>
    <button type="button" class="btn btn-secondary w-full" :disabled="busy" @click="sync('cancel')">取消测试单</button>
   </template>
   <p v-else-if="current.action || current.stage==='queued'" role="status">等待本地助手确认…</p>
   <p v-else-if="current.stage==='paid'" role="status">模拟付款已确认，等待发卡及兑换…</p>
   <button v-else-if="current.stage==='blocked'" type="button" class="btn btn-secondary" @click="sync('repair')">面额不符，模拟补发</button>
   <button v-else type="button" data-testid="wx-start" class="btn btn-primary w-full" :disabled="busy||!face" @click="sync('start')">{{face?'开始微信模拟付款 ¥'+(face*1.03).toFixed(2):'请选择测试面额'}}</button>
  </template>
 </section>
</template>
