<template>
  <div class="customer-order-status">
    <van-nav-bar title="订单详情" left-arrow fixed placeholder @click-left="goBack" />

    <van-notice-bar v-if="isSyntheticPreview" type="warning" left-icon="info-o" :scrollable="false">
      合成演示数据 · 非真实交易
    </van-notice-bar>

    <div v-if="loading" class="loading-container">
      <van-loading type="spinner" size="32px">加载中...</van-loading>
    </div>

    <template v-else-if="order">
      <section class="compact-status-bar" :class="statusClass">
        <div class="status-main">
          <strong>{{ statusText }}</strong>
          <span>{{ storeTableText }}</span>
        </div>
        <div class="status-side">
          <strong>¥{{ formatPrice(payableAmount) }}</strong>
          <van-count-down
            v-if="isUnpaidCheckout && order.expire_time && !checkoutDeadlineReached"
            :time="getExpireTime()"
            format="剩余 mm:ss"
            @finish="onCountdownFinish"
          />
          <span v-else>{{ paymentStatusText }}</span>
        </div>
        <p>{{ statusDesc }}</p>
      </section>

      <!-- 收款证据三级：顾客标记 ≠ 商家确认 ≠ 渠道到账，平台不自动认定到账 -->
      <section v-if="payableAmount > 0" class="payment-evidence" aria-label="收款确认进度">
        <div :class="{ done: evidenceStep >= 1 }"><i>1</i><span>顾客标记付款</span></div>
        <div :class="{ done: evidenceStep >= 2 }"><i>2</i><span>商家人工确认</span></div>
        <div class="never"><i>3</i><span>渠道到账 · 平台不自动认定</span></div>
      </section>

      <section v-if="paymentMarkRejection" class="payment-rejection" role="alert">
        <strong>商家暂未核实到这笔付款，已退回核对</strong>
        <p>原因：{{ paymentMarkRejectReasonLabel(paymentMarkRejection.reason_code) }}<span v-if="paymentMarkRejection.reason_note">（{{ paymentMarkRejection.reason_note }}）</span></p>
        <p>这不是退款，订单仍在等待付款。如果你已经付过，请先核对付款账户、金额和收款人是否正确，不要重复付款，并联系门店核对；如果还没付或付错了，请在下方重新扫码付款后再次标记。</p>
      </section>

      <section v-if="canUseMerchantQr" class="payment-panel">
        <div class="payment-head">
          <div>
            <strong>商家收款码</strong>
            <span>长按识别 · 款项直接付给门店</span>
          </div>
          <b>¥{{ formatPrice(payableAmount) }}</b>
        </div>
        <div class="merchant-qr-options" :class="{ single: merchantPayOptions.length === 1 }">
          <div v-for="option in merchantPayOptions" :key="option.key" class="merchant-qr-option">
            <img
              :src="option.value"
              :alt="option.label"
              @pointerdown="armPaymentReturnPrompt"
              @touchstart.passive="armPaymentReturnPrompt"
              @contextmenu="armPaymentReturnPrompt"
              @click="armPaymentReturnPrompt"
            />
            <span>{{ option.label }}</span>
            <small v-if="paymentConfig?.account_name">{{ paymentConfig.account_name }}</small>
          </div>
        </div>
        <p v-if="paymentConfig?.account_name" class="payee-verify-note">
          付款前请核对收款人：<strong>{{ paymentConfig.account_name }}</strong>
          <span v-if="paymentConfig.account_type === 'personal'">（个人收款码）</span>
          <span v-else-if="paymentConfig.account_type === 'merchant'">（商户收款码）</span>
          ，与门店不一致时不要付款，先联系门店确认。
        </p>
        <p class="manual-payment-note">平台不代收，返回本页不代表已付款。付完后点底部按钮，商家核对实际到账后才会确认收款。</p>
      </section>

      <section v-else-if="showMerchantQrMissing" class="payment-panel payment-missing">
        <strong>商家收款码未配置或未审核</strong>
        <p>请联系门店或到店付款；不要使用平台支付入口。商家确认前，本单不会计为已收款。</p>
      </section>

      <section v-else-if="canInitiatePayment" class="payment-panel payment-compact">
        <div>
          <strong>待支付 ¥{{ formatPrice(payableAmount) }}</strong>
          <span>请在倒计时结束前完成支付</span>
        </div>
      </section>

      <section class="order-section">
        <div class="section-head">
          <strong>{{ order.store_name || '门店订单' }}</strong>
          <span>{{ totalQuantity }} 件</span>
        </div>
        <div v-for="item in order.items" :key="item.product_id || item.product_name" class="item-row">
          <div>
            <strong>{{ item.product_name }}</strong>
            <span>{{ orderItemLabel(item) }}</span>
          </div>
          <b>¥{{ formatPrice(item.price * item.quantity) }}</b>
        </div>
        <div class="fee-row"><span>商品金额</span><span>¥{{ formatPrice(order.subtotal_amount ?? order.amount ?? payableAmount) }}</span></div>
        <div v-if="Number(order.discount_amount || 0) > 0" class="fee-row discount"><span>优惠抵扣</span><span>-¥{{ formatPrice(order.discount_amount) }}</span></div>
        <div class="fee-row total"><span>{{ isConfirmedPaid ? '实付金额' : '应付金额' }}</span><strong>¥{{ formatPrice(payableAmount) }}</strong></div>
      </section>

      <OrderExperienceShare
        v-if="showLocalExperience && experienceItems.length"
        :key="order.order_no"
        :store-id="Number(order.store_id)"
        :items="experienceItems"
        :order-details="experienceOrderDetails"
        @availability="localExperienceAvailable = $event"
      />
      <section v-if="showPartnerFeedbackEntry" class="partner-feedback-entry">
        <strong>分享本次消费体验</strong>
        <van-button size="small" type="primary" plain :disabled="partnerFeedbackNavigating" @click="openPartnerFeedback">去分享</van-button>
      </section>

      <van-collapse v-model="expandedSections" class="detail-collapse">
        <van-collapse-item title="订单信息" name="order">
          <div class="detail-row">
            <span>订单号</span>
            <span class="detail-value">{{ truncatedOrderNo(order.order_no) }}</span>
            <van-button size="mini" plain type="primary" @click="copyOrderNo">复制链接</van-button>
          </div>
          <div class="detail-row"><span>下单时间</span><span>{{ formatTime(order.created_at) }}</span></div>
          <div class="detail-row"><span>收款状态</span><span>{{ paymentStatusText }}</span></div>
          <div v-if="order.paid_at" class="detail-row"><span>确认收款时间</span><span>{{ formatTime(order.paid_at) }}</span></div>
          <div v-if="order.customer_note || order.remark" class="detail-row"><span>备注</span><span>{{ order.customer_note || order.remark }}</span></div>
          <div v-if="contactPhone" class="detail-row">
            <span>门店电话</span><span>{{ contactPhone }}</span>
            <a :href="`tel:${contactPhone}`">拨打</a>
          </div>
        </van-collapse-item>
        <van-collapse-item title="订单进度" name="progress">
          <div v-for="step in progressSteps" :key="step.key" class="progress-row" :class="{ done: step.done, active: step.active }">
            <i></i><span>{{ step.title }}</span><small>{{ step.time }}</small>
          </div>
        </van-collapse-item>
      </van-collapse>

      <!-- 堂食售后弱化：底部小字入口只联系商家协商，不提供退款申请表单，避免引导/误触。 -->
      <section v-if="refundRequest.status !== 'none' || refundRequest.can_request" class="after-sales-entry" aria-label="订单售后">
        <div v-if="refundRequest.status !== 'none'" class="after-sales-status">
          <span>{{ refundRequestTitle }}</span>
          <p>{{ refundRequestDesc }}</p>
        </div>
        <button v-if="refundRequest.can_request" type="button" @click="openAfterSalesContact">申请售后</button>
      </section>
    </template>

    <van-empty v-else-if="loadError" description="订单加载失败">
      <van-button size="small" type="primary" @click="loadOrderData()">重试</van-button>
    </van-empty>
    <van-empty v-else description="订单不存在或链接已失效">
      <van-button size="small" type="primary" plain @click="goBack">返回</van-button>
    </van-empty>

    <section v-if="canCancelOrder" class="cancel-order-row"><span>暂不付款可取消，优惠券和桌台占用会释放。</span><van-button size="small" plain type="danger" :loading="cancelling" @click="cancelOrder">取消订单</van-button></section>
    <p v-else-if="order?.status === 'payment_confirming'" class="cancel-hint">已标记付款，不能直接取消；如需取消请联系商家核对。</p>
    <van-dialog v-model:show="showAfterSalesContact" title="联系商家处理售后" show-cancel-button cancel-button-text="关闭" :show-confirm-button="false">
      <div class="after-sales-contact">
        <p>堂食订单如有问题，请直接联系门店协商处理。如需退款，由商家确认后线下或按原付款方式处理。</p>
        <div v-if="contactPhone" class="after-sales-contact-row">
          <span>门店电话 {{ contactPhone }}</span>
          <a :href="`tel:${contactPhone}`">拨打</a>
        </div>
        <p v-if="afterSalesWechatLoading" class="after-sales-contact-note">正在查看门店微信入口…</p>
        <template v-else-if="afterSalesWechat">
          <div v-if="afterSalesWechat.text" class="after-sales-contact-row">
            <span>门店微信 {{ afterSalesWechat.text }}</span>
            <button type="button" @click="copyAfterSalesWechat">复制微信号</button>
          </div>
          <img v-if="afterSalesWechat.image_url" class="after-sales-wechat-qr" :src="afterSalesWechat.image_url" alt="门店微信二维码，长按识别添加" />
          <a v-if="afterSalesWechat.url" class="after-sales-wechat-link" :href="afterSalesWechat.url" target="_blank" rel="noopener noreferrer">打开加微信入口</a>
        </template>
        <p v-else-if="afterSalesWechatLoaded" class="after-sales-contact-note">商家未配置微信入口，可电话联系或到店处理。</p>
      </div>
    </van-dialog>
    <footer v-if="order" class="bottom-actions">
      <van-button v-if="secondaryAction" plain @click="runSecondaryAction">{{ secondaryAction.label }}</van-button>
      <van-button
        type="primary"
        :loading="paying"
        :disabled="primaryAction.disabled"
        @click="runPrimaryAction"
      >{{ primaryAction.label }}</van-button>
    </footer>
  </div>
