<template>
  <div class="subscription-pay-page">
    <van-nav-bar title="订阅付款" left-arrow fixed placeholder @click-left="router.back()" />
    <main class="page-content">
      <section v-if="loading" class="state-card" aria-live="polite">
        <van-loading type="spinner" color="#2563eb">正在读取付款单…</van-loading>
      </section>

      <section v-else-if="loadError" class="state-card" role="alert">
        <h2>付款单暂时无法读取</h2>
        <p>{{ loadError }}</p>
        <van-button type="primary" round block @click="load">重新读取</van-button>
        <van-button plain round block @click="router.replace('/m/merchant/subscription')">返回订阅页</van-button>
      </section>

      <template v-else>
        <section class="amount-card">
          <span class="eyebrow">待支付金额</span>
          <strong v-if="amountCents !== null">¥{{ formatMoney(amountCents) }}</strong>
          <strong v-else>金额以付款单为准</strong>
          <p>{{ planName || '增长版' }} · 付款单 {{ orderNo }}</p>
          <van-tag :type="paid ? 'success' : 'warning'">{{ paid ? '平台已确认' : markedPaid ? '等待平台确认' : '待付款' }}</van-tag>
        </section>

        <section v-if="paid" class="state-card success-card" role="status">
          <h2>订阅已确认开通</h2>
          <p>平台已核对到账，订阅状态以服务端记录为准。</p>
          <van-button type="primary" round block @click="router.replace('/m/merchant/subscription')">查看订阅状态</van-button>
        </section>

        <template v-else>
          <section class="state-card">
            <h2>扫码付款</h2>
            <p>请使用支付宝或微信扫描平台收款码，并按上方金额付款。付款后点「我已付款」，平台核对到账后开通；提交付款提醒不等于平台已确认到账。</p>
            <div class="qr-grid">
              <div v-for="item in qrItems" :key="item.key" class="qr-item">
                <strong>{{ item.label }}</strong>
                <img v-if="qrImage(item.value)" :src="qrImage(item.value)" :alt="item.label" />
                <span v-else>平台暂未配置此收款码</span>
              </div>
            </div>
          </section>

          <van-button v-if="!markedPaid" type="primary" round block :loading="markingPaid" @click="markPaid">
            我已付款，提交平台核对
          </van-button>
          <p v-else class="waiting-note" role="status">已提交付款提醒，正在等待平台核对到账；本页会自动刷新状态。</p>
          <van-button plain round block :loading="checking" @click="checkStatus">重新检查付款状态</van-button>
          <van-button plain round block @click="router.replace('/m/merchant/subscription')">稍后付款，返回订阅页</van-button>
        </template>
      </template>
    </main>
  </div>
</template>

<script setup>
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showFailToast, showSuccessToast } from 'vant'
import QRCode from 'qrcode'
import {
  fetchMerchantSubscription,
  fetchMerchantSubscriptionOrder,
  fetchMerchantSubscriptionOrders,
  markMerchantSubscriptionOrderPaid
} from '@/api/modules'

// Independent payment page for a subscription order (like the customer
// checkout page): creating an order navigates here instead of expanding
// a payment card below the plan list on the subscription page.
const route = useRoute()
const router = useRouter()
const orderNo = computed(() => String(route.query.order_no || ''))
const loading = ref(true)
const loadError = ref('')
const platformPayment = ref({})
const amountCents = ref(null)
const planName = ref('')
const markedPaid = ref(false)
const paid = ref(false)
const markingPaid = ref(false)
const checking = ref(false)
const qrData = ref({})
let pollTimer = null

const qrItems = computed(() => [
  { key: 'alipay', label: '支付宝收款码', value: platformPayment.value.platform_alipay_qr_code || '' },
  { key: 'wechat', label: '微信收款码', value: platformPayment.value.platform_wechat_qr_code || '' }
])
const formatMoney = (cents) => (Number(cents || 0) / 100).toFixed(2)
const qrImageUrl = (value) => {
  if (!value) return ''
  const text = String(value).trim()
  if (text.startsWith('data:image/')) return text
  if (/\.(png|jpe?g|webp|gif|svg)(\?.*)?$/i.test(text)) return text
  return ''
}
const qrImage = (value) => qrData.value[value] || qrImageUrl(value)

const buildQrs = async () => {
  const data = {}
  for (const item of qrItems.value) {
    if (item.value && !qrImageUrl(item.value)) {
      data[item.value] = await QRCode.toDataURL(String(item.value), { width: 220, margin: 2, errorCorrectionLevel: 'M' })
    }
  }
  qrData.value = data
}

