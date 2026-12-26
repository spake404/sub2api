import { onBeforeUnmount, ref } from 'vue'
import QRCode from 'qrcode'
import { paymentAPI, type LiandongCatalog } from '@/api/payment'

export function useLiandong(
  refresh: () => Promise<unknown>,
  navigate: (url: string) => void = url => window.location.assign(url),
  onSettled?: (kind: 'credited' | 'cancelled') => void,
) {
  const qrImage = ref('')
  const credited = ref<number>()
  const paid = ref(false)
  const catalog = ref<LiandongCatalog>()
  const pending = ref<{ trade: string; url: string; native?: boolean; total: number; face: number; name: string }>()
  const status = ref('')
  const checking = ref(false)
  const cancelling = ref(false)
  let timer: ReturnType<typeof setTimeout> | undefined
  let heartbeat: ReturnType<typeof setTimeout> | undefined
  let disposed = false
  let deadline = 0
  let key = ''
  function save() {
    try {
      if (pending.value) sessionStorage.setItem(key, JSON.stringify(pending.value))
      else sessionStorage.removeItem(key)
    } catch { /* Background reconciliation is independent of this browser. */ }
  }
  function cashier(trade: string) {
    return /^[A-Za-z0-9_-]{1,128}$/.test(trade) ? 'https://wzyp.cn/shopApi/Pay/payment?trade_no=' + trade : ''
  }
  async function renderQR(raw?: string) {
    if (!raw || !/^weixin:\/\/wxpay\/bizpayurl[?]pr=[A-Za-z0-9_-]{4,180}$/.test(raw)) {
      throw new Error('Invalid WeChat order QR')
    }
    return QRCode.toDataURL(raw, {width: 448, margin: 4})
  }
  async function load(userId: number) {
    key = 'liandong:pending:' + userId
    try {
      const old = JSON.parse(sessionStorage.getItem(key) || 'null')
      if (old && typeof old.trade === 'string' && cashier(old.trade) && (old.native === true ? old.url === '' : old.url === cashier(old.trade)) &&
          Number.isFinite(old.total) && Number.isInteger(old.face) && typeof old.name === 'string') {
        pending.value = old
        deadline = Date.now() + 600000
        void check()
      }
    } catch { /* No valid saved checkout. */ }
    await updateCatalog()
  }
  async function updateCatalog() {
    clearTimeout(heartbeat)
    try {
      const { data } = await paymentAPI.liandongProducts()
      if (!disposed) catalog.value = data.faces.length ? data : undefined
    } catch {
      catalog.value = undefined
    } finally {
      if (!disposed) heartbeat = setTimeout(updateCatalog, 15000)
    }
  }
  async function start(face: number, total: number, couponId = 0) {
    if (pending.value || !catalog.value?.faces.includes(face)) return
    const name = catalog.value.display_name
    const native = catalog.value.channel === 'WeixinNative'
    const { data } = await paymentAPI.liandongOrder(face, total, couponId)
    if (native) {
      if (!cashier(data.trade_no) || data.total_amount !== total || data.payurl) throw new Error('Unverified checkout')
      const image = await renderQR(data.qrcode)
      if (disposed) return
      pending.value = { trade: data.trade_no, url: '', native: true, total, face, name }
      paid.value = false
      credited.value = undefined
      qrImage.value = image
      save()
      status.value = '请使用微信扫码付款，付款后请留在本页等待到账。'
      deadline = Date.now() + 600000
      timer = setTimeout(check, 2200)
      return
    }
    const url = cashier(data.trade_no)
    if (!url || url !== data.payurl || data.total_amount !== total) throw new Error('Invalid payment details')
    pending.value = { trade: data.trade_no, url, total, face, name }
    save()
    status.value = '等待支付宝付款，请勿重复下单。'
    deadline = Date.now() + 600000
    if (!disposed) {
      timer = setTimeout(check, 5000)
      // Only navigate for a freshly created and validated order. Restoring
      // a pending order after Back must not bounce back to the cashier.
      try { navigate(url) } catch {
        status.value = '未能自动打开收银台，请点击下方按钮继续付款。'
      }
    }
  }
  async function check() {
    if (!pending.value || checking.value || disposed) return
    const trade = pending.value.trade
    checking.value = true
    clearTimeout(timer)
    try {
      const { data } = await paymentAPI.liandongCheck(trade)
      if (pending.value?.trade !== trade || disposed) return
      if (data.status !== 'pending') qrImage.value = ''
      if (data.status === 'closed') {
        pending.value = undefined
        save()
        status.value = '订单已关闭，未入账。'
        onSettled?.('cancelled')
        return
      }
      if (data.status === 'redeemed') {
        if (pending.value.native) {
          if (!(data.amount >= pending.value.face)) throw new Error('Unexpected credit')
          credited.value = data.amount
        }
        pending.value = undefined
        save()
        status.value = '已到账 $' + data.amount.toFixed(2)
        onSettled?.('credited')
        await refresh().catch(() => {})
        return
      }
      if (pending.value.native) {
        if (data.status === 'paid') paid.value = true
        if (!paid.value) {
          const image = await renderQR(data.native_qr)
          if (pending.value?.trade !== trade || disposed) return
          qrImage.value = image
        }
        status.value = paid.value ? '已付款，正在核验发卡和兑换，请勿重复支付。' : '请使用微信扫码付款，付款后请留在本页等待到账。'
        return
      }
      status.value = data.status === 'paid' ? '已付款，正在兑换充值卡。' : '等待支付宝付款，请勿重复下单。'
    } catch {
      qrImage.value = ''
      status.value = '暂时无法确认到账，请稍后查询，切勿重复付款。'
    } finally {
      checking.value = false
      if (pending.value?.trade === trade && !disposed && Date.now() < deadline) timer = setTimeout(check, 2500)
    }
  }
  async function cancel() {
    if (!pending.value || cancelling.value || paid.value || disposed) return
    const trade = pending.value.trade
    cancelling.value = true
    clearTimeout(timer)
    try {
      const { data } = await paymentAPI.liandongCancel(trade)
      if (pending.value?.trade !== trade || disposed) return
      if (data.status === 'closed') {
        qrImage.value = ''
        pending.value = undefined
        save()
        status.value = '未付款订单已取消，可重新选择面额下单。'
        onSettled?.('cancelled')
        return
      }
      if (data.status === 'redeemed') {
        qrImage.value = ''
        credited.value = data.amount
        pending.value = undefined
        save()
        status.value = '已到账 $' + data.amount.toFixed(2)
        onSettled?.('credited')
        await refresh().catch(() => {})
        return
      }
      if (data.status === 'paid') {
        paid.value = true
        qrImage.value = ''
        status.value = '订单已付款，正在核验发卡和兑换，不可取消。'
      }
    } catch {
      status.value = '暂时无法取消订单，正在核对付款状态。'
    } finally {
      cancelling.value = false
      if (pending.value?.trade === trade && !disposed && Date.now() < deadline) timer = setTimeout(check, 2500)
    }
  }
  function leave() {
    qrImage.value = ''
    paid.value = false
    clearTimeout(timer)
    pending.value = undefined
    save()
    status.value = '已退出当前收银台，已付款订单仍会在后台补查。'
  }
  function resetCredited() {
    credited.value = undefined
    status.value = ''
  }
  onBeforeUnmount(() => { disposed = true; clearTimeout(timer); clearTimeout(heartbeat) })
  return { catalog, pending, status, checking, cancelling, qrImage, paid, credited, load, updateCatalog, start, check, cancel, leave, resetCredited }
}
