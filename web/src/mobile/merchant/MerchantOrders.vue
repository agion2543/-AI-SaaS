<template>
  <div class="merchant-orders">
    <!-- 顶部导航 -->
    <van-nav-bar
      class="orders-nav"
      title="订单管理"
      left-arrow
      fixed
      placeholder
      @click-left="router.back()"
    >
      <template #right>
        <van-button v-if="canViewFinance" size="small" plain type="primary" @click="router.push('/m/merchant/finance')">订单汇总</van-button>
      </template>
    </van-nav-bar>

    <!-- 订单筛选 -->
    <van-tabs v-model:active="activeTab" class="orders-tabs" sticky :offset-top="46">
      <van-tab title="全部" name="all" />
      <van-tab title="待付款" name="pending_payment" />
      <van-tab title="待处理" name="pending" />
      <van-tab title="进行中" name="paid" />
      <van-tab title="已完成/已关闭" name="completed" />
      <van-tab title="已退款" name="refunded" />
    </van-tabs>

    <button v-if="showNewOrderBanner" type="button" class="new-order-banner" data-testid="new-order-banner" @click="onBannerRefresh">有新订单，点击刷新</button>
    <div v-if="listStale" class="list-stale" role="alert"><span>刷新失败，当前列表可能已过期</span><button type="button" @click="onPullRefresh">重试</button></div>
    <!-- 订单列表 -->
    <van-pull-refresh v-model="pullRefreshing" @refresh="onPullRefresh">
    <van-list
      v-model:loading="loading"
      v-model:error="orderLoadError"
      :finished="finished"
      finished-text="没有更多了"
      error-text="加载失败，点击重试"
      @load="loadOrders"
    >
      <div v-if="visibleOrders.length === 0 && !loading && (finished || orderLoadError)" class="empty-orders">
        <van-empty :description="emptyOrdersDescription" />
      </div>

      <article v-for="order in visibleOrders" :key="order.id" class="order-card" @click="viewOrderDetail(order.id)">
        <div class="order-line order-line--head">
          <div class="order-head-left">
            <van-tag :type="getOrderType(order.status)">{{ getStatusText(order.status) }}</van-tag>
            <strong>{{ orderLocation(order) }}</strong>
          </div>
          <span class="order-head-amount">{{ amountLabel(order) }} <strong>{{ formatCents(payable(order)) }}</strong></span>
        </div>
        <div class="order-line order-products">{{ productSummary(order) }}</div>
        <div class="order-line order-meta">
          <span>核对码 {{ checkCode(order) }}</span>
          <span v-if="order.customer_phone">{{ order.customer_phone }}</span>
          <span v-if="order.has_customer_note">有备注</span>
          <time>{{ formatTime(order.created_at) }}</time>
        </div>
        <div v-if="Number(order.refunded_amount || 0) > 0" class="order-refund">已退款 {{ formatCents(order.refunded_amount) }}</div>
        <div class="order-actions" @click.stop>
          <van-button v-if="actions.orders.confirmPayment && canConfirmMerchantPayment(order) && !canConfirmPaymentAndComplete(order)" size="small" type="warning" :loading="orderGuard.busy(order.id)" :disabled="orderGuard.busy(order.id)" @click="confirmPayment(order)">确认收款</van-button>
          <van-button v-if="actions.orders.confirmPayment && canConfirmPaymentAndComplete(order)" size="small" type="success" :loading="orderGuard.busy(order.id)" :disabled="orderGuard.busy(order.id)" @click="confirmPaymentAndComplete(order)">确认收款并完成</van-button>
          <van-button v-if="actions.orders.rejectPaymentMark && canRejectPaymentMark(order)" size="small" type="danger" plain :disabled="orderGuard.busy(order.id)" @click="openRejectMark(order)">退回核对</van-button>
          <van-button v-if="actions.orders.accept && ['submitted', 'received'].includes(order.status) && (order.status === 'submitted' || isConfirmedPaid(order) || payable(order) === 0)" size="small" type="primary" :loading="orderGuard.busy(order.id)" :disabled="orderGuard.busy(order.id)" @click="acceptOrder(order.id)">接单</van-button>
          <van-button v-if="actions.orders.reject && canRejectMerchantOrder(order)" size="small" type="danger" plain :disabled="orderGuard.busy(order.id)" @click="showRejectDialog(order.id)">拒单</van-button>
          <van-button v-if="actions.orders.complete && canCompleteMerchantOrder(order)" size="small" type="success" :loading="orderGuard.busy(order.id)" :disabled="orderGuard.busy(order.id)" @click="completeOrder(order.id)">完成</van-button>
          <van-button v-if="actions.orders.refund && canRefund(order)" size="small" type="warning" @click="handleRefund(order)">处理退款</van-button>
          <van-button size="small" plain @click="viewOrderDetail(order.id)">详情</van-button>
        </div>
        <p v-if="actions.orders.confirmPayment && canConfirmMerchantPayment(order)" class="confirm-payment-hint">{{ merchantConfirmPaymentHint(order) }}</p>
      </article>
    </van-list>
    </van-pull-refresh>

    <!-- 拒单弹窗 -->
    <van-dialog
      v-model:show="rejectDialogVisible"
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
      v-model:show="refundDialogVisible"
      title="处理退款"
      show-cancel-button
      @confirm="confirmRefund"
    >
      <div class="refund-content">
        <p>订单金额: {{ formatCents(currentOrder?.total_amount ?? currentOrder?.amount ?? 0) }}</p>
        <van-radio-group v-model="refundAction">
          <van-radio name="approve">同意退款</van-radio>
        </van-radio-group>
        <p class="refund-unavailable">拒绝退款暂不可用：如不退款，请与顾客线下沟通，订单与支付状态不会因此改变。</p>
      </div>
    </van-dialog>
  </div>
  <PaymentMarkRejectDialog v-model:show="rejectMarkVisible" :order-id="rejectMarkOrderId" @done="refreshOrders" />
