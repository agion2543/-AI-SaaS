<template>
  <main class="order-status-page">
    <section class="order-shell">
      <div v-if="accessError" class="panel access-error">
        <el-empty description="订单链接缺少有效的访问凭证，无法读取订单。请使用下单后保存的安全链接；旧的仅含订单号链接已停用。" />
      </div>

      <template v-else>
        <header class="compact-status-bar" :class="statusTone">
          <div class="status-main">
            <div class="status-title-row">
              <h1>{{ statusMeta.title }}</h1>
              <el-tag size="small" :type="statusMeta.tag">{{ paymentState }}</el-tag>
              <el-button text class="refresh-btn" :loading="loading" @click="load">刷新</el-button>
            </div>
            <p class="status-context">{{ storeContext }}</p>
            <p class="status-next">{{ nextStep }}</p>
          </div>
          <div class="status-side">
            <span>{{ amountLabel }}</span>
            <strong>{{ yuan(payableAmount) }}</strong>
            <small v-if="showCheckoutCountdown">剩余 {{ countdownText }}</small>
            <small v-else>{{ paymentState }}</small>
          </div>
        </header>

        <div v-if="loading && !order.order_no" class="panel"><el-skeleton :rows="5" animated /></div>

        <template v-else>
          <section v-if="canUseMerchantQr" class="panel merchant-pay-panel">
            <div class="pay-head">
              <div>
                <strong>向门店付款</strong>
                <p>长按识别商家收款码，款项直接付给门店；平台不收款。</p>
              </div>
              <div class="pay-amount">
                <strong>{{ yuan(payableAmount) }}</strong>
                <span v-if="showCheckoutCountdown">请在 {{ countdownText }} 内付款</span>
                <span v-else>核对金额后付款</span>
              </div>
            </div>
            <div class="merchant-qr-grid" :class="{ single: merchantPayOptions.length === 1 }">
              <article v-for="item in merchantPayOptions" :key="item.key">
                <strong>{{ item.label }}</strong>
                <img
                  :src="qrDisplayUrl(item.value, item.key)"
                  :alt="item.label"
                  @pointerdown="armPaymentReturn"
                  @touchstart.passive="armPaymentReturn"
                  @contextmenu="armPaymentReturn"
                  @click="armPaymentReturn"
                  @error="markMerchantQrBroken(item.key)"
                />
                <small>{{ paymentConfig.account_name || storeName || '商家收款账户' }}</small>
              </article>
            </div>
            <p class="pay-note">付款后返回本页确认；页面不会自动判断到账，商家核对实际收款后才会确认。</p>
          </section>

          <section v-else-if="showMerchantQrMissing" class="panel compact-warning">
            <div>
              <strong>商家收款码未配置或未审核</strong>
              <p>请联系门店确认付款方式或到店付款；本页不会跳转平台收款。</p>
            </div>
            <span v-if="showCheckoutCountdown">剩余 {{ countdownText }}</span>
          </section>

          <section v-else-if="canRetry" class="panel compact-pay-panel">
            <div>
              <strong>{{ status === 'failed' ? '支付未完成，可重新发起' : '订单待支付' }}</strong>
              <p>请在 10 分钟内完成付款；页面回跳本身不代表付款成功。</p>
            </div>
            <el-radio-group v-model="payMode" size="small">
              <el-radio-button label="page">跳转支付宝</el-radio-button>
              <el-radio-button label="qr">扫码支付</el-radio-button>
            </el-radio-group>
          </section>

          <section v-if="order.expired_unpaid" class="panel compact-warning danger">
            <div>
              <strong>订单已过期，未付款</strong>
              <p>超过 10 分钟未完成付款，订单已关闭；请勿再付款，如仍需购买请重新下单。</p>
            </div>
          </section>
          <section v-else-if="checkoutDeadlineReached && isUnpaidCheckout" class="panel compact-warning">
            <div>
              <strong>支付时间已到</strong>
              <p>正在同步服务器订单状态，请勿再次发起付款。</p>
            </div>
          </section>
          <section v-if="paymentReviewRequired" class="panel compact-warning">
            <div>
              <strong>已付款，待人工核对</strong>
              <p>渠道付款已记录；人工核对前暂不自动履约，请勿重复付款。</p>
            </div>
          </section>
          <section v-if="isRefunded" class="panel compact-warning">
            <div>
              <strong>已记录退款 {{ yuan(order.refunded_amount) }}</strong>
              <p>确认后净额 {{ yuan(confirmedNetAmount) }}，具体到账以实际退款方式为准。</p>
            </div>
          </section>

          <section class="panel items-panel">
            <div class="section-head">
              <strong>{{ storeName || '订单商品' }}</strong>
              <span>共 {{ totalQuantity }} 件</span>
            </div>
            <div v-if="items.length" class="item-list">
              <div v-for="(item, index) in items" :key="`${item.product_id || item.name}-${index}`" class="item-row">
                <div class="item-main">
                  <strong>{{ item.name || item.product_name || '商品' }}</strong>
                  <small v-if="item.specification || item.description">{{ item.specification || item.description }}</small>
                </div>
                <span>×{{ item.quantity || 1 }}</span>
                <b>{{ yuan(item.line_amount ?? Number(item.price || 0) * Number(item.quantity || 1)) }}</b>
              </div>
            </div>
            <p v-else class="empty-text">暂无商品明细</p>
            <div class="fee-summary">
              <span>商品金额 <b>{{ yuan(subtotalAmount) }}</b></span>
              <span v-if="Number(order.discount_amount || 0) > 0">优惠 <b class="discount">-{{ yuan(order.discount_amount) }}</b></span>
              <span v-if="Number(order.refunded_amount || 0) > 0">退款 <b>-{{ yuan(order.refunded_amount) }}</b></span>
              <span class="fee-total">{{ amountLabel }} <b>{{ yuan(payableAmount) }}</b></span>
            </div>
          </section>

          <el-collapse v-model="expandedSections" class="detail-collapse">
            <el-collapse-item title="订单信息" name="info">
              <dl class="info-list">
                <div>
                  <dt>订单号</dt>
                  <dd class="order-no-cell">
                    <span :title="order.order_no || ''">{{ shortOrderNo }}</span>
                    <el-button text type="primary" @click="copyOrderNo">复制安全链接</el-button>
                  </dd>
                </div>
                <div><dt>核对码</dt><dd>{{ pickupCode }}</dd></div>
                <div><dt>门店</dt><dd>{{ storeName || '-' }}</dd></div>
                <div v-if="isTableOrder"><dt>桌位</dt><dd>{{ tableLabel }}</dd></div>
                <div><dt>下单时间</dt><dd>{{ formatTime(order.created_at) }}</dd></div>
                <div v-if="order.paid_at"><dt>确认收款</dt><dd>{{ formatTime(order.paid_at) }}</dd></div>
                <div><dt>联系方式</dt><dd>{{ contactPhone || '门店未填写' }}</dd></div>
                <div v-if="order.customer_note || order.remark"><dt>备注</dt><dd>{{ order.customer_note || order.remark }}</dd></div>
                <div><dt>最近刷新</dt><dd>{{ lastLoadedAt || '-' }}</dd></div>
              </dl>
            </el-collapse-item>
            <el-collapse-item title="订单进度" name="progress">
              <ol class="progress-list">
                <li v-for="step in timeline" :key="step.key" :class="{ done: step.done, active: step.active }">
                  <span class="progress-dot"></span>
                  <div><strong>{{ step.title }}</strong><small>{{ step.text }}</small></div>
                  <time>{{ step.time }}</time>
                </li>
              </ol>
            </el-collapse-item>
            <el-collapse-item v-if="canSharePoster" title="分享海报" name="share">
              <div class="share-poster">
                <div>
                  <strong>{{ storeName || '本地好店' }}</strong>
                  <p>{{ posterCopy }}</p>
                  <small>{{ couponRewardText }} · {{ friendCouponText }}</small>
                </div>
                <img :src="posterQrUrl" alt="门店分享二维码" />
              </div>
              <el-button plain @click="copyShareText">复制分享文案</el-button>
            </el-collapse-item>
          </el-collapse>

          <section v-if="canCancelOrder" class="panel cancel-order-row"><span>暂不付款可取消，优惠券和桌台占用会释放。</span><el-button plain type="danger" :loading="cancelling" @click="cancelOrder">取消订单</el-button></section>
          <p v-else-if="status === 'payment_confirming'" class="cancel-hint">已标记付款，不能直接取消；如需取消请联系商家核对。</p>
          <div class="bottom-action-bar">
            <el-button plain @click="secondaryAction">{{ secondaryLabel }}</el-button>
            <el-button
              type="primary"
              :loading="primaryLoading"
              :disabled="primaryDisabled"
              @click="primaryAction"
            >
              {{ primaryLabel }}
            </el-button>
          </div>
        </template>
      </template>
    </section>

    <el-dialog v-model="qrDialogVisible" title="支付宝扫码支付" width="min(420px, 92vw)">
      <div class="qr-wrap">
        <img :src="qrImageUrl" alt="支付宝扫码支付" />
        <p>请使用支付宝扫码完成支付；付款后本页会刷新渠道状态。</p>
      </div>
    </el-dialog>
  </main>
