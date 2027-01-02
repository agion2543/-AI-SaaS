<template>
  <div class="merchant-order-detail">
    <!-- 顶部导航 -->
    <van-nav-bar
      title="订单详情"
      left-arrow
      fixed
      placeholder
      @click-left="router.push('/m/merchant/orders')"
    />

    <!-- 加载状态 -->
    <div v-if="loading" class="loading-container">
      <van-loading type="spinner" size="40px">加载中...</van-loading>
    </div>

    <div v-if="order && detailStale" class="detail-stale" role="alert"><span>刷新失败，当前订单信息可能已过期</span><button type="button" @click="loadOrder({ silent: true })">重试</button></div>
    <template v-if="!loading && order">
      <!-- 订单状态 -->
      <div class="order-status" :class="statusClass">
        <div class="status-icon">
          <van-icon :name="statusIcon" size="40" />
        </div>
        <div class="status-text">{{ statusText }}</div>
      </div>
      <div v-if="order.refund_request?.status === 'pending'" class="payment-confirmation-note" role="alert">
        顾客申请退款 {{ formatCents(order.refund_request.amount_cents) }}，原因：{{ order.refund_request.reason }}。申请本身未退款，请用下方退款/线下登记处理，或拒绝申请并填写原因。
        <van-button v-if="actions.orderDetail.refund" size="small" plain type="danger" @click="showRejectRefundRequest = true">拒绝申请</van-button>
      </div>
      <p v-if="merchantConfirmPaymentHint(order)" class="payment-confirmation-note">
        {{ merchantConfirmPaymentHint(order) }}
      </p>

      <!-- 订单信息 -->
      <van-cell-group inset title="订单信息">
        <van-cell title="订单编号" :value="order.order_no" />
        <van-cell v-if="Number(order.table_no) > 0" title="桌号" :value="order.table_label || `${order.table_no}号桌`" />
        <van-cell title="下单时间" :value="formatTime(order.created_at)" />
        <van-cell title="门店" :value="order.store?.name || '-'" />
        <van-cell
          title="顾客电话"
          :value="maskedCustomerPhone"
          :is-link="canContactCustomer"
          @click="callCustomer"
        />
        <van-cell v-if="order.payment_channel || order.pay_type" class="payment-method-cell" title="支付方式" :value="getPayTypeText(order.payment_channel || order.pay_type)" />
        <van-cell v-if="order.paid_at" title="支付时间" :value="formatTime(order.paid_at)" />
      </van-cell-group>

      <!-- 商品明细 -->
      <van-cell-group inset title="商品明细">
        <van-cell
          v-for="item in order.items"
          :key="item.id"
        >
          <template #title>
            <div class="product-info">
              <span class="product-name">{{ item.product_name || item.name }}</span>
              <span class="product-price">{{ formatCents(item.price) }}<span v-if="item.sales_unit"> / {{ item.sales_unit }}</span></span>
            </div>
          </template>
          <template #label>
            <span class="product-quantity">x{{ item.quantity }}{{ item.sales_unit ? ` ${item.sales_unit}` : '' }}</span>
            <span v-if="item.specification" class="product-snapshot">规格: {{ item.specification }}</span>
            <span v-if="item.minimum_order_quantity > 1" class="product-snapshot">下单时最低 {{ item.minimum_order_quantity }}{{ item.sales_unit || '件' }}</span>
            <span v-if="item.applied_tier_min_quantity > 0" class="product-snapshot">实际按 {{ item.applied_tier_min_quantity }}{{ item.sales_unit || '件' }}档计价</span>
            <span class="product-subtotal">小计: {{ formatCents(item.line_amount ?? (item.price * item.quantity)) }}</span>
          </template>
        </van-cell>

        <van-cell title="商品小计"><template #value><span class="amount-value">{{ formatCents(order.amount ?? order.total_amount ?? 0) }}</span></template></van-cell>
        <van-cell v-if="order.discount_amount > 0" title="优惠"><template #value><span class="discount">-{{ formatCents(order.discount_amount) }}</span></template></van-cell>
        <van-cell title="应付金额"><template #value><span class="total-price">{{ formatCents(order.total_amount ?? order.amount ?? 0) }}</span></template></van-cell>
        <van-cell :title="receiptAmountLabel"><template #value><span class="receipt-price">{{ formatCents(receiptAmount) }}</span></template></van-cell>
        <van-cell v-if="Number(order.refunded_amount || 0) > 0" title="订单中已记录的退款金额"><template #value><span class="refund-price">-{{ formatCents(order.refunded_amount) }}</span></template></van-cell>
      </van-cell-group>

      <!-- 备注信息 -->
      <van-cell-group v-if="order.customer_note" inset title="顾客备注">
        <van-cell>
          <van-icon name="comment-o" />
          {{ order.customer_note }}
        </van-cell>
      </van-cell-group>

      <!-- 操作按钮：吸底动作区（UI批4），可见条件与原模板逐项一致 -->
      <div v-if="detailActions.length" class="action-buttons">
        <SqOrderActions layout="stack" :actions="detailActions" @action="onDetailAction" />
        <p v-if="actions.orderDetail.manualRefundRecord && canManualRefundRecord" class="manual-refund-note">
          平台不退钱，商家线下退款后仅作登记。仅适用于顾客直接付给门店（商户收款码）的订单。
        </p>
      </div>
    </template>

    <div v-else-if="!loading && loadErrorKind === 'load_failed'" class="detail-error">
      <van-empty description="订单加载失败，请检查网络后重试" />
      <van-button type="primary" block @click="loadOrder()">重新加载</van-button>
    </div>
    <van-empty v-else-if="!loading" description="订单不存在" />

    <!-- 拒单弹窗 -->
    <van-dialog
      v-model:show="showRejectDialog"
      title="拒单原因"
      show-cancel-button
      :before-close="beforeRejectClose"
    >
      <van-field
        v-model="rejectReason"
        type="textarea"
        placeholder="请输入拒单原因"
        rows="3"
      />
    </van-dialog>

    <!-- 退款弹窗 -->
    <van-dialog
      v-model:show="showRefundDialog"
      title="处理退款"
      show-cancel-button
      @confirm="confirmRefund"
    >
      <div style="padding: 16px;">
        <p>订单金额: {{ formatCents(order?.total_amount ?? order?.amount ?? 0) }}</p>
        <van-radio-group v-model="refundAction">
          <van-cell-group>
            <van-cell title="同意退款" clickable @click="refundAction = 'approve'">
              <template #right-icon>
                <van-radio name="approve" />
              </template>
            </van-cell>
          </van-cell-group>
        </van-radio-group>
        <p style="margin-top: 12px;">如不退款且顾客已提交申请，请关闭本弹窗后点「拒绝申请」填写原因；拒绝不关单、不改变支付状态。</p>
      </div>
    </van-dialog>
    <van-dialog v-model:show="showRejectRefundRequest" title="拒绝退款申请" show-cancel-button :before-close="beforeRejectRefundRequestClose">
      <van-field v-model="rejectRefundReason" type="textarea" rows="3" maxlength="255" show-word-limit placeholder="请输入拒绝原因，顾客可见" />
      <p style="padding:0 16px 12px;">拒绝只记录结果，不关单、不改变支付状态。</p>
    </van-dialog>
    <!-- 线下退款登记弹窗 -->
    <van-popup
      v-model:show="showManualRefundPopup"
      position="bottom"
      round
      closeable
    >
      <div class="manual-refund-popup">
        <h3 class="manual-refund-title">线下退款登记</h3>
        <p class="manual-refund-warning">平台不退钱，商家线下退款后仅作登记。请确认已在线下把钱退给顾客；提交后只在平台记账，不会调用任何支付渠道退款。</p>
        <p>可退金额：{{ formatCents(refundableAmountCents) }}</p>
        <van-radio-group v-model="manualRefundFull" direction="horizontal">
          <van-radio :name="true">全额登记</van-radio>
          <van-radio :name="false">自定义金额</van-radio>
        </van-radio-group>
        <van-field
          v-if="!manualRefundFull"
          v-model="manualRefundAmountYuan"
          label="登记金额（元）"
          type="number"
          input-align="right"
          placeholder="请输入金额"
        />
        <van-field
          v-model="manualRefundReason"
          label="退款原因"
          type="textarea"
          rows="3"
          maxlength="255"
          show-word-limit
          placeholder="例如：顾客现金退款，已线下退回"
        />
        <van-button
          type="primary"
          block
          class="manual-refund-submit"
          :loading="manualRefundSaving"
          @click="submitManualRefund"
        >
          确认登记
        </van-button>
      </div>
    </van-popup>
  </div>
  <PaymentMarkRejectDialog v-model:show="showRejectMarkDialog" :order-id="order?.id" @done="loadOrder({ silent: true }); orderAlerts?.refresh?.()" />