</template>

<script setup>
import { ref, computed, onMounted, onUnmounted, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast, showConfirmDialog } from 'vant'
import { cancelCustomerOrder, fetchCustomerOrder, fetchPublicExperienceShare, issuePartnerFeedbackTicket, markCustomerOrderPaid, retryCustomerOrderPayment } from '@/api/modules'
import { captureCustomerOrderAccessToken, getCustomerOrderAccessToken, mobileCustomerOrderAccessPath } from '@/utils/customerOrderAccess'
import { isCustomerOrderPaid } from '@/utils/mobileCustomerOrder'
import { customerOrderPollIntervalMs, isCustomerOrderStatusPollable } from '@/utils/customerOrderPolling'
import { isCheckoutDeadlineReached, isUnpaidCheckoutOrder, remainingCheckoutTime } from '@/utils/customerOrderExpiry'
import { isMerchantQrPayableOrder, merchantQrPaymentState, shouldPromptMerchantQrPaymentReturn, truncatedOrderNo } from '@/utils/customerOrderPayment'
import { readTableAccess } from '@/utils/tableCustomer'
import { createPartnerFeedbackNavigator, shouldShowPartnerFeedbackEntry, shouldShowPartnerEntryWithLocal } from '@/utils/partnerFeedbackEntry'
import { paymentMarkRejectReasonLabel } from '@/utils/merchantConfirmPayment'
import OrderExperienceShare from '@/components/OrderExperienceShare.vue'
import { orderPaymentSatisfied } from '@/utils/partnerFeedbackEntry'