</template>

<script setup>
import { computed, onBeforeUnmount, onMounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  cancelCustomerOrder,
  createCustomerOrderShare,
  fetchCustomerOrder,
  markCustomerOrderPaid,
  retryCustomerOrderPayment
} from '../../api/modules'
import { captureCustomerOrderAccessToken, customerOrderAccessLink, getCustomerOrderAccessToken, stripCustomerOrderAccessTokenFromUrl } from '../../utils/customerOrderAccess'
import { checkoutExpiryTimestamp, isCheckoutDeadlineReached, isUnpaidCheckoutOrder } from '../../utils/customerOrderExpiry.js'
import {
  isMerchantQrPayableOrder,
  merchantQrPaymentState,
  shouldPromptMerchantQrPaymentReturn,
  truncatedOrderNo
} from '../../utils/customerOrderPayment.js'
import { readTableAccess } from '../../utils/tableCustomer'

const route = useRoute()
const router = useRouter()
const loading = ref(false)
const accessError = ref('')
const retrying = ref(false)
const markingPaid = ref(false)
const cancelling = ref(false)
const sharing = ref(false)
const order = ref({})
const paymentConfig = ref({})
const brokenMerchantQrs = ref({})
const lastLoadedAt = ref('')
const previousStatus = ref('')
const checkoutExpiredLocally = ref(false)
const payMode = ref('page')
const qrDialogVisible = ref(false)
const qrImageUrl = ref('')
const shareCampaign = ref({})
const expandedSections = ref([])
const nowMs = ref(Date.now())
const paymentReturnArmed = ref(false)
const paymentReturnPromptOpen = ref(false)
let pollTimer = null
let pollAttempts = 0
let clockTimer = null