</template>

<script setup>
import { ref, computed, inject, onMounted, onBeforeUnmount, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast, showConfirmDialog } from 'vant'
import {
  fetchMerchantOrderDetail,
  acceptMerchantOrder,
  confirmMerchantOrderPayment,
  completeMerchantOrder,
  closeMerchantOrder,
  recordManualRefundMerchantOrder,
  refundMerchantOrder,
  rejectCustomerRefundRequest
} from '@/api/modules'
import {
  buildManualRefundPayload,
  canShowManualRefundRecord,
  clearManualRefundIdempotency,
  getOrCreateManualRefundIdempotency,
  manualRefundAmountError,
  manualRefundReasonError,
  manualRefundSubmitMessage,
  manualRefundableAmount
} from '@/utils/manualRefundRecord'
import { clearRefundIdempotency, getOrCreateRefundIdempotency } from '@/utils/refundIdempotency'
import { refundErrorClearsIdempotency, refundSubmitOutcome } from '@/utils/refundReview'
import { createKeyedSubmitGuard } from '@/utils/submitGuard'
import { formatCents } from '@/utils/productPricing'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { merchantMobileActionVisibility, merchantMobileRole } from '@/utils/merchantStaff'
import { isContactableCustomerPhone } from '@/utils/customerPhone'
import { canConfirmMerchantPayment, canRejectMerchantOrder, canCompleteMerchantOrder, canRejectPaymentMark, merchantConfirmPaymentHint, merchantConfirmPaymentDialog } from '@/utils/merchantConfirmPayment'
import PaymentMarkRejectDialog from './PaymentMarkRejectDialog.vue'
import SqOrderActions from '@/components/mobile/SqOrderActions.vue'
import { classifyOrderLoadError, createForegroundRefresher } from '@/utils/merchantRefreshSync'