const route = useRoute()
const router = useRouter()
const orderNo = computed(() => route.params.orderNo)
const isSyntheticPreview = computed(() => import.meta.env.DEV && route.query.synthetic === '1')

const loading = ref(true)
const loadError = ref(false)
const order = ref(null)
const paying = ref(false)
const cancelling = ref(false)
const showAfterSalesContact = ref(false)
const afterSalesWechat = ref(null)
const afterSalesWechatLoaded = ref(false)
const afterSalesWechatLoading = ref(false)
const paymentConfig = ref({})
const checkoutExpiredLocally = ref(false)
const expandedSections = ref([])
const paymentReturnArmed = ref(false)
const paymentReturnPrompting = ref(false)
let pollTimer = null
let pollAttempts = 0
let orderRequestSeq = 0

const payableAmount = computed(() => Number(order.value?.total_amount ?? order.value?.amount ?? 0))
const paymentMarkRejection = computed(() => order.value?.payment_mark_rejection || null)
const totalQuantity = computed(() => (order.value?.items || []).reduce((sum, item) => sum + Number(item.quantity || 0), 0))
// 1=顾客已标记付款待商家核对，2=商家已人工确认收款；渠道到账平台不自动认定，永不点亮第 3 级。
const evidenceStep = computed(() => {
  if (order.value?.paid_at) return 2
  if (order.value?.status === 'payment_confirming') return 1
  return 0
})
const isConfirmedPaid = computed(() => isCustomerOrderPaid(order.value) && payableAmount.value > 0)
const showLocalExperience = computed(() => order.value?.status === 'completed' && orderPaymentSatisfied(order.value) && Number(order.value?.store_id) > 0)
const experienceItems = computed(() => (order.value?.items || [])
  .filter(item => item.product_name)
  .map(item => ({
    name: item.product_name, quantity: Number(item.quantity) || 1,
    unitPriceCents: item.unit_price ?? item.price,
    amountCents: item.amount,
  })))
const experienceOrderDetails = computed(() => ({
  orderedAt: order.value?.created_at,
  totalCents: order.value?.total_amount ?? order.value?.amount,
}))
const isUnpaidCheckout = computed(() => isUnpaidCheckoutOrder(order.value))
const checkoutDeadlineReached = computed(() => isUnpaidCheckout.value && (checkoutExpiredLocally.value || isCheckoutDeadlineReached(order.value)))
const isTableOrder = computed(() => Number(order.value?.table_no || 0) > 0)
const tableAccess = computed(() => isTableOrder.value
  ? readTableAccess(window.sessionStorage, order.value?.store_id, order.value?.table_no)
  : null)
const contactPhone = computed(() => order.value?.store?.contact_phone || paymentConfig.value?.contact_phone || '')
const storeTableText = computed(() => [
  order.value?.store_name,
  isTableOrder.value ? (order.value.table_label || `${order.value.table_no}号桌`) : ''
].filter(Boolean).join(' · ') || '门店订单')
const paymentStatusText = computed(() => checkoutDeadlineReached.value
  ? '支付时间已到'
  : merchantQrPaymentState(order.value))