const orderNo = computed(() => route.params.orderNo || route.query.orderNo || '')
const isPayReturn = computed(() => route.query.from === 'pay_return')
const status = computed(() => order.value.status || 'pending')
const items = computed(() => Array.isArray(order.value.items) ? order.value.items : [])
const storeId = computed(() => order.value.store_id || order.value.store?.id)
const storeName = computed(() => order.value.store_name || order.value.store?.name || '')
const isTableOrder = computed(() => Number(order.value.table_no || 0) > 0)
const tableLabel = computed(() => order.value.table_label || (order.value.table_no ? `${order.value.table_no}号桌` : ''))
const storeContext = computed(() => [storeName.value || '门店订单', tableLabel.value].filter(Boolean).join(' · '))
const contactPhone = computed(() => order.value.store?.contact_phone || paymentConfig.value.contact_phone || '')
const isRefunded = computed(() => Number(order.value.refunded_amount || 0) > 0)
const payableAmount = computed(() => Number(order.value.total_amount ?? order.value.amount ?? 0))
const subtotalAmount = computed(() => Number(order.value.subtotal_amount ?? payableAmount.value + Number(order.value.discount_amount || 0)))
const isUnpaidCheckout = computed(() => isUnpaidCheckoutOrder(order.value))
const checkoutExpireAt = computed(() => checkoutExpiryTimestamp(order.value))
const checkoutDeadlineReached = computed(() => isUnpaidCheckout.value && (checkoutExpiredLocally.value || nowMs.value >= checkoutExpireAt.value || isCheckoutDeadlineReached(order.value)))
const showCheckoutCountdown = computed(() => isUnpaidCheckout.value && checkoutExpireAt.value !== null && !checkoutDeadlineReached.value)
const countdownText = computed(() => {
  if (!checkoutExpireAt.value) return ''
  const seconds = Math.max(0, Math.ceil((checkoutExpireAt.value - nowMs.value) / 1000))
  return `${String(Math.floor(seconds / 60)).padStart(2, '0')}:${String(seconds % 60).padStart(2, '0')}`
})
const isConfirmedPaid = computed(() => Boolean(order.value.paid_at) && payableAmount.value > 0)
const paymentReviewRequired = computed(() => Boolean(order.value.payment_review_required))
const confirmedNetAmount = computed(() => isConfirmedPaid.value ? Math.max(payableAmount.value - Number(order.value.refunded_amount || 0), 0) : 0)
const totalQuantity = computed(() => items.value.reduce((sum, item) => sum + Number(item.quantity || 0), 0))
const pickupCode = computed(() => String(order.value.order_no || '').slice(-4).toUpperCase() || '-')
const shortOrderNo = computed(() => truncatedOrderNo(order.value.order_no))
const merchantPayOptions = computed(() => {
  const options = []
  if (paymentConfig.value.wechat_qr_code) options.push({ key: 'wechat', label: '微信收款码', value: paymentConfig.value.wechat_qr_code })
  if (paymentConfig.value.alipay_qr_code) options.push({ key: 'alipay', label: '支付宝收款码', value: paymentConfig.value.alipay_qr_code })
  return options
})
const canUseMerchantQr = computed(() => !checkoutDeadlineReached.value && isMerchantQrPayableOrder(order.value, merchantPayOptions.value.length))
const showMerchantQrMissing = computed(() => {
  if (payableAmount.value <= 0 || order.value.paid_at || order.value.expired_unpaid || checkoutDeadlineReached.value) return false
  if (['submitted', 'preparing'].includes(status.value)) return merchantPayOptions.value.length === 0
  return status.value === 'pending' && order.value.payment_channel === 'merchant_qr' && merchantPayOptions.value.length === 0
})
const canRetry = computed(() => isUnpaidCheckout.value && !checkoutDeadlineReached.value && !isTableOrder.value)
const canCancelOrder = computed(() => ['pending','failed'].includes(status.value) && !order.value.paid_at && !checkoutDeadlineReached.value)
const tableAccess = computed(() => isTableOrder.value ? readTableAccess(window.sessionStorage, storeId.value, order.value.table_no) : null)
const canContinueAddDishes = computed(() => isTableOrder.value && status.value === 'completed' && Boolean(tableAccess.value))
const canAppendItems = computed(() => !isTableOrder.value && ['submitted', 'preparing'].includes(status.value) && !order.value.paid_at && Boolean(storeId.value))
const canRequestShare = computed(() => ['received', 'accepted', 'completed'].includes(status.value) && Boolean(order.value.paid_at))
const canSharePoster = computed(() => canRequestShare.value && Boolean(shareCampaign.value.share_code))
const paymentState = computed(() => merchantQrPaymentState(order.value))
const amountLabel = computed(() => {
  if (payableAmount.value <= 0) return '应付金额'
  if (order.value.paid_at) return '已确认金额'
  if (status.value === 'payment_confirming') return '待核对金额'
  return '应付金额'
})
const statusMap = {
  pending: { title: '待支付', tag: 'warning' },
  failed: { title: '支付未完成', tag: 'danger' },
  submitted: { title: '订单已提交', tag: 'primary' },
  preparing: { title: '商家处理中', tag: 'success' },
  payment_confirming: { title: '待商家确认收款', tag: 'warning' },
  received: { title: '商家处理中', tag: 'success' },
  accepted: { title: '商家已接单', tag: 'success' },
  completed: { title: '订单已完成', tag: 'success' },
  closed: { title: '订单已关闭', tag: 'info' }
}
const statusMeta = computed(() => {
  if (paymentReviewRequired.value) return { title: '已付款，待人工核对', tag: 'warning' }
  if (order.value.expired_unpaid) return { title: '订单已过期', tag: 'info' }
  if (checkoutDeadlineReached.value && isUnpaidCheckout.value) return { title: '支付时间已到', tag: 'info' }
  if (isRefunded.value && order.value.refund_status === 'full') return { title: '订单已退款', tag: 'warning' }
  return statusMap[status.value] || statusMap.received
})
const statusTone = computed(() => ({
  waiting: canUseMerchantQr.value || canRetry.value || showMerchantQrMissing.value || status.value === 'payment_confirming',
  done: ['received', 'accepted', 'preparing', 'completed'].includes(status.value),
  danger: status.value === 'failed' || order.value.expired_unpaid
}))
const nextStep = computed(() => {
  if (canUseMerchantQr.value) return '长按识别付款后，点下方按钮通知商家核对。'
  if (showMerchantQrMissing.value) return '商家收款码暂不可用，请联系门店或到店付款。'
  if (canRetry.value) return '在倒计时结束前完成付款，订单会自动同步。'
  if (status.value === 'payment_confirming') return '已通知商家核对，请勿重复付款；确认后本页自动更新。'
  if (canContinueAddDishes.value) return '本单已完成，可继续加菜。'
  if (canAppendItems.value) return '订单进行中，可返回门店继续选购。'
  if (order.value.expired_unpaid) return '订单已关闭且未付款，请重新下单。'
  if (status.value === 'completed') return '感谢下单，欢迎再次光临。'
  return '商家处理进度会在本页更新。'
})
const primaryLabel = computed(() => {
  if (canUseMerchantQr.value) return '我已付款，通知商家核对'
  if (canRetry.value) return status.value === 'failed' ? '重新支付' : '继续支付'
  if (canContinueAddDishes.value) return '继续加菜'
  if (canAppendItems.value) return '继续选购'
  if (status.value === 'payment_confirming') return '刷新收款状态'
  if (order.value.expired_unpaid) return '重新下单'
  return '返回门店'
})
const secondaryLabel = computed(() => {
  if ((canUseMerchantQr.value || showMerchantQrMissing.value) && tableAccess.value) return '返回继续加菜'
  if (canUseMerchantQr.value || showMerchantQrMissing.value || canRetry.value) return '返回门店'
  return contactPhone.value ? '联系门店' : '返回门店'
})
const primaryLoading = computed(() => markingPaid.value || retrying.value || (status.value === 'payment_confirming' && loading.value))
const primaryDisabled = computed(() => !storeId.value && ['返回门店', '重新下单'].includes(primaryLabel.value))
const storeUrl = computed(() => {
  if (!storeId.value) return window.location.href
  const code = shareCampaign.value.share_code
  return `${window.location.origin}/customer/store/${storeId.value}${code ? `?share_code=${encodeURIComponent(code)}` : ''}`
})
const posterQrUrl = computed(() => buildQrImage(storeUrl.value))
const posterCopy = computed(() => shareCampaign.value.poster_copy || `我刚在${storeName.value || '这家本地好店'}下单，扫码看看有没有你的专属优惠。`)
const friendCouponText = computed(() => Number(order.value.discount_amount || 0) > 0 ? '好友到店优惠' : '到店立减券')
const couponRewardText = computed(() => shareCampaign.value.reward_text || '返券')
const timeline = computed(() => {
  const rank = { pending: 1, failed: 1, submitted: 2, received: 2, preparing: 3, payment_confirming: 3, accepted: 3, completed: 4, closed: 4 }
  const current = rank[status.value] || 1
  return [
    { key: 'created', title: '订单创建', text: '顾客已提交订单', time: formatTime(order.value.created_at), done: current >= 1, active: current === 1 },
    { key: 'paid', title: order.value.paid_at ? '商家确认收款' : '付款确认', text: order.value.paid_at ? '款项已由商家或渠道确认' : '待付款或待商家核对', time: order.value.paid_at ? formatTime(order.value.paid_at) : '-', done: current >= 2, active: current === 2 },
    { key: 'accepted', title: status.value === 'payment_confirming' ? '等待商家核对' : '商家处理', text: status.value === 'payment_confirming' ? '请勿重复付款' : '门店处理或履约', time: logTime('accepted') || logTime('auto_accepted'), done: current >= 3, active: current === 3 },
    { key: 'completed', title: status.value === 'closed' ? '订单关闭' : '订单完成', text: status.value === 'closed' ? '订单已关闭' : '商品或服务完成', time: logTime(status.value === 'closed' ? 'closed' : 'completed'), done: current >= 4, active: current === 4 }
  ]
})

