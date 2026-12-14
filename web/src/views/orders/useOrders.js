import { computed, reactive, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  createAdminMerchantFollowUp,
  exportAdminOrders,
  fetchOrders,
  fetchPayments,
  fetchRefunds,
  refundAdminOrder
} from '../../api/modules'
import { clearRefundIdempotency, getOrCreateRefundIdempotency } from '../../utils/refundIdempotency'
import { refundRecordStatusLabel, refundRecordStatusType, refundSubmitMessage } from '../../utils/refundReview'
import { useAuthStore } from '../../stores/auth'
import { downloadBlob } from '../../utils/download'
import { createLatestRequestGuard } from '../../utils/latestRequest'

// 订单与支付共享逻辑：订单财务页与异常中心页共用。
// 由 OrdersView.vue 的 <script setup> 原样迁移：接口、计算逻辑、权限口径、
// 金额口径（整数分）均未改；各页在 onMounted 里调用 load()。
export function useOrders() {

  const auth = useAuthStore()
  const orders = ref([])
  const route = useRoute()
  const router = useRouter()
  const payments = ref([])
  const refunds = ref([])
  const loading = ref(false)
  const hasLoaded = ref(false)
  const loadErrors = reactive({ orders: '', payments: '', refunds: '' })
  const loadedModules = reactive({ orders: false, payments: false, refunds: false })
  const loadGuard = createLatestRequestGuard()
  const exporting = ref(false)
  const includeContact = ref(false)
  const refundDialogVisible = ref(false)
  const refundSaving = ref(false)
  const refundOrder = ref(null)
  const refundIdempotencyKey = ref('')
  const refundIdempotencyPayload = ref('')
  const refundForm = reactive({ full: true, amount_yuan: 0, reason: '' })
  const filters = reactive({ dateRange: [], keyword: '', orderType: '', status: '', exception: '' })

  const filteredOrders = computed(() => orders.value.filter((item) => matchOrderFilters(item)))
  const filteredPayments = computed(() => payments.value.filter((item) => {
    if (!matchDate(item.created_at)) return false
    const text = `${item.transaction_no || ''} ${item.order?.order_no || ''} ${item.order?.merchant?.name || ''}`.toLowerCase()
    return !filters.keyword || text.includes(filters.keyword.toLowerCase())
  }))
  const paymentExceptionRows = computed(() => filteredPayments.value.filter((item) => ['duplicate_success', 'late_success_exception', 'paid_review_required'].includes(item.status)))
  const paymentExceptionSummary = computed(() => {
    const summary = paymentExceptionRows.value.slice(0, 3).map((item) => {
    const status = item.status === 'duplicate_success' ? '重复收款异常' : '已付款，待人工核对'
    const amount = `¥${(Number(item.amount || 0) / 100).toFixed(2)}`
    return `订单 ${item.order?.order_no || item.order_id}｜交易 ${item.transaction_no}｜${amount}｜${status}，待人工对账`
    }).join('；')
    const hasLatePayment = paymentExceptionRows.value.some((item) => ['late_success_exception', 'paid_review_required'].includes(item.status))
    if (!hasLatePayment) return summary
    return `${summary}。订单不会自动进入履约；人工核对前不自动退款或开通权益。`
  })
  const filteredRefunds = computed(() => refunds.value.filter((item) => {
    if (!matchDate(item.created_at)) return false
    const text = `${item.refund_no || ''} ${item.order?.order_no || ''} ${item.order?.merchant?.name || ''}`.toLowerCase()
    return !filters.keyword || text.includes(filters.keyword.toLowerCase())
  }))
  const isConfirmedPaid = (row) => Boolean(row?.paid_at) && Number(row.total_amount ?? row.amount ?? 0) > 0
  const refundableAmount = computed(() => {
    const row = refundOrder.value || {}
    return Math.max(Number(row.total_amount ?? row.amount ?? 0) - Number(row.refunded_amount || 0), 0)
  })
  const platformSubscriptionIncome = computed(() => filteredOrders.value
    .filter((item) => item.order_type === 'merchant_subscription' && item.status === 'paid' && Boolean(item.paid_at))
    .reduce((sum, item) => sum + Number(item.total_amount ?? item.amount ?? 0), 0))
  const pendingSubscriptionOrders = computed(() => filteredOrders.value
    .filter((item) => item.order_type === 'merchant_subscription' && item.status === 'pending')
    .sort((a, b) => dateValue(b.created_at) - dateValue(a.created_at)))
  const customerTradeIncome = computed(() => filteredOrders.value
    .filter((item) => item.order_type === 'store_order' && isConfirmedPaid(item))
    .reduce((sum, item) => sum + Number(item.total_amount ?? item.amount ?? 0), 0))
  const totalRefunded = computed(() => filteredRefunds.value.filter((item) => item.status === 'success').reduce((sum, item) => sum + Number(item.amount || 0), 0))
  // 纯展示净额：不截断，退款大于交易时为负；不影响 refundableAmount 可退额度下限与结算。
  const customerTradeNet = computed(() => customerTradeIncome.value - totalRefunded.value)
  const allExceptionOrders = computed(() => orders.value
    .filter((item) => (item.order_type === 'store_order' || item.payment_review_required) && exceptionTags(item).length)
    .sort((a, b) => exceptionLevel(b).score - exceptionLevel(a).score || dateValue(b.created_at) - dateValue(a.created_at)))
  const exceptionOrders = computed(() => filteredOrders.value
    .filter((item) => (item.order_type === 'store_order' || item.payment_review_required) && exceptionTags(item).length)
    .sort((a, b) => exceptionLevel(b).score - exceptionLevel(a).score || dateValue(b.created_at) - dateValue(a.created_at)))
  const exceptionQuickFilters = computed(() => [
    { label: '全部异常', value: '', count: allExceptionOrders.value.length, hint: '按风险优先展示' },
    { label: '订阅待确认', value: 'subscription_pending', count: orders.value.filter((item) => item.order_type === 'merchant_subscription' && item.status === 'pending').length, hint: '平台收款码待核对' },
    { label: '支付异常', value: 'payment', count: orders.value.filter((item) => item.order_type === 'store_order' && ['pending', 'failed'].includes(item.status)).length, hint: '待支付或支付失败' },
    { label: '付款待核对', value: 'payment_review', count: orders.value.filter((item) => item.payment_review_required).length, hint: '渠道已确认付款，订单关闭待人工核对' },
    { label: '待接单', value: 'received', count: orders.value.filter((item) => item.order_type === 'store_order' && item.status === 'received' && isConfirmedPaid(item)).length, hint: '已确认收款，商家未处理' },
    { label: '退款售后', value: 'refund', count: orders.value.filter((item) => Number(item.refunded_amount || 0) > 0 || ['partial', 'full', 'processing'].includes(item.refund_status)).length, hint: '含待核查的退款预占' },
    { label: '待结算', value: 'settlement', count: orders.value.filter((item) => isUnsettledOrder(item)).length, hint: '已形成实收，未入结算' }
  ])

  const load = async () => {
    const token = loadGuard.begin()
    loading.value = true
    loadErrors.orders = ''
    loadErrors.payments = ''
    loadErrors.refunds = ''
    // 三模块独立判定：真实零值正常显示；任一失败只标记该模块，
    // 首次失败由页面以错误态代替汇总零值，刷新失败保留上次成功数据并明确标注。
    const modules = [
      ['orders', fetchOrders({ include_contact: includeContact.value ? 'true' : undefined }), orders],
      ['payments', fetchPayments(), payments],
      ['refunds', fetchRefunds(), refunds]
    ]
    const results = await Promise.allSettled(modules.map(([, request]) => request))
    if (!loadGuard.isCurrent(token)) return
    let firstError = ''
    results.forEach((result, index) => {
      const [name, , target] = modules[index]
      if (result.status === 'fulfilled' && Array.isArray(result.value.data)) {
        target.value = result.value.data
        loadedModules[name] = true
        if (name === 'orders') hasLoaded.value = true
      } else {
        const err = result.status === 'rejected' ? result.reason : null
        loadErrors[name] = err
          ? (err.response?.status === 403 ? '权限不足：当前账号无权查看该数据。' : (err.response?.data?.message || '数据加载失败'))
          : '接口返回数据格式异常'
        if (!firstError) firstError = loadErrors[name]
        if (name === 'orders') includeContact.value = false
      }
    })
    if (firstError) ElMessage.error(firstError)
    loading.value = false
  }
  const toggleCustomerContact = async () => {
    includeContact.value = !includeContact.value
    orders.value = []
    await load()
  }

  const resetFilters = () => {
    filters.dateRange = []
    filters.keyword = ''
    filters.orderType = ''
    filters.status = ''
    filters.exception = ''
  }

  const matchOrderFilters = (item) => {
    if (!matchDate(item.created_at)) return false
    if (filters.orderType && item.order_type !== filters.orderType) return false
    if (filters.status && item.status !== filters.status) return false
    if (filters.exception && !matchExceptionFilter(item, filters.exception)) return false
    if (filters.keyword) {
      const text = `${item.order_no || ''} ${item.merchant?.name || ''} ${item.user?.phone || ''} ${item.customer_phone || ''}`.toLowerCase()
      if (!text.includes(filters.keyword.toLowerCase())) return false
    }
    return true
  }

  const matchExceptionFilter = (item, value) => {
    if (value === 'subscription_pending') return item.order_type === 'merchant_subscription' && item.status === 'pending'
    if (value === 'payment') return ['pending', 'failed'].includes(item.status)
    if (value === 'payment_review') return Boolean(item.payment_review_required)
    if (value === 'received') return item.status === 'received' && isConfirmedPaid(item)
    if (value === 'refund') return Number(item.refunded_amount || 0) > 0 || ['partial', 'full', 'processing'].includes(item.refund_status)
    if (value === 'settlement') return isUnsettledOrder(item)
    if (value === 'closed') return item.status === 'closed'
    return true
  }

  const matchDate = (value) => {
    if (!filters.dateRange?.length || !value) return true
    const day = String(value).slice(0, 10)
    return day >= filters.dateRange[0] && day <= filters.dateRange[1]
  }

  const isUnsettledOrder = (row) => row?.order_type === 'store_order' && isConfirmedPaid(row) && !row.settlement_id && ['accepted', 'completed'].includes(row.status)
  const exceptionTags = (row) => {
    const tags = []
    if (row.payment_review_required) tags.push('已付款待核对')
    if (row.status === 'failed') tags.push('支付失败')
    if (row.status === 'pending') tags.push('待支付')
    if (row.status === 'received' && isConfirmedPaid(row)) tags.push('待接单')
    if (['received', 'accepted', 'completed'].includes(row.status) && Number(row.total_amount ?? row.amount ?? 0) > 0 && !row.paid_at) tags.push('收款信息异常')
    if (row.status === 'closed') tags.push('已关闭')
    if (Number(row.refunded_amount || 0) > 0 || ['partial', 'full'].includes(row.refund_status)) tags.push('退款售后')
    if (row.refund_status === 'processing') tags.push('退款待核查')
    if (isUnsettledOrder(row)) tags.push('待结算')
    return tags
  }
  const exceptionLevel = (row) => {
    const paymentMismatch = ['received', 'accepted', 'completed'].includes(row.status) && Number(row.total_amount ?? row.amount ?? 0) > 0 && !row.paid_at
    if (row.payment_review_required) return { label: '高风险', type: 'danger', score: 3 }
    if (row.status === 'failed' || paymentMismatch || (row.status === 'received' && orderAgeHours(row) >= 2) || Number(row.refunded_amount || 0) >= Number(row.total_amount ?? row.amount ?? 0)) {
      return { label: '高风险', type: 'danger', score: 3 }
    }
    if ((row.status === 'received' && isConfirmedPaid(row)) || Number(row.refunded_amount || 0) > 0 || row.status === 'closed' || exceptionTags(row).includes('收款信息异常')) {
      return { label: '需处理', type: 'warning', score: 2 }
    }
    if (row.status === 'pending' || isUnsettledOrder(row)) {
      return { label: '观察', type: 'info', score: 1 }
    }
    return { label: '正常', type: 'success', score: 0 }
  }
  const exceptionAdvice = (row) => {
    if (row.payment_review_required) return '渠道已确认付款，但订单已关闭且未履约；保持已付款记录，人工核对前不要自动退款或开通权益。'
    if (row.refund_status === 'processing') return '退款渠道结果尚未确认，额度仍被预占；先核对渠道结果，不要再次发起退款。'
    if (['received', 'accepted', 'completed'].includes(row.status) && Number(row.total_amount ?? row.amount ?? 0) > 0 && !row.paid_at) return '订单履约状态与收款记录不一致；请核对真实到账，当前不计入实收或结算。'
    if (row.status === 'failed') return '引导顾客回订单页重新支付；核对支付回调和交易号，避免重复付款。'
    if (row.status === 'pending') return '订单未付款，不计入实收；顾客咨询时引导继续支付或重新下单。'
    if (['received', 'accepted', 'completed'].includes(row.status) && Number(row.total_amount ?? row.amount ?? 0) > 0 && !row.paid_at) return '订单履约状态与收款记录不一致；请核对真实到账，当前不计入实收或结算。'
    if (row.status === 'received') return '顾客已付款，需提醒商家尽快接单；超时可联系商家或协助退款。'
    if (Number(row.refunded_amount || 0) > 0) return '核对退款原因、真实渠道到账和结算抵扣，必要时补充跟进记录。'
    if (row.status === 'closed') return '核对关闭原因，如已付款后关闭需确认退款或补偿方案。'
    if (isUnsettledOrder(row)) return '已形成顾客实收，等待进入商家结算单。'
    return '保持观察。'
  }
  const tagType = (tag) => ({
    支付失败: 'danger',
    待支付: 'warning',
    已付款待核对: 'warning',
    待接单: 'primary',
    收款信息异常: 'danger',
    已关闭: 'info',
    退款售后: 'warning',
    退款待核查: 'danger',
    待结算: 'success'
  }[tag] || 'info')
  const orderAgeHours = (row) => {
    const ts = dateValue(row.created_at)
    return ts ? (Date.now() - ts) / 3600000 : 0
  }
  const merchantID = (row) => row?.merchant_id || row?.merchant?.id
  const followUpType = (row) => {
    if (row.status === 'failed' || row.status === 'pending') return 'payment'
    if (row.refund_status === 'processing' || Number(row.refunded_amount || 0) > 0 || ['partial', 'full'].includes(row.refund_status)) return 'refund'
    if (isUnsettledOrder(row)) return 'settlement'
    return 'risk'
  }
  const followUpPriority = (row) => exceptionLevel(row).score >= 3 ? 'high' : 'normal'
  const createExceptionFollowUp = async (row) => {
    const id = merchantID(row)
    if (!id) return
    await createAdminMerchantFollowUp(id, {
      type: followUpType(row),
      priority: followUpPriority(row),
      source: 'order_exception',
      source_id: row.id,
      order_id: row.id,
      order_no: row.order_no || '',
      content: [
        `异常订单：${row.order_no || row.id}`,
        `异常原因：${exceptionTags(row).join('、') || '待核对'}`,
        `订单金额：${formatMoney(row.total_amount ?? row.amount ?? 0)}，状态：${statusLabel(row.status)}`,
        `处理建议：${exceptionAdvice(row)}`
      ].join('\n')
    })
    ElMessage.success('已生成商家跟进记录')
  }

  const canRefund = (row) => {
    if (!row || row.order_type !== 'store_order') return false
    const refundable = Number(row.total_amount ?? row.amount ?? 0) - Number(row.refunded_amount || 0)
    return refundable > 0 && row.refund_status !== 'processing' && isConfirmedPaid(row) && row.payment_channel === 'alipay' && Boolean(row.transaction_no)
  }

  const canConfirmSubscription = (row) => row?.order_type === 'merchant_subscription' && row.status === 'pending'

  const goSubscriptionRevenue = (row = {}) => {
    router.push({
      path: '/admin/subscriptions',
      query: {
        status: 'pending',
        keyword: row.order_no || ''
      }
    })
  }

  const openRefund = (row) => {
    if (!row?.id) return
    refundOrder.value = row
    refundForm.full = true
    refundForm.amount_yuan = refundableAmount.value / 100
    refundForm.reason = ''
    refundIdempotencyKey.value = ''
    refundIdempotencyPayload.value = ''
    refundDialogVisible.value = true
  }

  const submitRefund = async () => {
    if (!refundOrder.value) return
    const amount = refundForm.full ? 0 : Math.round(Number(refundForm.amount_yuan || 0) * 100)
    await ElMessageBox.confirm('请确认退款金额和原因。系统将调用支付宝；若结果不确定，需先核对渠道后再处理。', '确认退款', { type: 'warning' })
    const requestPayload = { full: refundForm.full, amount, reason: refundForm.reason }
    const orderID = refundOrder.value.id
    const idempotency = getOrCreateRefundIdempotency(orderID, requestPayload, refundIdempotencyKey.value, refundIdempotencyPayload.value)
    if (idempotency.conflict) {
      ElMessage.warning('上一笔退款请求仍待核查或请求内容已改变，请保持原请求内容重试或先完成渠道对账。')
      return
    }
    refundIdempotencyKey.value = idempotency.key
    refundIdempotencyPayload.value = idempotency.fingerprint
    refundSaving.value = true
    try {
      const { data } = await refundAdminOrder(orderID, {
        ...requestPayload,
        idempotency_key: refundIdempotencyKey.value
      })
      ElMessage.success(refundSubmitMessage(data))
      clearRefundIdempotency(orderID)
      refundIdempotencyKey.value = ''
      refundIdempotencyPayload.value = ''
      refundDialogVisible.value = false
      await load()
    } catch (error) {
      const message = String(error?.response?.data?.message || error?.message || '')
      if (message.toLowerCase().includes('definitively rejected')) {
        clearRefundIdempotency(orderID)
        refundIdempotencyKey.value = ''
        refundIdempotencyPayload.value = ''
      }
      throw error
    } finally {
      refundSaving.value = false
    }
  }

  const exportOrdersXlsx = async () => {
    exporting.value = true
    try {
      const blob = await exportAdminOrders({
        date_from: filters.dateRange?.[0] || undefined,
        date_to: filters.dateRange?.[1] || undefined,
        keyword: filters.keyword || undefined,
        order_type: filters.orderType || undefined,
        status: filters.status || undefined,
        exception: filters.exception || undefined,
        include_contact: includeContact.value ? 'true' : undefined
      })
      downloadBlob(blob, 'platform-orders-finance.xlsx')
      ElMessage.success('订单文件由服务端按当前筛选生成并记录审计。')
    } catch (error) {
      ElMessage.error(error?.response?.data?.message || '订单导出失败')
    } finally {
      exporting.value = false
    }
  }

  const formatMoney = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
  const formatTime = (value) => value ? String(value).replace('T', ' ').slice(0, 19) : '-'
  const dateValue = (value) => value ? new Date(value).getTime() || 0 : 0
  const orderTypeLabel = (type) => ({
    user_membership: '用户会员',
    merchant_subscription: '商家订阅',
    store_order: '扫码点单'
  }[type] || (type ? '其他类型' : '-'))
  const statusLabel = (status) => ({
    pending: '待支付',
    paid: '已支付',
    received: '待接单',
    accepted: '已接单',
    completed: '已完成',
    closed: '已关闭',
    failed: '支付失败',
    payment_confirming: '付款确认中',
    cancelled: '已取消'
  }[status] || (status ? '其他状态' : '-'))
  const statusType = (status) => ({
    pending: 'warning',
    paid: 'success',
    received: 'primary',
    accepted: 'success',
    completed: 'success',
    closed: 'info',
    failed: 'danger'
  }[status] || 'info')
  const paymentStatusLabel = (status) => ({
    success: '已到账',
    duplicate_success: '重复收款异常（待人工对账）',
    late_success_exception: '已付款·迟到异常（待人工核对）',
    paid_review_required: '已付款·待人工核对',
    failed: '支付失败',
    payment_confirming: '付款确认中',
    cancelled: '已取消'
  }[status] || (status ? '其他状态' : '-'))
  const paymentStatusType = (status) => ({ success: 'success', duplicate_success: 'danger', late_success_exception: 'warning', paid_review_required: 'warning', failed: 'info' }[status] || 'info')
  const paymentChannelLabel = (channel) => ({
    platform_qr: '平台收款码',
    alipay: '支付宝',
    wechat: '微信支付',
    mock_wechat: '微信/模拟',
    merchant_qr: '商家收款码',
    admin_manual_verified: '平台人工核对',
    demo_seed: '演示数据',
    synthetic: '测试数据'
  }[channel] || (channel ? '其他渠道' : '-'))
  const refundLabel = (status) => ({ none: '未退款', partial: '部分退款', full: '全额退款', processing: '退款待核查' }[status] || '未退款')
  const refundType = (status) => ({ partial: 'warning', full: 'success', processing: 'danger' }[status] || 'info')


    filters.keyword = route.query.keyword || ''
  filters.exception = route.query.exception || ''

  return {
      auth, orders, payments, refunds, loading, hasLoaded, loadErrors, loadedModules, exporting, includeContact,
      refundDialogVisible, refundSaving, refundOrder, refundIdempotencyKey,
      refundIdempotencyPayload, refundForm, filters, filteredOrders,
      filteredPayments, paymentExceptionRows, paymentExceptionSummary,
      filteredRefunds, refundableAmount, platformSubscriptionIncome,
      pendingSubscriptionOrders, customerTradeIncome, totalRefunded,
      customerTradeNet, allExceptionOrders, exceptionOrders,
      exceptionQuickFilters, load, toggleCustomerContact, resetFilters,
      matchOrderFilters, matchExceptionFilter, matchDate, isUnsettledOrder,
      exceptionTags, exceptionLevel, exceptionAdvice, tagType, orderAgeHours,
      merchantID, followUpType, followUpPriority, createExceptionFollowUp,
      canRefund, canConfirmSubscription, goSubscriptionRevenue, openRefund,
      submitRefund, exportOrdersXlsx, formatMoney, formatTime, dateValue,
      orderTypeLabel, statusLabel, statusType, paymentStatusLabel,
      paymentStatusType, paymentChannelLabel, refundLabel, refundType,
      isConfirmedPaid
    }
}