</template>

<script setup>
import { ref, computed, inject, onMounted, onBeforeUnmount, watch } from 'vue'
import { useRouter } from 'vue-router'
import { showToast, showSuccessToast, showFailToast, showConfirmDialog } from 'vant'
import {
  fetchMerchantOrders,
  acceptMerchantOrder,
  confirmMerchantOrderPayment,
  confirmPaymentAndCompleteMerchantOrder,
  completeMerchantOrder,
  closeMerchantOrder,
  refundMerchantOrder
} from '@/api/modules'
import { formatCents } from '@/utils/productPricing'
import { clearRefundIdempotency, getOrCreateRefundIdempotency } from '@/utils/refundIdempotency'
import { refundErrorClearsIdempotency, refundSubmitOutcome } from '@/utils/refundReview'
import { mobileSubscriptionState } from '@/utils/mobileMerchantSubscription'
import { createMerchantOrderRequestCoordinator } from '@/utils/merchantOrderRequestCoordinator'
import { merchantMobileActionVisibility, merchantMobileRole } from '@/utils/merchantStaff'
import { canConfirmMerchantPayment, canConfirmPaymentAndComplete, canRejectMerchantOrder, canCompleteMerchantOrder, canRejectPaymentMark, merchantConfirmPaymentHint, merchantConfirmPaymentDialog } from '@/utils/merchantConfirmPayment'
import PaymentMarkRejectDialog from './PaymentMarkRejectDialog.vue'
import { createKeyedSubmitGuard } from '@/utils/submitGuard'
import { createForegroundRefresher, createPullRefreshController, shouldShowNewOrderBanner } from '@/utils/merchantRefreshSync'
import { merchantOrderTabParams, MERCHANT_ORDER_TAB_LABELS } from '@/utils/merchantOrderQuery'

const router = useRouter()
const actions = computed(() => merchantMobileActionVisibility(merchantMobileRole(window.localStorage), mobileSubscriptionState.value))
const canWrite = computed(() => actions.value.canWrite)
// 财务页仅增长版/到期只读可进，基础版与店员不显示入口，避免点入被拦。
const canViewFinance = computed(() => actions.value.isAdmin && ['active', 'expired'].includes(mobileSubscriptionState.value))

const loading = ref(false)
const busyOrderIds = ref(new Set())
const orderGuard = createKeyedSubmitGuard(busyOrderIds)
const orderLoadError = ref(false)
const finished = ref(false)
const orders = ref([])
const activeTab = ref('all')
const page = ref(1)
const pageSize = 10
const orderRequestCoordinator = createMerchantOrderRequestCoordinator()
const orderAlerts = inject('merchantOrderAlerts', null)
const pullRefreshing = ref(false)
const listStale = ref(false)
const alertBaselineTotal = ref(null)
const showNewOrderBanner = computed(() => shouldShowNewOrderBanner({
  baselineTotal: alertBaselineTotal.value,
  total: Number(orderAlerts?.total?.value || 0),
  latestId: orderAlerts?.latestAlert?.value?.id ?? null,
  knownIds: orders.value.map((o) => o.id)
}))