const merchantPayOptions = computed(() => {
  const options = []
  if (paymentConfig.value?.wechat_qr_code) options.push({ key: 'wechat', label: '微信收款码', value: paymentConfig.value.wechat_qr_code })
  if (paymentConfig.value?.alipay_qr_code) options.push({ key: 'alipay', label: '支付宝收款码', value: paymentConfig.value.alipay_qr_code })
  return options
})
const canUseMerchantQr = computed(() => !checkoutDeadlineReached.value && isMerchantQrPayableOrder(order.value, merchantPayOptions.value.length))
const showMerchantQrMissing = computed(() => {
  if (payableAmount.value <= 0 || order.value?.paid_at || merchantPayOptions.value.length > 0) return false
  if (['submitted', 'preparing'].includes(order.value?.status)) return true
  return order.value?.status === 'pending' && order.value?.payment_channel === 'merchant_qr'
})
const canInitiatePayment = computed(() => isUnpaidCheckout.value && !checkoutDeadlineReached.value && !isTableOrder.value)
const refundRequest = computed(() => order.value?.refund_request || { status: 'none', can_request: false })
const refundRequestTitle = computed(() => ({
  pending: '退款申请待商家处理', processing: '退款处理中', recorded: '退款已登记', rejected: '退款申请已被商家拒绝'
}[refundRequest.value.status] || '申请售后'))
const refundRequestDesc = computed(() => {
  const r = refundRequest.value
  if (r.status === 'pending') return `已申请 ¥${formatPrice(r.amount_cents)}，原因：${r.reason || '-'}。申请不代表已退款，请等待商家处理。`
  if (r.status === 'processing') return '商家已开始处理退款，结果以实际到账或商家线下处理为准。'
  if (r.status === 'recorded') return '商家已登记退款处理，如未收到请联系门店核对。'
  if (r.status === 'rejected') return `商家拒绝原因：${r.handle_note || '-'}。订单与支付状态不变，如有异议请联系门店。`
  return '如有问题请联系门店协商处理。'
})
const canCancelOrder = computed(() => ['pending','failed'].includes(order.value?.status) && !order.value?.paid_at && !checkoutDeadlineReached.value)
// Build-time configured partner entry; unset/invalid URL hides it (default off).
const partnerFeedbackUrl = import.meta.env.VITE_PARTNER_FEEDBACK_URL
// null = local share availability not known yet; true = store enabled
// self-built share (partner card hidden); false = not enabled.
const localExperienceAvailable = ref(null)
const showPartnerFeedbackEntry = computed(() => shouldShowPartnerEntryWithLocal(
  shouldShowPartnerFeedbackEntry(order.value, partnerFeedbackUrl),
  showLocalExperience.value && experienceItems.value.length > 0,
  localExperienceAvailable.value,
))
const partnerFeedbackNavigating = ref(false)
const partnerFeedbackNavigator = createPartnerFeedbackNavigator({
  url: partnerFeedbackUrl,
  navigate: (url) => { window.location.href = url }
})
async function openPartnerFeedback() {
  if (partnerFeedbackNavigating.value) return
  partnerFeedbackNavigating.value = true
  try {
    const res = await issuePartnerFeedbackTicket(order.value.order_no)
    const ticket = res?.data?.ticket || res?.ticket
    if (!ticket || !partnerFeedbackNavigator.open(ticket)) throw new Error('ticket missing')
  } catch {
    partnerFeedbackNavigating.value = false
    showFailToast('暂时无法打开分享页，请稍后再试')
  }
}

const statusClass = computed(() => {
  if (checkoutDeadlineReached.value || order.value?.expired_unpaid) return 'is-closed'
  if (['pending', 'failed', 'payment_confirming'].includes(order.value?.status)) return 'is-waiting'
  if (['submitted', 'preparing', 'received', 'accepted', 'ready'].includes(order.value?.status)) return 'is-processing'
  return 'is-done'
})
const statusText = computed(() => {
  if (order.value?.expired_unpaid) return '订单已过期'
  if (checkoutDeadlineReached.value) return '支付时间已到'
  const textMap = {
    pending: '待付款',
    failed: '支付未完成',
    submitted: payableAmount.value <= 0 ? '已提交 · 无需付款' : '已提交 · 待付款',
    preparing: order.value?.paid_at ? '商家处理中' : '商家处理中 · 待付款',
    payment_confirming: '待商家核对收款',
    paid: '商家已确认收款',
    received: '已确认收款 · 待接单',
    accepted: '商家已接单',
    ready: '待取餐',
    completed: '已完成',
    cancelled: '已取消',
    closed: '已关闭',
    refunded: '已退款'
  }
  return textMap[order.value?.status] || '订单处理中'
})
const statusDesc = computed(() => {
  if (order.value?.expired_unpaid) return '超过10分钟未付款，订单已关闭；如仍需购买请重新下单。'
  if (checkoutDeadlineReached.value) return '正在同步关闭状态，请勿再次付款。'
  if (canUseMerchantQr.value) return '长按商家收款码付款，付完后通知商家核对。'
  if (showMerchantQrMissing.value) return '收款码不可用，请联系门店或到店付款。'
  if (order.value?.status === 'payment_confirming') return '已通知商家核对，请勿重复付款。'
  if (isConfirmedPaid.value) return '商家已确认收款，可继续加菜或返回门店。'
  if (['submitted', 'preparing'].includes(order.value?.status)) return '订单已提交给商家，收款状态以商家核对为准。'
  return '订单状态会自动刷新。'
})
const progressSteps = computed(() => {
  const rank = { pending: 1, failed: 1, submitted: 2, payment_confirming: 2, received: 3, accepted: 3, preparing: 3, ready: 3, completed: 4, closed: 4, cancelled: 4 }
  const current = rank[order.value?.status] || 1
  return [
    { key: 'created', title: '订单创建', time: formatTime(order.value?.created_at), done: current >= 1, active: current === 1 },
    { key: 'payment', title: order.value?.status === 'payment_confirming' ? '待商家核对收款' : '付款/核对', time: order.value?.paid_at ? formatTime(order.value.paid_at) : '-', done: current >= 2, active: current === 2 },
    { key: 'processing', title: '商家处理', time: '-', done: current >= 3, active: current === 3 },
    { key: 'completed', title: ['closed', 'cancelled'].includes(order.value?.status) ? '订单关闭' : '订单完成', time: '-', done: current >= 4, active: current === 4 }
  ]
})
const primaryAction = computed(() => {
  if (canUseMerchantQr.value) return { key: 'mark_paid', label: '我已付款，通知商家核对' }
  if (canInitiatePayment.value) return { key: 'pay', label: order.value?.status === 'failed' ? '重新支付' : '继续支付' }
  if (order.value?.status === 'payment_confirming') return { key: 'refresh', label: '刷新核对状态' }
  if (order.value?.status === 'completed' && tableAccess.value) return { key: 'add_dishes', label: '继续加菜' }
  if (checkoutDeadlineReached.value) return { key: 'refresh', label: '刷新订单状态' }
  return { key: 'store', label: order.value?.status === 'completed' ? '再来一单' : '返回门店' }
})
const secondaryAction = computed(() => {
  if (canUseMerchantQr.value || canInitiatePayment.value) {
    return tableAccess.value
      ? { key: 'add_dishes', label: '返回继续加菜' }
      : { key: 'store', label: '返回门店' }
  }
  if (primaryAction.value.key !== 'store' && contactPhone.value) return { key: 'call', label: '联系门店' }
  if (primaryAction.value.key !== 'store') return { key: 'store', label: '返回门店' }
  return contactPhone.value ? { key: 'call', label: '联系门店' } : null
})