const paymentReturnStorageKey = () => `merchant-qr-return:${orderNo.value}`
const armPaymentReturn = () => {
  if (!canUseMerchantQr.value) return
  paymentReturnArmed.value = true
  try { window.sessionStorage.setItem(paymentReturnStorageKey(), '1') } catch { /* ignore */ }
}
const clearPaymentReturnArm = () => {
  paymentReturnArmed.value = false
  try { window.sessionStorage.removeItem(paymentReturnStorageKey()) } catch { /* ignore */ }
}
const restorePaymentReturnArm = () => {
  try { paymentReturnArmed.value = window.sessionStorage.getItem(paymentReturnStorageKey()) === '1' } catch { paymentReturnArmed.value = false }
}

const load = async () => {
  if (!orderNo.value) return
  const accessToken = captureCustomerOrderAccessToken(orderNo.value, route)
  if (!accessToken) {
    accessError.value = 'missing'
    order.value = {}
    stopPolling()
    return
  }
  accessError.value = ''
  loading.value = true
  try {
    const res = await fetchCustomerOrder(orderNo.value)
    const nextOrder = res.data.order || {}
    if (previousStatus.value && nextOrder.status && previousStatus.value !== nextOrder.status) {
      ElMessage.success(`订单状态已更新：${statusMap[nextOrder.status]?.title || nextOrder.status}`)
    }
    previousStatus.value = nextOrder.status || previousStatus.value
    order.value = nextOrder
    paymentConfig.value = res.data.payment_config || paymentConfig.value || {}
    lastLoadedAt.value = new Date().toLocaleTimeString('zh-CN', { hour12: false })
    if (!canUseMerchantQr.value) clearPaymentReturnArm()
    if (['pending', 'failed', 'submitted', 'preparing', 'payment_confirming', 'received', 'accepted'].includes(status.value)) {
      startPolling(status.value)
    } else {
      stopPolling()
      qrDialogVisible.value = false
      ensureShareCampaign()
    }
  } catch (err) {
    if (err.response?.status === 404) {
      accessError.value = 'invalid'
      order.value = {}
      stopPolling()
    } else {
      ElMessage.error(err.response?.data?.message || '订单加载失败')
    }
  } finally {
    loading.value = false
  }
}