const rejectDialogVisible = ref(false)
const currentRejectOrderId = ref(null)
const rejectReason = ref('')

const refundDialogVisible = ref(false)
const currentOrder = ref(null)
const refundAction = ref('approve')
const refundReason = ref('')
const refundIdempotencyKey = ref('')
const refundIdempotencyPayload = ref('')

// H5-2B2-B: the list is server-filtered per tab; render it as returned.
const visibleOrders = computed(() => orders.value)
const emptyOrdersDescription = computed(() => {
  if (orderLoadError.value) return '订单加载失败'
  const selectedTab = MERCHANT_ORDER_TAB_LABELS[activeTab.value]
  return selectedTab ? `暂无${selectedTab}订单` : '暂无订单'
})
const isConfirmedPaid = (order) => Boolean(order?.paid_at) && Number(order.total_amount ?? order.amount ?? 0) > 0
const canRefund = (order) => Boolean(order?.can_refund)


const payable = (order) => Number(order?.total_amount ?? order?.amount ?? 0)
const checkCode = (order) => String(order?.order_no || '').slice(-4).toUpperCase() || '-'
const orderLocation = (order) => Number(order?.table_no) > 0 ? (order.table_label || `${order.table_no}号桌`) : (order?.store?.name || '门店订单')
function productSummary(order) {
  const items = Array.isArray(order?.items) ? order.items : []
  if (!items.length) return '暂无商品明细'
  const total = items.reduce((sum, item) => sum + Number(item.quantity || 0), 0)
  const first = items.slice(0, 2).map((item) => `${item.product_name || item.name || '商品'} ×${item.quantity || 1}`).join('、')
  return `${first} · 共${total}件`
}
function amountLabel(order) {
  if (isConfirmedPaid(order)) return '已确认收款'
  if (order?.status === 'payment_confirming') return '待核对'
  return '应付'
}

function formatTime(time) {
  if (!time) return '-'
  return new Date(time).toLocaleString('zh-CN', {
    month: '2-digit',
    day: '2-digit',
    hour: '2-digit',
    minute: '2-digit'
  })
}

function getOrderType(status) {
  const typeMap = {
    pending: 'warning',
    failed: 'danger',
    payment_confirming: 'warning',
    submitted: 'primary',
    received: 'primary',
    accepted: 'primary',
    preparing: 'primary',
    completed: 'success',
    closed: 'default'
  }
  return typeMap[status] || 'default'
}

function getStatusText(status) {
  const textMap = {
    pending: '待付款',
    failed: '支付失败',
    payment_confirming: '待确认收款',
    submitted: '已提交/后结算',
    received: '已收款待接单',
    accepted: '已接单',
    preparing: '制作中',
    completed: '已完成',
    closed: '已关闭'
  }
  return textMap[status] || status
}

async function loadOrders() {
  const { request, isNew } = orderRequestCoordinator.begin(page.value)
  if (!isNew) return request.promise

  loading.value = true
  orderLoadError.value = false
  request.promise = (async () => {
    try {
      const res = await fetchMerchantOrders(merchantOrderTabParams(activeTab.value, request.page, pageSize))
      if (!orderRequestCoordinator.isCurrent(request)) return

      const data = Array.isArray(res.data?.list) ? res.data.list : (Array.isArray(res.data?.items) ? res.data.items : (Array.isArray(res.data) ? res.data : []))

      if (request.page === 1) {
        orders.value = data
        listStale.value = false
        alertBaselineTotal.value = Number(orderAlerts?.total?.value || 0)
      } else {
        orders.value.push(...data)
      }

      // 页码来自本次请求快照，旧请求不能推进或覆盖新列表的页码。
      if (data.length < pageSize) {
        finished.value = true
      } else {
        page.value = request.page + 1
      }
    } catch (e) {
      if (orderRequestCoordinator.isCurrent(request)) {
        console.error('加载订单失败:', e)
        if (orders.value.length) listStale.value = true
        else orderLoadError.value = true
        showToast('加载失败')
      }
    } finally {
      if (orderRequestCoordinator.finish(request)) {
        loading.value = false
      }
    }
  })()
  return request.promise
}