function formatPrice(price) { return (Number(price ?? 0) / 100).toFixed(2) }
function orderItemLabel(item) {
  const details = []
  if (item.specification) details.push(item.specification)
  details.push(`¥${formatPrice(item.price)} × ${item.quantity}${item.sales_unit || ''}`)
  return details.join(' · ')
}
function formatTime(time) { return time ? new Date(time).toLocaleString('zh-CN', { hour12: false }) : '-' }
function getExpireTime() { return remainingCheckoutTime(order.value) ?? 0 }

function copyOrderNo() {
  const accessToken = getCustomerOrderAccessToken(order.value?.order_no)
  if (!accessToken) return showToast('缺少订单访问凭证，无法生成安全链接')
  const secureLink = `${window.location.origin}${mobileCustomerOrderAccessPath(order.value.order_no, accessToken)}`
  navigator.clipboard.writeText(secureLink)
    .then(() => showToast('安全订单链接已复制，请勿公开分享'))
    .catch(() => showToast('复制失败'))
}
function goBack() {
  if (order.value?.store_id) router.replace(`/m/store/${order.value.store_id}`)
  else router.back()
}
function onCountdownFinish() {
  checkoutExpiredLocally.value = true
  showToast('支付时间已到，正在同步订单状态')
  loadOrderData({ silent: true })
}

async function loadOrderData({ silent = false } = {}) {
  const requestSeq = ++orderRequestSeq
  const requestedOrderNo = orderNo.value
  if (!order.value) loading.value = true
  loadError.value = false
  try {
    const accessToken = getCustomerOrderAccessToken(requestedOrderNo)
    if (!accessToken) {
      if (requestSeq !== orderRequestSeq) return false
      order.value = null
      showToast('订单链接缺少访问凭证，旧的仅含订单号链接已停用')
      return false
    }
    const res = await fetchCustomerOrder(requestedOrderNo)
    if (requestSeq !== orderRequestSeq || requestedOrderNo !== orderNo.value) return false
    order.value = res.data.order || res.data
    paymentConfig.value = res.data.payment_config || {}
    if (!isCustomerOrderStatusPollable(order.value?.status)) stopPolling()
    return true
  } catch (e) {
    if (requestSeq !== orderRequestSeq) return false
    console.error('加载订单失败:', e)
    if (!order.value && e.response?.status !== 404) loadError.value = true
    if (!silent) showToast(e.response?.status === 404 ? '订单不存在或访问凭证无效' : '加载失败')
    return false
  } finally {
    if (requestSeq === orderRequestSeq) loading.value = false
  }
}

function scheduleNextPoll() {
  if (pollTimer || document.visibilityState !== 'visible' || !isCustomerOrderStatusPollable(order.value?.status)) return
  pollTimer = setTimeout(async () => {
    pollTimer = null
    if (document.visibilityState !== 'visible' || !isCustomerOrderStatusPollable(order.value?.status)) return stopPolling()
    pollAttempts += 1
    await loadOrderData({ silent: true })
    scheduleNextPoll()
  }, customerOrderPollIntervalMs(pollAttempts))
}
function startPolling(resetAttempts = true) {
  stopPolling(false)
  if (resetAttempts) pollAttempts = 0
  scheduleNextPoll()
}
function stopPolling(resetAttempts = true) {
  if (pollTimer) clearTimeout(pollTimer)
  pollTimer = null
  if (resetAttempts) pollAttempts = 0
}