const route = useRoute()
const router = useRouter()
const orderId = computed(() => route.params.id)
const actions = computed(() => merchantMobileActionVisibility(merchantMobileRole(window.localStorage), mobileSubscriptionState.value))
const canWrite = computed(() => actions.value.canWrite)

const loading = ref(true)
const order = ref(null)
const loadErrorKind = ref('')
const detailStale = ref(false)
const orderAlerts = inject('merchantOrderAlerts', null)
let orderRequestSeq = 0
const showRejectDialog = ref(false)
const showRejectMarkDialog = ref(false)
const rejectReason = ref('')
const showRefundDialog = ref(false)
const showRejectRefundRequest = ref(false)
const rejectRefundReason = ref('')
const refundAction = ref('approve')
const refundReason = ref('')
const refundIdempotencyKey = ref('')
const refundIdempotencyPayload = ref('')
const isConfirmedPaid = computed(() => Boolean(order.value?.paid_at) && Number(order.value?.total_amount ?? order.value?.amount ?? 0) > 0)
const canContactCustomer = computed(() => isContactableCustomerPhone(order.value?.customer_phone))
const maskedCustomerPhone = computed(() => {
  const phone = String(order.value?.customer_phone || '')
  return /^1\d{10}$/.test(phone) ? `${phone.slice(0, 3)}****${phone.slice(-4)}` : (phone || '未留手机号')
})
const receiptAmountLabel = computed(() => isConfirmedPaid.value ? '已确认收款' : order.value?.status === 'payment_confirming' ? '待核对金额' : '已确认收款')
const receiptAmount = computed(() => (isConfirmedPaid.value || order.value?.status === 'payment_confirming') ? Number(order.value?.total_amount ?? order.value?.amount ?? 0) : 0)
const canRefund = computed(() => Boolean(order.value?.can_refund))
// 线下登记入口不依赖 can_refund：只看已付款、商户收款码渠道、订单状态与剩余可退金额。
const canManualRefundRecord = computed(() => canShowManualRefundRecord(order.value))
const refundableAmountCents = computed(() => manualRefundableAmount(order.value))
const showManualRefundPopup = ref(false)
const manualRefundFull = ref(true)
const manualRefundAmountYuan = ref('')
const manualRefundReason = ref('')
const manualRefundSaving = ref(false)
const manualRefundIdempotencyKey = ref('')
const manualRefundIdempotencyPayload = ref('')
// 订单操作防重复提交：与线下退款提交同一模式（进行中标志 + finally 复位），
// 每操作一个独立 guard，互不阻塞；ref 同时驱动按钮 :loading。
const busyOrderIds = ref(new Set())
const orderGuard = createKeyedSubmitGuard(busyOrderIds)