function viewOrderDetail(id) {
  router.push(`/m/merchant/orders/${id}`)
}

async function acceptOrder(id) {
  await orderGuard.run(id, async () => {
    try {
      await acceptMerchantOrder(id)
      showSuccessToast('已接单')
      await refreshOrders(); orderAlerts?.refresh?.()
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
      await refreshOrders(); orderAlerts?.refresh?.()
    }
  })
}

async function confirmPayment(order) {
  await orderGuard.run(order?.id, async () => {
    try {
      await showConfirmDialog(merchantConfirmPaymentDialog(order, formatCents(payable(order))))
    } catch { return }
    try {
      await confirmMerchantOrderPayment(order.id)
      showSuccessToast('已按门店核对结果确认收款')
      await refreshOrders(); orderAlerts?.refresh?.()
    } catch (e) {
      showFailToast(e.response?.data?.message || '确认收款失败，请刷新订单状态后重试')
      await refreshOrders(); orderAlerts?.refresh?.()
    }
  })
}

async function confirmPaymentAndComplete(order) {
  await orderGuard.run(order?.id, async () => {
    try { await showConfirmDialog({ title: '确认收款并完成', message: `金额 ${formatCents(payable(order))}。请确认已核实收款且菜品已交付，订单将直接完成。` }) } catch { return }
    try { await confirmPaymentAndCompleteMerchantOrder(order.id); showSuccessToast('已确认收款，订单完成') }
    catch (e) { showFailToast(e.response?.data?.message || '操作失败，请刷新后重试') }
    await refreshOrders(); orderAlerts?.refresh?.()
  })
}
const rejectMarkVisible = ref(false)
const rejectMarkOrderId = ref(null)
function openRejectMark(order) {
  rejectMarkOrderId.value = order.id
  rejectMarkVisible.value = true
}
function showRejectDialog(id) {
  currentRejectOrderId.value = id
  rejectReason.value = ''
  rejectDialogVisible.value = true
}

async function beforeRejectClose(action) {
  if (action !== 'confirm') return !orderGuard.busy(currentRejectOrderId.value)
  if (!rejectReason.value.trim()) {
    showToast('请输入拒单原因')
    return false
  }
  let ok = false
  await orderGuard.run(currentRejectOrderId.value, async () => {
    try {
      await closeMerchantOrder(currentRejectOrderId.value, { action: 'reject', reason: rejectReason.value.trim() })
      showSuccessToast('已拒单')
      ok = true
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
    }
    await refreshOrders(); orderAlerts?.refresh?.()
  })
  return true
}

async function completeOrder(id) {
  await orderGuard.run(id, async () => {
    try {
      await completeMerchantOrder(id)
      showSuccessToast('订单已完成')
      await refreshOrders(); orderAlerts?.refresh?.()
    } catch (e) {
      showFailToast(e.response?.data?.message || '操作失败')
      await refreshOrders(); orderAlerts?.refresh?.()
    }
  })
}

function handleRefund(order) {
  currentOrder.value = order
  refundAction.value = 'approve'
  refundReason.value = ''
  refundIdempotencyKey.value = ''
  refundIdempotencyPayload.value = ''
  refundDialogVisible.value = true
}

async function confirmRefund() {
  try {
    if (refundAction.value === 'approve') {
      const orderID = currentOrder.value.id
      const requestPayload = { full: true, reason: '同意退款' }
      const idempotency = getOrCreateRefundIdempotency(orderID, requestPayload, refundIdempotencyKey.value, refundIdempotencyPayload.value)
      if (idempotency.conflict) {
        showFailToast('上一笔退款请求仍待核查或请求内容已改变，请先完成渠道对账。')
        return
      }
      refundIdempotencyKey.value = idempotency.key
      refundIdempotencyPayload.value = idempotency.fingerprint
      const res = await refundMerchantOrder(orderID, { ...requestPayload, idempotency_key: idempotency.key })
      // M-D-02-A：待复核/未知不提示成功、不清幂等键。
      const outcome = refundSubmitOutcome(res?.data)
      if (outcome.kind === 'success') showSuccessToast(outcome.message)
      else showToast(outcome.message)
      if (outcome.clearIdempotency) {
        clearRefundIdempotency(orderID)
        refundIdempotencyKey.value = ''
        refundIdempotencyPayload.value = ''
      }
    } else {
      showToast('拒绝退款暂不可用，订单状态未改变')
      return
    }
    await refreshOrders(); orderAlerts?.refresh?.()
  } catch (e) {
    const message = String(e.response?.data?.message || e.message || '')
    if (refundErrorClearsIdempotency(message)) {
      clearRefundIdempotency(currentOrder.value?.id)
      refundIdempotencyKey.value = ''
      refundIdempotencyPayload.value = ''
    }
    showFailToast(message || '操作失败')
    await refreshOrders(); orderAlerts?.refresh?.()
  }
}

