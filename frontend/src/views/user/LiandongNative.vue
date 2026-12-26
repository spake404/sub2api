<script setup lang="ts">
import { onBeforeUnmount, ref, computed, watch } from 'vue'
import { apiClient } from '@/api/client'
import type { LiandongCatalog } from '@/api/payment'
import { useAuthStore } from '@/stores/auth'
import { useLiandong } from './useLiandong'

const props = withDefaults(defineProps<{
  face: number
  couponId?: number
  couponPay?: number | null
  couponBlocked?: boolean
}>(), {
  couponId: 0,
  couponPay: null,
  couponBlocked: false,
})
const emit = defineEmits<{
  (e: 'name', value: string): void
  (e: 'catalog', value: LiandongCatalog | undefined): void
  (e: 'active', value: boolean): void
  (e: 'settled', value: 'credited' | 'cancelled'): void
}>()
const auth = useAuthStore()
const { catalog, pending, status, checking, cancelling, qrImage, paid, credited, load, updateCatalog, start, check, cancel, resetCredited } = useLiandong(
  () => auth.refreshUser(),
  undefined,
  (kind) => emit('settled', kind),
)
const busy = ref(false)
const error = ref('')
const state = ref('checking')
const messages: Record<string,string> = {
  checking:'正在连接微信支付通道…',
  unpaired:'微信支付通道维护中，请稍后重试或选择其他支付方式。',
  disabled:'微信支付通道暂未开放，请选择其他支付方式。',
  offline:'微信支付通道暂时繁忙或维护中，请稍后重试或选择其他支付方式。',
  failed:'暂时无法确认通道状态，请稍后重试。',
}
watch(() => catalog.value?.display_name, (n) => { if (n) emit('name', n) }, { immediate: true })
watch(catalog, (c) => emit('catalog', c), { immediate: true })
watch(() => Boolean(pending.value), (v) => emit('active', v), { immediate: true })
watch(() => props.face, () => {
  error.value = ''
  if (credited.value !== undefined) resetCredited()
})
watch(() => props.couponId, () => {
  error.value = ''
})
const ready = computed(() => state.value === 'ready' && catalog.value?.channel === 'WeixinNative')
const available = computed(() => ready.value && catalog.value?.faces.includes(props.face))
const feeRate = computed(() => catalog.value?.fee_rate ?? 0)
const baseTotal = computed(() => {
  if (!props.face) return 0
  const fen = catalog.value?.prices?.[String(props.face)]
  if (typeof fen === 'number' && fen > 0) return Math.round(fen) / 100
  return Math.round(props.face * (100 + feeRate.value)) / 100
})
const quoteTotal = computed(() => {
  if (!props.face) return 0
  if (props.couponId > 0 && typeof props.couponPay === 'number' && props.couponPay > 0) {
    return Math.round(props.couponPay * 100) / 100
  }
  return baseTotal.value
})
const canOrder = computed(() => Boolean(available.value && !props.couponBlocked && quoteTotal.value > 0))
let timer: ReturnType<typeof setTimeout> | undefined
let closed = false
let initializedUser = 0
async function probe() {
  if (closed || !auth.user?.id) return
  clearTimeout(timer)
  try {
    const {data} = await apiClient.post<{status:string}>('/liandong/readiness',{})
    state.value = data.status
    if (data.status === 'ready' && !catalog.value) {
      await updateCatalog()
    }
  } catch { state.value = 'failed' }
  finally { if (!closed) timer=setTimeout(probe,8000) }
}
async function submit() {
  if (!canOrder.value || !auth.user?.id || busy.value || pending.value) return
  busy.value=true
  error.value=''
  try { await start(props.face, quoteTotal.value, props.couponId || 0) }
  catch {error.value='订单尚未确认，请先核对原订单，不要重复付款。'}
  finally {busy.value=false}
}
watch(() => auth.user?.id, (uid) => {
  if (uid && uid !== initializedUser) {
    initializedUser = uid
    void load(uid)
    void probe()
  }
}, { immediate: true })
onBeforeUnmount(()=>{closed=true;clearTimeout(timer);emit('active',false)})
</script>
<template>
  <section class="space-y-3 rounded-xl border border-emerald-200 bg-emerald-50/40 p-4 text-center text-sm dark:border-emerald-500/30 dark:bg-emerald-950/20" data-testid="ld-native">
    <strong class="block text-gray-900 dark:text-gray-100">微信扫码充值 · 自动到账</strong>
    <div v-if="credited" class="space-y-3 py-1">
      <p class="text-lg font-bold text-emerald-600 dark:text-emerald-400" role="status">充值成功，已到账 ${{credited.toFixed(2)}}</p>
      <button type="button" class="btn btn-secondary" @click="resetCredited()">继续充值</button>
    </div>
    <template v-else-if="pending">
      <p class="text-xl font-bold">微信支付 ¥{{pending.total.toFixed(2)}}</p>
      <img v-if="qrImage" :src="qrImage" class="mx-auto w-56 max-w-full" alt="微信付款二维码">
      <p role="status">{{status}}</p>
      <div class="flex flex-wrap justify-center gap-2">
        <button type="button" class="btn btn-secondary" :disabled="checking || cancelling" @click="check()">查询到账</button>
        <button v-if="!paid" type="button" class="btn btn-secondary" :disabled="cancelling || checking" @click="cancel()">
          {{cancelling ? '正在核对取消…' : '取消未付款订单'}}
        </button>
      </div>
    </template>
    <template v-else-if="ready">
      <p class="text-xs leading-relaxed text-gray-600 dark:text-gray-300">
        链动支付暂不支持自选金额。
      </p>
      <button type="button" class="btn btn-primary w-full" :disabled="!canOrder || busy" @click="submit">
        {{busy?'正在生成微信收款码…':!available?'请先选择左侧充值面额':couponBlocked?'正在核对优惠券…':'确认微信支付 ¥'+quoteTotal.toFixed(2)}}
      </button>
      <p v-if="error" role="alert">{{error}}</p>
    </template>
    <template v-else>
      <p role="status">{{messages[state] || messages.offline}}</p>
      <button type="button" class="btn btn-secondary" @click="probe()">重新检查</button>
    </template>
  </section>
</template>