const detailActions = computed(() => {
  if (!order.value) return []
  const busy = orderGuard.busy(order.value.id)
  const list = []
  if (actions.value.orderDetail.confirmPayment && canConfirmMerchantPayment(order.value)) list.push({ key: 'confirmPayment', label: '核实到账后，确认收款', tone: 'warning', loading: busy, disabled: busy })
  if (actions.value.orderDetail.rejectPaymentMark && canRejectPaymentMark(order.value)) list.push({ key: 'rejectMark', label: '未核实到账，退回核对', tone: 'danger', disabled: busy })
  if (actions.value.orderDetail.accept && ['submitted', 'received'].includes(order.value.status) && (order.value.status === 'submitted' || isConfirmedPaid.value || Number(order.value.total_amount ?? order.value.amount ?? 0) === 0)) list.push({ key: 'accept', label: '接单', tone: 'primary', loading: busy, disabled: busy })
  if (actions.value.orderDetail.reject && canRejectMerchantOrder(order.value)) list.push({ key: 'reject', label: '拒单', tone: 'danger', disabled: busy })
  if (actions.value.orderDetail.complete && canCompleteMerchantOrder(order.value)) list.push({ key: 'complete', label: '完成订单', tone: 'success', loading: busy, disabled: busy })
  if (actions.value.orderDetail.refund && canRefund.value) list.push({ key: 'refund', label: '处理退款', tone: 'warning' })
  if (actions.value.orderDetail.manualRefundRecord && canManualRefundRecord.value) list.push({ key: 'manualRefund', label: '线下已退款，登记', tone: 'plain' })
  return list
})
function onDetailAction(key) {
  ({ confirmPayment, rejectMark: () => { showRejectMarkDialog.value = true }, accept: acceptOrder, reject: () => { showRejectDialog.value = true }, complete: completeOrder, refund: () => { showRefundDialog.value = true }, manualRefund: openManualRefundPopup }[key])?.()
}

const statusClass = computed(() => {
  const map = {
    pending: 'status-pending',
    failed: 'status-pending',
    payment_confirming: 'status-pending',
    submitted: 'status-paid',
    received: 'status-paid',
    accepted: 'status-preparing',
    preparing: 'status-preparing',
    completed: 'status-completed',
    closed: 'status-cancelled'
  }
  return map[order.value?.status] || ''
})

const statusIcon = computed(() => {
  const map = {
    pending: 'clock-o',
    failed: 'cross',
    payment_confirming: 'question-o',
    submitted: 'orders-o',
    received: 'paid',
    accepted: 'orders-o',
    preparing: 'orders-o',
    completed: 'success',
    closed: 'cross'
  }
  return map[order.value?.status] || 'info-o'
})

const statusText = computed(() => {
  const map = {
    pending: '等待顾客付款',
    failed: '支付未完成',
    payment_confirming: '待核对收款',
    submitted: Number(order.value?.total_amount ?? order.value?.amount ?? 0) === 0 ? '无需付款，等待商家处理' : '已提交，稍后结算',
    received: '已确认收款，等待商家接单',
    accepted: '商家已接单',
    preparing: '商家处理中',
    completed: '已完成',
    closed: '已关闭'
  }
  return map[order.value?.status] || '未知状态'
})

function formatTime(time) {
  if (!time) return '-'
  return new Date(time).toLocaleString('zh-CN')
}

function getPayTypeText(payType) {
  const map = {
    wechat: '微信支付',
    alipay: '支付宝',
    merchant_qr: '商户自有收款码（直接付给门店）',
    mock: '模拟支付'
  }
  return map[payType] || payType || '-'
}