function paymentReturnStorageKey() { return `merchant-qr-viewed:${orderNo.value || ''}` }
function armPaymentReturnPrompt() {
  if (!canUseMerchantQr.value) return
  paymentReturnArmed.value = true
  try { window.sessionStorage.setItem(paymentReturnStorageKey(), String(Date.now())) } catch {}
}
function clearPaymentReturnPrompt() {
  paymentReturnArmed.value = false
  try { window.sessionStorage.removeItem(paymentReturnStorageKey()) } catch {}
}
function restorePaymentReturnPrompt() {
  try { paymentReturnArmed.value = Boolean(window.sessionStorage.getItem(paymentReturnStorageKey())) } catch { paymentReturnArmed.value = false }
}
async function maybePromptPaymentReturn() {
  if (!shouldPromptMerchantQrPaymentReturn({
    armed: paymentReturnArmed.value,
    order: order.value,
    merchantQrCount: merchantPayOptions.value.length,
    deadlineReached: checkoutDeadlineReached.value,
    prompting: paymentReturnPrompting.value
  })) return
  paymentReturnPrompting.value = true
  clearPaymentReturnPrompt()
  try {
    await showConfirmDialog({
      title: '已完成付款？',
      message: `平台无法自动识别商家收款码到账。确认已付 ¥${formatPrice(payableAmount.value)} 后，才会通知商家核对。`,
      confirmButtonText: '已付款，通知商家',
      cancelButtonText: '还没付款'
    })
    await markPaid({ skipConfirm: true })
  } catch {
    showToast('订单仍为待付款，可继续付款')
  } finally {
    paymentReturnPrompting.value = false
  }
}
async function refreshAfterReturn() {
  if (!isCustomerOrderStatusPollable(order.value?.status) && !paymentReturnArmed.value) return
  const loaded = await loadOrderData({ silent: true })
  if (loaded) await maybePromptPaymentReturn()
  scheduleNextPoll()
}
async function onVisibilityChange() {
  if (document.visibilityState !== 'visible') return stopPolling(false)
  await refreshAfterReturn()
}
async function onPageShow() { partnerFeedbackNavigating.value = false; await refreshAfterReturn() }

async function handlePayment() {
  if (!orderNo.value || !canInitiatePayment.value || paying.value) return
  paying.value = true
  try {
    const res = await retryCustomerOrderPayment(orderNo.value, { pay_mode: 'page' })
    order.value = res.data.order || order.value
    const payment = res.data.payment || {}
    const paymentUrl = payment.payment_url || payment.payment_form || payment.form
    if (!paymentUrl) return showFailToast('支付渠道未返回有效付款入口；订单仍未确认收款')
    if (paymentUrl.trim().startsWith('<form')) {
      document.open(); document.write(paymentUrl); document.close(); document.querySelector('form')?.submit()
    } else window.location.href = paymentUrl
  } catch (e) {
    showFailToast(e.response?.data?.message || '发起支付失败，订单仍未确认收款')
  } finally { paying.value = false }
}

async function markPaid({ skipConfirm = false } = {}) {
  if (!canUseMerchantQr.value || paying.value) return
  if (!skipConfirm) {
    try {
      await showConfirmDialog({
        title: '已完成付款？',
        message: `请确认已向商家付款 ¥${formatPrice(payableAmount.value)}。提交后仅通知商家核对，平台不会自动认定到账。`,
        confirmButtonText: '已付款，通知商家',
        cancelButtonText: '还没付款'
      })
    } catch { return }
  }
  paying.value = true
  try {
    const res = await markCustomerOrderPaid(orderNo.value)
    order.value = res.data.order || order.value
    paymentConfig.value = res.data.payment_config || paymentConfig.value
    clearPaymentReturnPrompt()
    showSuccessToast('已通知商家核对，确认前请勿重复付款')
    startPolling()
  } catch (e) {
    showFailToast(e.response?.data?.message || '通知商家失败')
  } finally { paying.value = false }
}

async function cancelOrder() {
  if (!canCancelOrder.value || cancelling.value) return
  try { await showConfirmDialog({ title: '取消订单？', message: '仅未付款订单可取消。取消后锁定优惠券和桌台占用会释放。', confirmButtonText: '确认取消', cancelButtonText: '暂不取消' }) } catch { return }
  cancelling.value = true
  try { const res = await cancelCustomerOrder(orderNo.value); order.value = res.data.order || order.value; clearPaymentReturnPrompt(); stopPolling(); showSuccessToast('订单已取消') }
  catch (e) { showFailToast(e.response?.data?.message || '取消失败，请联系商家'); await loadOrderData({ silent: true }) }
  finally { cancelling.value = false }
}
async function openAfterSalesContact() {
  showAfterSalesContact.value = true
  if (afterSalesWechatLoaded.value || afterSalesWechatLoading.value || !order.value?.store_id) return
  afterSalesWechatLoading.value = true
  try {
    const res = await fetchPublicExperienceShare(Number(order.value.store_id))
    const entries = res?.data?.entries || res?.entries || []
    afterSalesWechat.value = entries.find(entry => entry?.key === 'wechat') || null
  } catch {
    // 种草卡未开启/未配置微信时只保留电话与到店处理，不报错打扰顾客。
    afterSalesWechat.value = null
  } finally {
    afterSalesWechatLoading.value = false
    afterSalesWechatLoaded.value = true
  }
}
async function copyAfterSalesWechat() {
  const text = afterSalesWechat.value?.text || ''
  if (!text) return
  try {
    if (window.isSecureContext && navigator.clipboard?.writeText) await navigator.clipboard.writeText(text)
    else {
      const el = document.createElement('textarea')
      el.value = text; document.body.appendChild(el); el.select()
      const ok = document.execCommand('copy'); el.remove()
      if (!ok) throw new Error('copy unavailable')
    }
    showToast('微信号已复制，去微信搜索添加即可')
  } catch { showToast(`复制失败，请长按手动复制：${text}`) }
}
function continueAddDishes() {
  if (!tableAccess.value) return viewStore()
  router.push({ path: `/m/store/${tableAccess.value.storeId}`, query: { table_no: tableAccess.value.tableNo, table_code: tableAccess.value.tableCode } })
}
function viewStore() { if (order.value?.store_id) router.push(`/m/store/${order.value.store_id}`) }
function callStore() { if (contactPhone.value) window.location.href = `tel:${contactPhone.value}` }
async function runPrimaryAction() {
  if (primaryAction.value.key === 'mark_paid') return markPaid()
  if (primaryAction.value.key === 'pay') return handlePayment()
  if (primaryAction.value.key === 'refresh') return loadOrderData()
  if (primaryAction.value.key === 'add_dishes') return continueAddDishes()
  return viewStore()
}
function runSecondaryAction() {
  if (secondaryAction.value?.key === 'add_dishes') return continueAddDishes()
  if (secondaryAction.value?.key === 'call') return callStore()
  return viewStore()
}