const markPaid = async (options = {}) => {
  if (!orderNo.value || !canUseMerchantQr.value || markingPaid.value) return
  if (!options.skipConfirm) {
    try {
      await ElMessageBox.confirm(
        `请确认已向门店付款 ${yuan(payableAmount.value)}。提交后仅通知商家核对，页面不会自动判断到账；商家确认实际收款后订单才会继续处理。`,
        '确认已付款？',
        { confirmButtonText: '已付款，通知商家', cancelButtonText: '还没付款', type: 'warning' }
      )
    } catch {
      return
    }
  }
  markingPaid.value = true
  try {
    const res = await markCustomerOrderPaid(orderNo.value)
    order.value = res.data.order || order.value
    paymentConfig.value = res.data.payment_config || paymentConfig.value
    clearPaymentReturnArm()
    ElMessage.success('已通知商家核对收款，请勿重复付款')
    startPolling('payment_confirming')
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '通知商家失败')
  } finally {
    markingPaid.value = false
  }
}

const promptPaymentReturn = async () => {
  if (paymentReturnPromptOpen.value) return
  await load()
  if (!shouldPromptMerchantQrPaymentReturn({
    armed: paymentReturnArmed.value,
    order: order.value,
    merchantQrCount: merchantPayOptions.value.length,
    deadlineReached: checkoutDeadlineReached.value,
    promptOpen: paymentReturnPromptOpen.value
  })) return
  paymentReturnPromptOpen.value = true
  try {
    await ElMessageBox.confirm(
      `如果已向门店付款 ${yuan(payableAmount.value)}，请选择“已付款”通知商家核对；页面不会自动判断到账。`,
      '已完成付款？',
      { confirmButtonText: '已付款', cancelButtonText: '还没付款', type: 'warning' }
    )
    clearPaymentReturnArm()
    await markPaid({ skipConfirm: true })
  } catch {
    clearPaymentReturnArm()
  } finally {
    paymentReturnPromptOpen.value = false
  }
}
const onVisibilityChange = () => {
  if (document.visibilityState === 'visible') promptPaymentReturn()
}
const onPageShow = () => promptPaymentReturn()