async function loadOrder({ silent = false } = {}) {
  const requestSeq = ++orderRequestSeq
  const requestedId = orderId.value
  if (!silent || !order.value) loading.value = true
  try {
    const res = await fetchMerchantOrderDetail(requestedId)
    if (requestSeq !== orderRequestSeq || requestedId !== orderId.value) return false
    order.value = res.data.order || res.data
    loadErrorKind.value = ''
    detailStale.value = false
    return true
  } catch (e) {
    if (requestSeq !== orderRequestSeq || requestedId !== orderId.value) return false
    console.error('加载订单失败:', e)
    if (order.value) detailStale.value = true
    else {
      loadErrorKind.value = classifyOrderLoadError(e)
      if (!silent) showToast(loadErrorKind.value === 'not_found' ? '订单不存在' : '加载失败，请重试')
    }
    return false
  } finally {
    if (requestSeq === orderRequestSeq) loading.value = false
  }
}
const detailRefresher = createForegroundRefresher({
  intervalMs: 15000,
  task: () => loadOrder({ silent: true }),
  shouldRun: () => Boolean(order.value) && !showRejectDialog.value && !showRefundDialog.value && !showManualRefundPopup.value && !manualRefundSaving.value && busyOrderIds.value.size === 0
})

function callCustomer() {
  if (!isContactableCustomerPhone(order.value?.customer_phone)) return
  window.location.href = `tel:${order.value.customer_phone}`
}

async function acceptOrder() {
  await orderGuard.run(order.value?.id, async () => {
    try {
      await acceptMerchantOrder(orderId.value)
      showSuccessToast('已接单')
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
    }
    await loadOrder({ silent: true }); orderAlerts?.refresh?.()
  })
}

async function confirmPayment() {
  await orderGuard.run(order.value?.id, async () => {
    try {
      await showConfirmDialog(merchantConfirmPaymentDialog(order.value, formatCents(order.value?.total_amount ?? order.value?.amount ?? 0)))
    } catch { return }
    try {
      await confirmMerchantOrderPayment(orderId.value)
      showSuccessToast('已按门店核对结果确认收款')
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
    }
    await loadOrder({ silent: true }); orderAlerts?.refresh?.()
  })
}

async function beforeRejectClose(action) {
  if (action !== 'confirm') return !orderGuard.busy(order.value?.id)
  if (!rejectReason.value.trim()) {
    showToast('请输入拒单原因')
    return false
  }
  let ok = false
  await orderGuard.run(order.value?.id, async () => {
    try {
      await closeMerchantOrder(orderId.value, { action: 'reject', reason: rejectReason.value.trim() })
      showSuccessToast('已拒单')
      ok = true
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
      await loadOrder({ silent: true }); orderAlerts?.refresh?.()
    }
  })
  if (ok) { orderAlerts?.refresh?.(); router.push('/m/merchant/orders') }
  return true
}

async function completeOrder() {
  await orderGuard.run(order.value?.id, async () => {
    try {
      await completeMerchantOrder(orderId.value)
      showSuccessToast('订单已完成')
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
    }
    await loadOrder({ silent: true }); orderAlerts?.refresh?.()
  })
}

function openManualRefundPopup() {
  manualRefundFull.value = true
  manualRefundAmountYuan.value = String((refundableAmountCents.value / 100).toFixed(2))
  manualRefundReason.value = ''
  manualRefundIdempotencyKey.value = ''
  manualRefundIdempotencyPayload.value = ''
  showManualRefundPopup.value = true
}