function refreshOrders({ clear = false } = {}) {
  orderRequestCoordinator.invalidate()
  page.value = 1
  finished.value = false
  if (clear) orders.value = []
  loading.value = false
  orderLoadError.value = false
  return loadOrders()
}
const pullController = createPullRefreshController(async () => {
  await refreshOrders()
  return !listStale.value && !orderLoadError.value
})
async function onPullRefresh() {
  pullRefreshing.value = true
  try { await pullController.pull() } finally { pullRefreshing.value = false }
}
async function onBannerRefresh() {
  await onPullRefresh()
  orderAlerts?.refresh?.()
}
const listRefresher = createForegroundRefresher({
  task: () => { if (!rejectDialogVisible.value && !refundDialogVisible.value && busyOrderIds.value.size === 0) refreshOrders() }
})

// 监听 Tab 切换
watch(activeTab, () => {
  refreshOrders({ clear: true })
})

onMounted(() => {
  loadOrders()
  listRefresher.start()
})

onBeforeUnmount(() => {
  listRefresher.stop()
  orderRequestCoordinator.invalidate()
})
</script>

<style scoped>
.merchant-orders { min-height: 100vh; background: #f5f7fa; padding-bottom: 20px; box-sizing: border-box; }
.merchant-orders :deep(.orders-nav .van-nav-bar) { z-index: 30; }
.merchant-orders :deep(.orders-tabs) { position: sticky; top: 46px; z-index: 20; background: #fff; box-shadow: 0 1px 0 #edf0f4; }
.merchant-orders :deep(.orders-tabs .van-tabs__wrap) { background: #fff; }
.empty-orders { padding: 60px 0; }
.order-card { margin: 10px 12px 0; padding: 11px 12px 10px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fff; box-shadow: none; box-sizing: border-box; }
.order-line { display: flex; align-items: center; min-width: 0; }
.order-line--head { justify-content: space-between; gap: 10px; }
.order-head-left { display: flex; align-items: center; gap: 7px; min-width: 0; }
.order-head-left strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 14px; color: #172033; }
.order-line--head time { flex: 0 0 auto; font-size: 12px; color: #8a94a6; font-variant-numeric: tabular-nums; }
.order-products { margin-top: 7px; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-size: 13px; color: #475569; }
.order-meta { gap: 10px; margin-top: 6px; font-size: 12px; color: #7a8494; white-space: nowrap; overflow: hidden; }
.order-head-amount { margin-left: auto; color: #64748b; font-variant-numeric: tabular-nums; }
.order-head-amount strong { font-size: 15px; color: #172033; }
.order-refund { margin-top: 5px; text-align: right; font-size: 12px; color: #b45309; }
.order-actions { display: flex; justify-content: flex-end; gap: 7px; flex-wrap: wrap; margin-top: 9px; }
.order-actions :deep(.van-button) { min-width: 58px; height: 32px; min-height: 32px; padding: 0 11px; border-radius: 9px; }
.confirm-payment-hint { margin: 7px 0 0; font-size: 12px; line-height: 1.5; color: #92400e; }
.new-order-banner{display:block;width:calc(100% - 24px);margin:10px 12px 0;padding:10px;border:1px solid #bfdbfe;border-radius:12px;background:#eff6ff;color:#1d4ed8;font-size:13px}
.list-stale{display:flex;justify-content:space-between;gap:10px;margin:10px 12px 0;padding:9px 12px;border-radius:12px;background:#fffbeb;color:#92400e;font-size:12px}
.list-stale button{border:0;background:none;color:#2563eb}
.refund-content {
  padding: 16px;
}

.refund-content p {
  margin: 0 0 12px;
}
</style>