const retryPay = async () => {
  if (!orderNo.value || !canRetry.value || retrying.value) return
  retrying.value = true
  try {
    const res = await retryCustomerOrderPayment(orderNo.value, { pay_mode: payMode.value })
    order.value = res.data.order || order.value
    const payment = res.data.payment
    if (payment?.mode === 'qr' && payment.qr_code) {
      qrImageUrl.value = buildQrImage(payment.qr_code)
      qrDialogVisible.value = true
      startPolling('qr')
      return
    }
    const paymentUrl = payment?.payment_url || payment?.payment_form || payment?.form
    if (paymentUrl) submitAlipayPage(paymentUrl)
  } catch (err) {
    ElMessage.error(err.response?.data?.message || '重新支付失败')
  } finally {
    retrying.value = false
  }
}
const cancelOrder = async () => {
  if (!canCancelOrder.value || cancelling.value) return
  try { await ElMessageBox.confirm('仅未付款订单可取消。取消后锁定优惠券和桌台占用会释放。', '取消订单？', { confirmButtonText: '确认取消', cancelButtonText: '暂不取消', type: 'warning' }) } catch { return }
  cancelling.value = true
  try { const res = await cancelCustomerOrder(orderNo.value); order.value = res.data.order || order.value; clearPaymentReturnArm(); stopPolling(); ElMessage.success('订单已取消') }
  catch (err) { ElMessage.error(err.response?.data?.message || '取消失败，请联系商家'); await load() }
  finally { cancelling.value = false }
}
const ensureShareCampaign = async () => {
  if (!canRequestShare.value || !orderNo.value || shareCampaign.value.share_code || sharing.value) return
  sharing.value = true
  try {
    const res = await createCustomerOrderShare(orderNo.value)
    shareCampaign.value = res.data.campaign || {}
  } catch {
    shareCampaign.value = {}
  } finally {
    sharing.value = false
  }
}
const submitAlipayPage = (paymentUrl) => {
  if (paymentUrl.trim().startsWith('<form')) {
    document.open()
    document.write(paymentUrl)
    document.close()
    document.querySelector('form')?.submit()
    return
  }
  window.location.href = paymentUrl
}
const startPolling = () => {
  if (pollTimer) return
  pollAttempts = 0
  pollTimer = window.setInterval(() => {
    pollAttempts += 1
    load()
    if (pollAttempts >= 120) stopPolling()
  }, 3000)
}
const stopPolling = () => {
  if (pollTimer) window.clearInterval(pollTimer)
  pollTimer = null
  pollAttempts = 0
}
const continueAddDishes = () => {
  if (!tableAccess.value) return
  router.push({ path: `/customer/store/${tableAccess.value.storeId}`, query: { table_no: tableAccess.value.tableNo, table_code: tableAccess.value.tableCode } })
}
const backStore = () => { if (storeId.value) router.push(`/customer/store/${storeId.value}`) }
const continueOrder = () => {
  if (storeId.value && order.value.order_no) router.push(`/customer/store/${storeId.value}?active_order=${encodeURIComponent(order.value.order_no)}`)
}
const callStore = () => { if (contactPhone.value) window.location.href = `tel:${contactPhone.value}` }
const primaryAction = () => {
  if (canUseMerchantQr.value) return markPaid()
  if (canRetry.value) return retryPay()
  if (canContinueAddDishes.value) return continueAddDishes()
  if (canAppendItems.value) return continueOrder()
  if (status.value === 'payment_confirming') return load()
  return backStore()
}
const secondaryAction = () => {
  if ((canUseMerchantQr.value || showMerchantQrMissing.value) && tableAccess.value) return continueAddDishes()
  if (canUseMerchantQr.value || showMerchantQrMissing.value || canRetry.value) return backStore()
  if (contactPhone.value) return callStore()
  return backStore()
}
const copyShareText = async () => {
  try {
    await navigator.clipboard.writeText(`${posterCopy.value}\n${storeUrl.value}`)
    ElMessage.success('分享文案已复制')
  } catch {
    ElMessage.warning('复制失败，请手动复制页面链接')
  }
}
const copyOrderNo = async () => {
  if (!order.value.order_no) return
  const accessToken = getCustomerOrderAccessToken(order.value.order_no)
  if (!accessToken) {
    ElMessage.error('无法生成安全订单链接，请重新打开下单后的订单页面')
    return
  }
  try {
    await navigator.clipboard.writeText(customerOrderAccessLink(order.value.order_no, accessToken))
    ElMessage.success('安全订单链接已复制；链接包含访问凭证，请勿公开分享')
  } catch {
    ElMessage.warning('复制失败，请检查浏览器剪贴板权限')
  }
}
const logTime = (action) => {
  const logs = Array.isArray(order.value.operation_logs) ? order.value.operation_logs : []
  const log = logs.find((item) => item.action === action)
  return log?.time ? formatTime(log.time) : '-'
}
const buildQrImage = (value) => `https://api.qrserver.com/v1/create-qr-code/?size=260x260&data=${encodeURIComponent(value)}`
const qrDisplayUrl = (value, key = '') => {
  const text = String(value || '').trim()
  if (!text) return ''
  if (key && brokenMerchantQrs.value[key]) return buildQrImage(text)
  if (text.startsWith('data:image/')) return text
  if (/\.(png|jpe?g|webp|gif|svg)(\?.*)?$/i.test(text)) return text
  return buildQrImage(text)
}
const markMerchantQrBroken = (key) => { brokenMerchantQrs.value = { ...brokenMerchantQrs.value, [key]: true } }
const yuan = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
const formatTime = (value) => value ? new Date(value).toLocaleString('zh-CN', { hour12: false }) : '-'