async function submitManualRefund() {
  if (manualRefundSaving.value) return
  const amount = manualRefundFull.value
    ? refundableAmountCents.value
    : Math.round(Number(manualRefundAmountYuan.value || 0) * 100)
  const amountError = manualRefundAmountError(amount, refundableAmountCents.value)
  if (amountError) {
    showToast(amountError)
    return
  }
  const reasonError = manualRefundReasonError(manualRefundReason.value)
  if (reasonError) {
    showToast(reasonError)
    return
  }
  try {
    await showConfirmDialog({
      title: `确认登记线下退款 ${formatCents(amount)}`,
      message: '平台不退钱，本次只登记商家已在线下退给顾客的金额。提交后仅作记账，不会调用任何支付渠道。',
      confirmButtonText: '确认登记',
      cancelButtonText: '返回检查'
    })
  } catch {
    return
  }
  const requestPayload = { full: manualRefundFull.value, amount, reason: manualRefundReason.value.trim() }
  const idempotency = getOrCreateManualRefundIdempotency(
    orderId.value,
    order.value?.order_no,
    requestPayload,
    manualRefundIdempotencyKey.value,
    manualRefundIdempotencyPayload.value
  )
  if (idempotency.conflict) {
    showToast('上一笔线下退款登记请求内容已改变，请保持原请求内容重试或先核对退款记录。')
    return
  }
  manualRefundIdempotencyKey.value = idempotency.key
  manualRefundIdempotencyPayload.value = idempotency.fingerprint
  manualRefundSaving.value = true
  try {
    const res = await recordManualRefundMerchantOrder(orderId.value, buildManualRefundPayload({
      amountCents: requestPayload.amount,
      full: requestPayload.full,
      reason: requestPayload.reason,
      idempotencyKey: idempotency.key
    }))
    showSuccessToast(manualRefundSubmitMessage(res?.data))
    clearManualRefundIdempotency(orderId.value)
    manualRefundIdempotencyKey.value = ''
    manualRefundIdempotencyPayload.value = ''
    showManualRefundPopup.value = false
    await loadOrder({ silent: true }); orderAlerts?.refresh?.()
  } catch (e) {
    showFailToast(e.response?.data?.message || '线下退款登记失败，请核对金额与原因后重试')
    await loadOrder({ silent: true }); orderAlerts?.refresh?.()
  } finally {
    manualRefundSaving.value = false
  }
}

async function beforeRejectRefundRequestClose(action) {
  if (action !== 'confirm') return true
  if (!rejectRefundReason.value.trim()) { showToast('请填写拒绝原因'); return false }
  try {
    const res = await rejectCustomerRefundRequest(orderId.value, { reason: rejectRefundReason.value.trim() })
    order.value = res.data.order || order.value
    rejectRefundReason.value = ''
    showSuccessToast('已记录拒绝结果，订单状态不变')
    orderAlerts?.refresh?.()
    return true
  } catch (e) {
    showFailToast(e.response?.data?.message || '操作失败')
    return false
  }
}
function confirmRefund() {
  doRefund()
}

async function doRefund() {
  try {
    if (refundAction.value === 'approve') {
      const requestPayload = { full: true, reason: '同意退款' }
      const idempotency = getOrCreateRefundIdempotency(orderId.value, requestPayload, refundIdempotencyKey.value, refundIdempotencyPayload.value)
      if (idempotency.conflict) {
        showToast('上一笔退款请求仍待核查或请求内容已改变，请先完成渠道对账。')
        return
      }
      refundIdempotencyKey.value = idempotency.key
      refundIdempotencyPayload.value = idempotency.fingerprint
      const res = await refundMerchantOrder(orderId.value, { ...requestPayload, idempotency_key: idempotency.key })
      // M-D-02-A：待复核/未知不提示成功、不清幂等键。
      const outcome = refundSubmitOutcome(res?.data)
      if (outcome.kind === 'success') showSuccessToast(outcome.message)
      else showToast(outcome.message)
      if (outcome.clearIdempotency) {
        clearRefundIdempotency(orderId.value)
        refundIdempotencyKey.value = ''
        refundIdempotencyPayload.value = ''
      }
    } else {
      showToast('拒绝退款暂不可用，订单状态未改变')
      return
    }
    orderAlerts?.refresh?.()
    router.push('/m/merchant/orders')
  } catch (e) {
    const message = String(e.response?.data?.message || e.message || '')
    if (refundErrorClearsIdempotency(message)) {
      clearRefundIdempotency(orderId.value)
      refundIdempotencyKey.value = ''
      refundIdempotencyPayload.value = ''
    }
    showFailToast(message || '操作失败')
    await loadOrder({ silent: true }); orderAlerts?.refresh?.()
  }
}

watch(orderId, (next, prev) => {
  if (!next || next === prev) return
  order.value = null
  loadErrorKind.value = ''
  detailStale.value = false
  showRejectDialog.value = false
  showRefundDialog.value = false
  showManualRefundPopup.value = false
  refundIdempotencyKey.value = ''
  refundIdempotencyPayload.value = ''
  manualRefundIdempotencyKey.value = ''
  manualRefundIdempotencyPayload.value = ''
  loadOrder()
})

onMounted(() => {
  loadOrder()
  detailRefresher.start()
})
onBeforeUnmount(() => detailRefresher.stop())
</script>