function removeAccessTokenFromRoute() {
  if (!Object.prototype.hasOwnProperty.call(route.query, 'access_token')) return
  const query = { ...route.query }; delete query.access_token
  router.replace({ path: route.path, query, hash: route.hash }).catch(() => {})
}
async function initializeOrder() {
  stopPolling()
  order.value = null
  paymentConfig.value = {}
  paying.value = false
  checkoutExpiredLocally.value = false
  expandedSections.value = []
  showAfterSalesContact.value = false
  afterSalesWechat.value = null
  afterSalesWechatLoaded.value = false
  restorePaymentReturnPrompt()
  const accessToken = captureCustomerOrderAccessToken(orderNo.value, route)
  if (!accessToken) return loadOrderData()
  removeAccessTokenFromRoute()
  await loadOrderData()
  startPolling()
  await maybePromptPaymentReturn()
}

watch(orderNo, (next, prev) => { if (next && next !== prev) initializeOrder() })
onMounted(async () => {
  document.addEventListener('visibilitychange', onVisibilityChange)
  window.addEventListener('pageshow', onPageShow)
  await initializeOrder()
})
onUnmounted(() => {
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.removeEventListener('pageshow', onPageShow)
  stopPolling()
})
</script>

<style scoped>
.cancel-order-row{display:flex;align-items:center;justify-content:space-between;gap: 12px;margin-top: 12px;padding: 12px 12px;border-radius: 12px;background:var(--sq-card-bg);color:var(--sq-text-secondary);font-size: 12px}.cancel-hint{margin: 12px 4px 0;color:var(--sq-warning);font-size: 12px}
.customer-order-status { min-height: 100dvh; background: var(--sq-page-bg); padding: 8px 12px calc(80px + env(safe-area-inset-bottom)); color: var(--sq-text); box-sizing: border-box; }
.loading-container { display: flex; align-items: center; justify-content: center; min-height: 50vh; }
.compact-status-bar { padding: 12px 12px; border: 1px solid var(--sq-border); border-left: 4px solid var(--sq-primary); border-radius: var(--sq-radius-control); color: var(--sq-text); background: var(--sq-card-bg); }
.compact-status-bar.is-waiting { border-left-color: var(--sq-warning); }
.compact-status-bar.is-processing { border-left-color: var(--sq-success); }
.compact-status-bar.is-closed { border-left-color: var(--sq-text-weak); }
.payment-evidence { display: grid; grid-template-columns: 1fr 1fr 1.35fr; gap: 8px; margin-top: 8px; }
.payment-evidence div { display: flex; align-items: center; gap: 8px; padding: 8px; border-radius: var(--sq-radius-control); background: var(--sq-card-bg); border: 1px solid var(--sq-border); color: var(--sq-text-weak); font-size: 12px; line-height: 1.35; }
.payment-evidence i { flex: none; width: 18px; height: 18px; border-radius: 50%; background: var(--sq-border); color: var(--sq-text-secondary); font-style: normal; font-size: 12px; display: flex; align-items: center; justify-content: center; }
.payment-evidence div.done { color: var(--sq-price); border-color: var(--sq-soft-blue-border); background: var(--sq-soft-blue-bg); font-weight: 600; }
.payment-evidence div.done i { background: var(--sq-primary); color: var(--sq-card-bg); }
.status-main, .status-side, .payment-head, .section-head, .item-row, .fee-row, .detail-row { display: flex; align-items: center; gap: 12px; }
.status-main { justify-content: space-between; }
.status-main strong { font-size: 20px; }
.status-main span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 14px; color: var(--sq-text-secondary); }
.status-side { justify-content: space-between; margin-top: 4px; font-size: 14px; }
.status-side strong { font-size: 20px; font-variant-numeric: tabular-nums; }
.status-side :deep(.van-count-down) { color: var(--sq-warning); font-weight: 600; font-size: 14px; font-variant-numeric: tabular-nums; }
.status-side span { color: var(--sq-text-secondary); font-size: 14px; }
.compact-status-bar p { margin: 4px 0 0; font-size: 14px; line-height: 1.45; color: var(--sq-text-secondary); }
.payment-panel, .order-section { margin-top: 8px; padding: 12px 12px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); background: var(--sq-card-bg); }
.payment-head { justify-content: space-between; }
.payment-head strong { display: block; font-size: 17px; }
.payment-head span, .payment-compact span { display: block; margin-top: 4px; color: var(--sq-text-secondary); font-size: 12px; }
.payment-head b { color: var(--sq-price); font-size: 20px; font-variant-numeric: tabular-nums; }
.merchant-qr-options { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin-top: 12px; }
.merchant-qr-options.single { grid-template-columns: minmax(0, 220px); justify-content: center; }
.merchant-qr-option { text-align: center; color: var(--sq-text-secondary); font-size: 14px; }
.merchant-qr-option small { display:block; margin-top: 4px; color:var(--sq-warning); font-size: 12px; }
.merchant-qr-option img { display: block; width: 100%; aspect-ratio: 1; object-fit: contain; border: 1px solid var(--sq-border); border-radius: 8px; background: var(--sq-card-bg); }
.merchant-qr-option span { display: block; margin-top: 4px; }
.manual-payment-note, .payment-missing p { margin: 8px 0 0; color: var(--sq-warning-strong); font-size: 12px; line-height: 1.5; }
.payment-missing strong { color: var(--sq-warning-strong); }
.payment-compact { display: flex; justify-content: space-between; }
.section-head { justify-content: space-between; padding-bottom: 8px; border-bottom: 1px solid var(--sq-border-soft); }
.section-head span { color: var(--sq-text-secondary); font-size: 14px; }
.item-row { justify-content: space-between; padding: 8px 0; border-bottom: 1px solid var(--sq-border-soft); }
.item-row div { min-width: 0; }
.item-row strong, .item-row span { display: block; }
.item-row strong { font-size: 15px; }
.item-row span { margin-top: 4px; color: var(--sq-text-secondary); font-size: 12px; }
.item-row b, .fee-row { font-variant-numeric: tabular-nums; }
.fee-row { justify-content: space-between; padding-top: 8px; color: var(--sq-text-secondary); font-size: 14px; }
.fee-row.discount { color: var(--sq-success); }
.fee-row.total { margin-top: 4px; padding-top: 8px; border-top: 1px solid var(--sq-border-soft); color: var(--sq-text); font-size: 15px; }
.fee-row.total strong { color: var(--sq-price); font-size: 20px; }
.after-sales-entry{margin-top:16px;padding:8px 0 0;text-align:center;color:var(--sq-text-weak);font-size:12px}.after-sales-entry button{min-height:44px;padding:8px 12px;border:0;background:transparent;color:var(--sq-text-weak);font:inherit;text-decoration:underline;text-underline-offset:4px;cursor:pointer}.after-sales-entry button:disabled{color:var(--sq-disabled);cursor:default}.after-sales-status span{color:var(--sq-text-secondary)}.after-sales-status p{margin:4px 0 0;line-height:1.5}.after-sales-contact{padding:12px 16px;color:var(--sq-text-secondary);font-size:14px;line-height:1.6}.after-sales-contact p{margin:0 0 8px}.after-sales-contact-row{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:8px 0}.after-sales-contact-row a,.after-sales-contact-row button,.after-sales-wechat-link{color:var(--sq-primary);font:inherit}.after-sales-contact-row button{min-height:44px;padding:8px;border:0;background:transparent;cursor:pointer}.after-sales-contact-note{color:var(--sq-text-weak);font-size:12px}.after-sales-wechat-qr{display:block;width:min(220px,100%);margin:8px auto;border:1px solid var(--sq-border);border-radius:8px}.after-sales-wechat-link{display:inline-flex;align-items:center;min-height:44px}
.partner-feedback-entry { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-top: 8px; padding: 12px 16px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); background: var(--sq-card-bg); }
.partner-feedback-entry .van-button { min-height: 44px; min-width: 76px; border-radius: var(--sq-radius-control); }
.partner-feedback-entry strong { font-size: 17px; color: var(--sq-text); }
.detail-collapse { margin-top: 8px; border: 1px solid var(--sq-border); border-radius: var(--sq-radius-control); overflow: hidden; }
.detail-row { justify-content: space-between; padding: 8px 0; font-size: 14px; }
.detail-row > span:first-child { color: var(--sq-text-secondary); }
.detail-value { font-family: monospace; }
.detail-row a { color: var(--sq-primary); }
.progress-row { display: flex; align-items: center; gap: 8px; padding: 8px 0; color: var(--sq-text-weak); font-size: 14px; }
.progress-row i { width: 8px; height: 8px; border-radius: 50%; background: var(--sq-disabled); }
.progress-row.done { color: var(--sq-text-secondary); }
.progress-row.done i { background: var(--sq-success); }
.progress-row.active { color: var(--sq-primary); font-weight: 600; }
.progress-row small { margin-left: auto; color: var(--sq-text-weak); }
.bottom-actions { position: fixed; left: 0; right: 0; bottom: 0; z-index: 20; display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.35fr); gap: 12px; padding: 12px 12px calc(12px + env(safe-area-inset-bottom)); background: rgba(255,255,255,.97); border-top: 1px solid var(--sq-border); }
.bottom-actions .van-button:only-child { grid-column: 1 / -1; }
.bottom-actions .van-button { height: 48px; border-radius: var(--sq-radius-control); font-size: 15px; }
.bottom-actions .van-button--primary { background: var(--sq-primary); border-color: var(--sq-primary); }
.payment-rejection { margin: 8px 0 0; padding: 12px; border: 1px solid var(--sq-danger-bg); border-radius: var(--sq-radius-control); background: var(--sq-danger-bg); color: var(--sq-danger-strong); }
.payment-rejection strong { display: block; margin-bottom: 8px; font-size: 15px; }
.payment-rejection p { margin: 0 0 8px; font-size: 14px; line-height: 1.6; }
.payee-verify-note { margin: 12px 0 0; color: var(--sq-warning-strong); font-size: 14px; line-height: 1.6; }
</style>