onMounted(() => {
  const accessToken = captureCustomerOrderAccessToken(orderNo.value, route)
  if (!accessToken) {
    accessError.value = 'missing'
    return
  }
  stripCustomerOrderAccessTokenFromUrl()
  restorePaymentReturnArm()
  clockTimer = window.setInterval(() => {
    nowMs.value = Date.now()
    if (showCheckoutCountdown.value && checkoutExpireAt.value && nowMs.value >= checkoutExpireAt.value) {
      checkoutExpiredLocally.value = true
      load()
    }
  }, 1000)
  document.addEventListener('visibilitychange', onVisibilityChange)
  window.addEventListener('pageshow', onPageShow)
  load()
})
onBeforeUnmount(() => {
  stopPolling()
  if (clockTimer) window.clearInterval(clockTimer)
  document.removeEventListener('visibilitychange', onVisibilityChange)
  window.removeEventListener('pageshow', onPageShow)
})
</script>

<style scoped>
.order-status-page { min-height: 100vh; padding: 12px 12px calc(84px + env(safe-area-inset-bottom)); color: #172033; background: #f4f6f9; }
.order-shell { width: min(760px, 100%); margin: 0 auto; display: grid; gap: 10px; }
.panel, .compact-status-bar, .detail-collapse { border: 1px solid #e2e8f0; border-radius: 14px; background: #fff; }
.compact-status-bar { display: flex; justify-content: space-between; gap: 16px; padding: 14px 16px; border-left: 4px solid #2563eb; }
.compact-status-bar.waiting { border-left-color: #d97706; }
.compact-status-bar.done { border-left-color: #16a34a; }
.compact-status-bar.danger { border-left-color: #dc2626; }
.status-main { min-width: 0; }
.status-title-row { display: flex; align-items: center; gap: 8px; flex-wrap: wrap; }
.status-title-row h1 { margin: 0; font-size: 20px; line-height: 1.25; }
.refresh-btn { margin-left: auto; }
.status-context { margin: 5px 0 0; color: #475569; font-size: 13px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; }
.status-next { margin: 3px 0 0; color: #64748b; font-size: 13px; line-height: 1.45; }
.status-side { flex: 0 0 auto; text-align: right; display: grid; align-content: start; gap: 2px; }
.status-side span, .status-side small { color: #64748b; font-size: 12px; }
.status-side strong { font-size: 24px; line-height: 1.15; font-variant-numeric: tabular-nums; }
.status-side small { color: #b45309; font-weight: 700; }
.panel { padding: 14px 16px; }
.cancel-order-row{display:flex;align-items:center;justify-content:space-between;gap:12px;color:#64748b;font-size:13px}.cancel-hint{margin:0;color:#b45309;font-size:13px}
.access-error { padding: 8px; }
.merchant-pay-panel { padding-bottom: 12px; }
.pay-head, .section-head, .compact-warning, .compact-pay-panel { display: flex; align-items: flex-start; justify-content: space-between; gap: 14px; }
.pay-head strong, .section-head strong { font-size: 16px; }
.pay-head p, .compact-warning p, .compact-pay-panel p, .pay-note { margin: 4px 0 0; color: #64748b; font-size: 13px; line-height: 1.5; }
.pay-amount { text-align: right; display: grid; gap: 2px; }
.pay-amount strong { font-size: 22px; }
.pay-amount span { color: #b45309; font-size: 12px; font-weight: 700; }
.merchant-qr-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin-top: 12px; }
.merchant-qr-grid.single { grid-template-columns: minmax(0, 260px); justify-content: center; }
.merchant-qr-grid article { display: grid; justify-items: center; gap: 6px; padding: 10px; border: 1px solid #e2e8f0; border-radius: 12px; background: #fbfcfe; }
.merchant-qr-grid img { width: min(210px, 100%); aspect-ratio: 1; object-fit: contain; background: #fff; }
.merchant-qr-grid small { color: #64748b; }
.pay-note { text-align: center; }
.compact-warning { border-color: #f2d5a0; background: #fffaf0; }
.compact-warning.danger { border-color: #fecaca; background: #fff7f7; }
.compact-warning > span { color: #b45309; font-weight: 800; white-space: nowrap; }
.section-head span { color: #64748b; font-size: 13px; }
.item-list { margin-top: 8px; }
.item-row { display: grid; grid-template-columns: minmax(0, 1fr) 42px 82px; align-items: center; gap: 10px; padding: 9px 0; border-top: 1px solid #eef2f7; font-size: 14px; }
.item-main { min-width: 0; display: grid; gap: 2px; }
.item-main strong { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.item-main small { color: #64748b; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
.item-row span { color: #64748b; text-align: right; }
.item-row b { text-align: right; font-variant-numeric: tabular-nums; }
.empty-text { color: #64748b; font-size: 13px; }
.fee-summary { display: flex; flex-wrap: wrap; justify-content: flex-end; gap: 8px 16px; padding-top: 10px; border-top: 1px solid #e2e8f0; color: #64748b; font-size: 13px; }
.fee-summary b { color: #172033; }
.fee-summary .discount { color: #dc2626; }
.fee-total b { font-size: 17px; }
.detail-collapse { overflow: hidden; }
.detail-collapse :deep(.el-collapse-item__header) { padding: 0 16px; font-weight: 700; }
.detail-collapse :deep(.el-collapse-item__wrap) { border-bottom: 0; }
.detail-collapse :deep(.el-collapse-item__content) { padding: 4px 16px 14px; }
.info-list { margin: 0; display: grid; gap: 8px; font-size: 13px; }
.info-list > div { display: grid; grid-template-columns: 82px minmax(0, 1fr); gap: 12px; }
.info-list dt { color: #64748b; }
.info-list dd { margin: 0; overflow-wrap: anywhere; }
.order-no-cell { display: flex; align-items: center; gap: 8px; }
.progress-list { margin: 0; padding: 0; list-style: none; display: grid; gap: 10px; }
.progress-list li { display: grid; grid-template-columns: 12px minmax(0, 1fr) auto; gap: 10px; align-items: start; color: #94a3b8; font-size: 13px; }
.progress-list li.done { color: #334155; }
.progress-dot { width: 9px; height: 9px; margin-top: 5px; border-radius: 50%; background: #cbd5e1; }
.progress-list li.done .progress-dot { background: #2563eb; }
.progress-list small { display: block; color: #64748b; margin-top: 2px; }
.progress-list time { color: #64748b; white-space: nowrap; }
.share-poster { display: flex; justify-content: space-between; gap: 16px; align-items: center; margin-bottom: 10px; }
.share-poster p { color: #475569; line-height: 1.55; }
.share-poster img { width: 112px; height: 112px; object-fit: contain; }
.bottom-action-bar { position: fixed; left: 50%; bottom: 0; z-index: 20; width: min(760px, 100%); transform: translateX(-50%); display: grid; grid-template-columns: minmax(120px, .8fr) minmax(180px, 1.4fr); gap: 10px; padding: 10px 12px calc(10px + env(safe-area-inset-bottom)); border-top: 1px solid #e2e8f0; background: rgba(255,255,255,.96); backdrop-filter: blur(10px); }
.bottom-action-bar .el-button { height: 44px; margin: 0; font-weight: 700; }
.qr-wrap { display: grid; justify-items: center; gap: 10px; text-align: center; }
.qr-wrap img { width: min(280px, 80vw); aspect-ratio: 1; object-fit: contain; }
.qr-wrap p { margin: 0; color: #64748b; line-height: 1.55; }
@media (max-width: 560px) {
  .order-status-page { padding: 8px 8px calc(78px + env(safe-area-inset-bottom)); }
  .compact-status-bar, .panel { padding: 12px; border-radius: 12px; }
  .status-title-row h1 { font-size: 18px; }
  .status-side strong { font-size: 20px; }
  .merchant-qr-grid { gap: 8px; }
  .merchant-qr-grid article { padding: 8px 4px; }
  .compact-pay-panel { display: grid; }
  .bottom-action-bar { grid-template-columns: .85fr 1.35fr; }
}
</style>