<style scoped>
.merchant-order-detail {
  min-height: 100vh;
  background: #f5f7fa;
  color: #0f172a;
  padding-bottom: 24px;
}

.merchant-order-detail :deep(.van-cell-group--inset) {
  margin: 0 12px;
  border-radius: 12px;
  overflow: hidden;
}

.merchant-order-detail :deep(.van-cell-group__title) {
  padding: 12px 12px 8px;
}

.merchant-order-detail :deep(.van-cell) {
  padding: 12px 12px;
}

.loading-container {
  display: flex;
  align-items: center;
  justify-content: center;
  min-height: 50vh;
}

.order-status {
  display: flex;
  align-items: center;
  gap: 12px;
  margin: 12px 12px 0;
  padding: 12px;
  border: 1px solid #dce8f5;
  border-radius: 12px;
  background: #fff;
  color: #0f172a;
}

.status-icon {
  flex: none;
  line-height: 1;
}

.status-icon :deep(.van-icon) {
  font-size: 24px;
}

.status-pending {
  border-color: #fed7aa;
  background: #fff7ed;
  color: #c2410c;
}

.status-paid,
.status-ready {
  border-color: #bbf7d0;
  background: #f0fdf4;
  color: #15803d;
}

.status-preparing,
.status-completed {
  border-color: #bfdbfe;
  background: #eff6ff;
  color: #1d4ed8;
}

.status-cancelled,
.status-refunded {
  border-color: #e2e8f0;
  background: #f8fafc;
  color: #475569;
}

.status-text {
  font-size: 15px;
  font-weight: 700;
  line-height: 1.45;
}

.payment-confirmation-note {
  margin: 12px 12px 0;
  padding: 12px 12px;
  border-radius: 12px;
  background: #fffbeb;
  color: #92400e;
  font-size: 14px;
  line-height: 1.6;
}

.product-info {
  display: flex;
  justify-content: space-between;
  width: 100%;
}

.product-name {
  flex: 1;
}

.product-price {
  margin-left: 12px;
}

.product-quantity {
  margin-right: 12px;
  color: #64748b;
}

.product-snapshot {
  display: block;
  margin-top: 4px;
  color: #92400e;
}

.product-subtotal { color:#475569; font-variant-numeric:tabular-nums; }

.total-price { color:#172033; font-weight:700; font-variant-numeric:tabular-nums; }

.discount { color:#15803d; font-variant-numeric:tabular-nums; }
.refund-price { color:#b45309; font-variant-numeric:tabular-nums; }

.receipt-price { color:#334155; font-weight:600; font-variant-numeric:tabular-nums; }

.action-buttons {
  position: sticky;
  bottom: 0;
  z-index: 10;
  margin-top: 12px;
  padding: 12px 12px calc(12px + env(safe-area-inset-bottom));
  background: var(--sq-card-bg);
  border-top: 1px solid var(--sq-border);
  box-shadow: var(--sq-shadow-card);
}

.manual-refund-button {
  min-height: 44px;
}

.manual-refund-note {
  margin: 0;
  color: #64748b;
  font-size: 12px;
  line-height: 1.6;
}

.manual-refund-popup {
  padding: 16px 12px calc(20px + env(safe-area-inset-bottom));
  display: grid;
  gap: 12px;
}

.manual-refund-title {
  margin: 0;
  font-size: 17px;
  text-align: center;
}

.manual-refund-warning {
  margin: 0;
  padding: 12px 12px;
  border-radius: 12px;
  background: #fffbeb;
  color: #92400e;
  font-size: 14px;
  line-height: 1.6;
}

.manual-refund-submit {
  min-height: 44px;
}
.detail-stale{display:flex;justify-content:space-between;gap: 12px;margin: 12px 12px 0;padding: 8px 12px;border-radius: 12px;background:#fffbeb;color:#92400e;font-size: 12px}
.detail-stale button{border:0;background:none;color:#2563eb}
.detail-error{padding: 0 16px 24px}
.amount-value { color:#334155; font-variant-numeric:tabular-nums; }
.payment-method-cell :deep(.van-cell__value) { min-width:0; overflow-wrap:anywhere; word-break:break-word; }
.merchant-order-detail :deep(.van-cell__value) { min-width:0; overflow-wrap:anywhere; }
</style>