const applyOrder = (order = {}) => {
  if (order.marked_paid) markedPaid.value = true
  if (order.paid && order.valid) paid.value = true
}

const checkStatus = async () => {
  if (!orderNo.value || checking.value) return
  checking.value = true
  try {
    const response = await fetchMerchantSubscriptionOrder(orderNo.value)
    applyOrder(response?.data || {})
    if (paid.value) {
      stopPolling()
      showSuccessToast('平台已确认订阅有效')
    }
  } catch {
    // Keep the pending state; never assume payment success on a failed read.
  } finally {
    checking.value = false
  }
}

const load = async () => {
  if (!orderNo.value) {
    loading.value = false
    loadError.value = '缺少付款单号，请从订阅页重新生成付款单。'
    return
  }
  loading.value = true
  loadError.value = ''
  try {
    const [subscriptionRes, orderRes, ordersRes] = await Promise.allSettled([
      fetchMerchantSubscription(),
      fetchMerchantSubscriptionOrder(orderNo.value),
      fetchMerchantSubscriptionOrders()
    ])
    if (subscriptionRes.status === 'fulfilled') {
      const payment = subscriptionRes.value?.data?.platform_payment
      platformPayment.value = payment && typeof payment === 'object' ? payment : {}
    }
    if (orderRes.status === 'fulfilled') applyOrder(orderRes.value?.data || {})
    if (ordersRes.status === 'fulfilled') {
      const list = Array.isArray(ordersRes.value?.data?.list) ? ordersRes.value.data.list : []
      const mine = list.find((item) => item.order_no === orderNo.value)
      if (mine) {
        amountCents.value = Number(mine.amount_cents || 0)
        planName.value = mine.plan_name || ''
        if (mine.marked_paid) markedPaid.value = true
        if (mine.status === 'paid') paid.value = true
      }
    }
    if (subscriptionRes.status === 'rejected' && orderRes.status === 'rejected') {
      loadError.value = '订阅服务暂时不可用，请稍后重试。'
      return
    }
    await buildQrs()
    if (!paid.value) startPolling()
  } finally {
    loading.value = false
  }
}

const markPaid = async () => {
  if (markingPaid.value) return
  markingPaid.value = true
  try {
    await markMerchantSubscriptionOrderPaid(orderNo.value)
    markedPaid.value = true
    showSuccessToast('已提交付款提醒；等待平台核对到账')
    await checkStatus()
  } catch (error) {
    showFailToast(error.response?.data?.message || '提交付款提醒失败')
  } finally {
    markingPaid.value = false
  }
}

const startPolling = () => {
  stopPolling()
  pollTimer = window.setInterval(checkStatus, 5000)
}
const stopPolling = () => {
  if (pollTimer) window.clearInterval(pollTimer)
  pollTimer = null
}

onMounted(load)
onUnmounted(stopPolling)
</script>

<style scoped>
.subscription-pay-page { min-height: 100vh; color: #18313c; background: #f4f7f8; }
.page-content { display: grid; gap: 14px; max-width: 580px; margin: 0 auto; padding: 14px 14px calc(92px + env(safe-area-inset-bottom)); }
.amount-card { display: grid; justify-items: center; gap: 8px; padding: 24px 20px; border-radius: 12px; color: #fff; background: #1d4ed8; text-align: center; }
.amount-card .eyebrow { color: #bfdbfe; font-size: 12px; font-weight: 800; letter-spacing: .12em; }
.amount-card strong { font-size: 36px; line-height: 1.1; font-variant-numeric: tabular-nums; }
.amount-card p { margin: 0; color: rgba(255,255,255,.86); font-size: 12px; word-break: break-all; }
.state-card { display: grid; gap: 12px; padding: 16px; border: 1px solid #e2ebec; border-radius: 12px; background: #fff; }
.state-card h2 { margin: 0; font-size: 17px; }
.state-card p { margin: 0; color: #6d8188; font-size: 13px; line-height: 1.65; }
.success-card { border-color: #cce8df; background: #f0faf6; }
.qr-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }
.qr-item { display: grid; justify-items: center; gap: 8px; min-height: 170px; padding: 12px 8px; border: 1px solid #e2e8f0; border-radius: 12px; color: #475569; font-size: 13px; text-align: center; }
.qr-item img { width: 140px; height: 140px; object-fit: contain; }
.qr-item span { align-self: center; color: #95a3a7; line-height: 1.5; }
.waiting-note { margin: 0; padding: 12px; border-radius: 10px; background: #fff9ec; color: #826021; font-size: 13px; line-height: 1.6; text-align: center; }
@media (max-width: 360px) { .qr-grid { grid-template-columns: 1fr; } }
</style>
