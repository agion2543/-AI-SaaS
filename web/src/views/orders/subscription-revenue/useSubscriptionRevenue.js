import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { ElMessage, ElMessageBox } from 'element-plus'
import { confirmMerchantSubscriptionPayment, exportAdminOrders, fetchManualSubscriptionReviews, fetchMerchants, fetchOrders, reviewLegacyMerchantSubscriptionOrder } from '../../../api/modules'
import { useAuthStore } from '../../../stores/auth'
import { downloadBlob } from '../../../utils/download'
import {
  hasValidMerchantSubscriptionSnapshot,
  isLegacyMerchantSubscriptionOrderWithoutSnapshot,
  merchantSubscriptionSnapshotLabel,
  merchantSubscriptionSnapshotPrice
} from '../../../utils/merchantSubscriptionOrderSnapshot'
import { providerPaidSubscriptionOrders, providerPaidSubscriptionRevenueCents } from '../../../utils/subscriptionRevenue'

// 订阅营收共享逻辑：3 个订阅营收子页共用。
// 由 SubscriptionRevenueView.vue 的 <script setup> 原样迁移：接口、计算逻辑、
// 权限口径、金额口径（整数分）均未改；各子页在 onMounted 里调用 load()。
// 快速筛选条（summary-strip）随拆页取消，导航改为左侧菜单子页；
// quickFilters 计算仍保留在 composable 中，未删除。
export function useSubscriptionRevenue() {

  const loading = ref(false)
  const exporting = ref(false)
  const auth = useAuthStore()
  const route = useRoute()
  const confirmingOrderId = ref(null)
  const orders = ref([])
  // 不再拉全量商家数组（旧 fetchMerchants page_size=500 实际只回最新 10 家，
  // 老商家订阅数/到期数全漏计）。订阅中商家数与 7 天内到期列表改为调
  // 服务端筛选（见 load），merchantById 只查到期列表缓存作回落。
  const activeMerchantCount = ref(0)
  const expiringMerchants = ref([])
  const manualReviews = ref([])
  const dateRange = ref([])
  const keyword = ref('')
  const statusFilter = ref('')
  const lastConfirmed = ref(null)
  const manualReviewDraftVisible = ref(false)
  const manualReviewDraftFormRef = ref(null)
  const manualReviewDraftOrder = ref(null)
  const manualReviewDraftPreview = ref(null)
  const manualReviewSavedResult = ref(null)
  const savingManualReview = ref(false)
  // Batch L evidence chain for manual subscription confirmation.
  const confirmEvidenceVisible = ref(false)
  const confirmEvidenceOrder = ref(null)
  const confirmEvidenceForm = ref({ evidence_note: '', actual_amount_yuan: '', channel: 'alipay', paid_at: '' })
  const emptyManualReviewDraftForm = () => ({
    plan_name: '',
    amount_yuan: '',
    duration_days: '',
    evidence_reference: '',
    reason: '',
    payment_occurred_attested: false
  })
  const manualReviewDraftForm = ref(emptyManualReviewDraftForm())
  const manualReviewDraftRules = {
    plan_name: [
      { required: true, whitespace: true, message: '请填写原计划名称', trigger: 'blur' },
      { max: 80, message: '原计划名称不能超过 80 个字符', trigger: 'blur' }
    ],
    amount_yuan: [{ required: true, validator: validateDraftAmount, trigger: 'blur' }],
    duration_days: [{ required: true, validator: validateDraftDuration, trigger: 'blur' }],
    payment_occurred_attested: [{ validator: validatePaymentAttestation, trigger: 'change' }],
    evidence_reference: [
      { required: true, whitespace: true, message: '请填写原始凭证来源或引用', trigger: 'blur' },
      { max: 255, message: '凭证引用不能超过 255 个字符', trigger: 'blur' }
    ],
    reason: [
      { required: true, whitespace: true, message: '请填写核验原因', trigger: 'blur' },
      { max: 1000, message: '核验原因不能超过 1000 个字符', trigger: 'blur' }
    ]
  }
  const subscriptionOrders = computed(() => orders.value.filter((item) => item.order_type === 'merchant_subscription'))
  const filteredSubscriptionOrders = computed(() => subscriptionOrders.value.filter(matchFilters))
  const pendingOrders = computed(() => filteredSubscriptionOrders.value.filter((item) => item.status === 'pending'))
  const expiredUnpaidOrders = computed(() => filteredSubscriptionOrders.value.filter(isExpiredUnpaidOrder))
  const pendingSnapshotReviewCount = computed(() => pendingOrders.value.filter((item) => !hasValidSubscriptionSnapshot(item)).length)
  const paidOrders = computed(() => providerPaidSubscriptionOrders(filteredSubscriptionOrders.value))
  const manualReviewedOrders = computed(() => manualReviews.value.filter(matchFilters))
  const confirmedIncome = computed(() => providerPaidSubscriptionRevenueCents(paidOrders.value, orderAmount))
  const pendingAmount = computed(() => pendingOrders.value.reduce((sum, item) => sum + orderAmount(item), 0))
  const expiringMerchantIds = computed(() => new Set(expiringMerchants.value.map((item) => Number(item.id))))
  const quickFilters = computed(() => [
    { label: '全部订阅', value: '', count: filteredSubscriptionOrders.value.length, hint: '当前筛选范围' },
    { label: '待确认', value: 'pending', count: subscriptionOrders.value.filter((item) => item.status === 'pending').length, hint: '需要核对到账' },
    { label: '静态码过期未付款', value: 'expired_unpaid', count: subscriptionOrders.value.filter(isExpiredUnpaidOrder).length, hint: '等待管理员核对实际到账' },
    { label: '已确认', value: 'paid', count: subscriptionOrders.value.filter((item) => item.status === 'paid').length, hint: '进入平台收入' },
    { label: '人工核验', value: 'manually_verified', count: manualReviews.value.length, hint: '独立台账，不计收入' },
    { label: '即将到期', value: 'expiring', count: expiringMerchants.value.length, hint: '7 天内需续费跟进' }
  ])
  const workflowCards = [
    { label: '第 1 步', title: '商家生成付款单', text: '商家端选择月付、年付或技术支持版后，生成平台收款码订阅订单。' },
    { label: '第 2 步', title: '平台核对到账', text: '平台只核对自有支付宝或微信账户是否到账，不处理顾客和商家的门店交易款。' },
    { label: '第 3 步', title: '确认并开通', text: '点击确认到账后，系统记录订阅收入，并自动开通或续期商家工作台。' }
  ]

  const loadExpiringMerchants = async () => {
    const collected = []
    let page = 1
    let total = 0
    do {
      const res = await fetchMerchants({ page, page_size: 100, subscription: 'active', expiring_within_days: 7, sort_by: 'subscription_expire_at', sort_order: 'asc' })
      const list = res.data?.list || []
      total = res.data?.total ?? 0
      if (!list.length) break
      collected.push(...list)
      page += 1
    } while (collected.length < total)
    return collected
  }

  const load = async () => {
    loading.value = true
    try {
      const [ordersRes, activeRes, expiring, manualReviewsRes] = await Promise.all([
        fetchOrders(),
        fetchMerchants({ page: 1, page_size: 1, subscription: 'active' }),
        loadExpiringMerchants(),
        fetchManualSubscriptionReviews()
      ])
      orders.value = ordersRes.data || []
      activeMerchantCount.value = activeRes.data?.total ?? 0
      expiringMerchants.value = expiring
      manualReviews.value = manualReviewsRes.data?.list || []
    } finally {
      loading.value = false
    }
  }

  const matchFilters = (item) => {
    if (statusFilter.value === 'expiring') {
      if (!item.merchant_id || !expiringMerchantIds.value.has(Number(item.merchant_id))) return false
    }
    if (statusFilter.value === 'expired_unpaid' && !isExpiredUnpaidOrder(item)) return false
    if (statusFilter.value && !['expiring', 'expired_unpaid'].includes(statusFilter.value) && item.status !== statusFilter.value) return false
    if (!matchDate(item.created_at)) return false
    if (keyword.value) {
      const text = `${item.order_no || ''} ${item.merchant?.name || ''} ${planName(item)}`.toLowerCase()
      if (!text.includes(keyword.value.toLowerCase())) return false
    }
    return true
  }

  const resetFilters = () => {
    dateRange.value = []
    keyword.value = ''
    statusFilter.value = ''
  }

  const confirmSubscription = async (row) => {
    if (!canConfirmSubscription(row)) {
      ElMessage.warning('该订单不符合普通确认条件；请先核验原始条款和收款凭证。')
      return
    }
    confirmEvidenceOrder.value = row
    confirmEvidenceForm.value = {
      evidence_note: '',
      actual_amount_yuan: (orderAmount(row) / 100).toFixed(2),
      channel: 'alipay',
      paid_at: new Date().toISOString()
    }
    confirmEvidenceVisible.value = true
  }

  const submitConfirmEvidence = async () => {
    const row = confirmEvidenceOrder.value
    if (!row || confirmingOrderId.value) return
    const form = confirmEvidenceForm.value
    if (!form.evidence_note.trim()) {
      ElMessage.warning('请填写凭证说明（核对了哪笔流水/凭证）')
      return
    }
    const actualAmountCents = parseDraftYuanToCents(form.actual_amount_yuan)
    if (actualAmountCents === null || actualAmountCents <= 0) {
      ElMessage.warning('请填写实际到账金额（精确到分）')
      return
    }
    if (actualAmountCents !== orderAmount(row)) {
      ElMessage.warning('实际到账金额与套餐价不一致：差额请先线下处理（补款或退回）后再确认开通')
      return
    }
    if (!form.channel || !form.paid_at) {
      ElMessage.warning('请选择实际收款渠道并填写商家付款时间')
      return
    }
    const expiredUnpaid = isExpiredUnpaidOrder(row)
    try {
      await ElMessageBox.confirm(
        expiredUnpaid
          ? `订单 ${row.order_no} 已关闭。请确认已核对平台收款账户实际流水，凭证说明与实际到账金额无误后，再人工对账并开通“${row.merchant?.name || row.merchant_id || '-'}”的订阅。`
          : `确认“${row.merchant?.name || row.merchant_id || '-'}”订阅款已按凭证到账，并立即开通套餐吗？`,
        expiredUnpaid ? '人工核对过期订阅收款' : '确认订阅收款',
        { type: 'warning', confirmButtonText: '已核对到账并开通', cancelButtonText: '返回核对' }
      )
    } catch {
      return
    }
    confirmingOrderId.value = row.id
    try {
      const res = await confirmMerchantSubscriptionPayment(row.id, {
        remark: '订阅营收页确认到账',
        evidence_note: form.evidence_note.trim(),
        actual_amount_cents: actualAmountCents,
        channel: form.channel,
        paid_at: new Date(form.paid_at).toISOString()
      })
      const order = res.data?.order || {}
      lastConfirmed.value = {
        order_no: order.order_no || row.order_no,
        merchant_name: order.merchant?.name || row.merchant?.name || row.merchant_id || '-',
        plan_name: planName(order.id ? order : row),
        expire_at: order.subscription_end_at
      }
      confirmEvidenceVisible.value = false
      ElMessage.success(`已确认到账并开通订阅，到期时间：${formatTime(order.subscription_end_at)}`)
      await load()
    } catch (error) {
      ElMessage.error(error?.response?.data?.message || '确认到账失败，请刷新后重试')
    } finally {
      confirmingOrderId.value = null
    }
  }

  const exportRevenue = async () => {
    exporting.value = true
    try {
      if (statusFilter.value === 'expired_unpaid') {
        ElMessage.info('已过期未付款订单的专用导出暂未提供；请在本页表格中进行人工核对。')
        return
      }
      if (statusFilter.value === 'expiring' && !expiringMerchantIds.value.size) {
        ElMessage.info('当前没有 7 天内到期的商家可导出。')
        return
      }
      if (statusFilter.value === 'manually_verified') {
        ElMessage.info('人工核验是独立台账，不属于订阅订单导出范围。')
        return
      }
      const merchantIds = statusFilter.value === 'expiring' ? Array.from(expiringMerchantIds.value).join(',') : undefined
      const blob = await exportAdminOrders({
        order_type: 'merchant_subscription',
        date_from: dateRange.value?.[0] || undefined,
        date_to: dateRange.value?.[1] || undefined,
        keyword: keyword.value || undefined,
        status: ['expiring', 'manually_verified'].includes(statusFilter.value) ? undefined : statusFilter.value || undefined,
        merchant_ids: merchantIds
      })
      downloadBlob(blob, 'platform-subscription-revenue.xlsx')
      ElMessage.success('订阅账单已由服务端按当前筛选生成并记录审计。')
    } catch (error) {
      ElMessage.error(error?.response?.data?.message || '订阅账单导出失败')
    } finally {
      exporting.value = false
    }
  }

  const orderAmount = (row) => row?.manual_review?.amount_cents ?? merchantSubscriptionSnapshotPrice(row) ?? Number(row.total_amount ?? row.amount ?? 0)
  // 仅查 7 天内到期列表缓存：主路径是订单自带的 row.merchant
  // （服务端已嵌套订阅状态与到期日），这里只是回落。
  const merchantById = (id) => expiringMerchants.value.find((item) => Number(item.id) === Number(id)) || null
  const hasValidSubscriptionSnapshot = (row) => hasValidMerchantSubscriptionSnapshot(row)
  const isExpiredUnpaidOrder = (row) => row?.order_type === 'merchant_subscription' && row?.payment_channel === 'platform_qr' && row?.expired_unpaid === true && row?.paid_at == null
  const canConfirmSubscription = (row) => hasValidSubscriptionSnapshot(row) && (row?.status === 'pending' || (isExpiredUnpaidOrder(row) && row?.payment_channel === 'platform_qr'))
  const canOpenManualReviewDraft = (row) => row?.order_type === 'merchant_subscription' && (row.status === 'pending' || (isExpiredUnpaidOrder(row) && row?.payment_channel === 'platform_qr')) && isLegacyMerchantSubscriptionOrderWithoutSnapshot(row)
  const openManualReviewDraft = (row) => {
    if (!canOpenManualReviewDraft(row)) return
    manualReviewDraftOrder.value = row
    manualReviewDraftForm.value = emptyManualReviewDraftForm()
    manualReviewDraftPreview.value = null
    manualReviewSavedResult.value = null
    manualReviewDraftVisible.value = true
  }
  const clearManualReviewDraft = () => {
    manualReviewDraftOrder.value = null
    manualReviewDraftForm.value = emptyManualReviewDraftForm()
    manualReviewDraftPreview.value = null
    manualReviewSavedResult.value = null
    manualReviewDraftFormRef.value?.clearValidate?.()
  }
  function parseDraftYuanToCents(text) {
    const match = String(text ?? '').trim().match(/^(\d+)(?:\.(\d{1,2}))?$/)
    if (!match) return null
    const cents = Number(match[1]) * 100 + Number((match[2] || '').padEnd(2, '0'))
    return Number.isSafeInteger(cents) ? cents : null
  }

  function validateDraftAmount(_rule, value, callback) {
    const text = String(value ?? '').trim()
    const amountCents = parseDraftYuanToCents(text)
    const order = manualReviewDraftOrder.value
    const orderAmount = Number(order?.amount)
    const orderTotal = Number(order?.total_amount)
    if (amountCents === null || amountCents <= 0) {
      callback(new Error('请输入大于 0、最多精确到分的金额'))
      return
    }
    if (!Number.isSafeInteger(orderAmount) || !Number.isSafeInteger(orderTotal) || amountCents !== orderAmount || amountCents !== orderTotal) {
      callback(new Error('金额必须同时与订单 amount 和 total_amount 完全一致'))
      return
    }
    callback()
  }
  function validateDraftDuration(_rule, value, callback) {
    const duration = Number(value)
    if (!Number.isInteger(duration) || duration <= 0) {
      callback(new Error('期限必须为大于 0 的整数天数'))
      return
    }
    callback()
  }
  function validatePaymentAttestation(_rule, value, callback) {
    if (value !== true) {
      callback(new Error('必须确认已核对原始证据且历史外部付款已经实际发生'))
      return
    }
    callback()
  }
  const prepareManualReviewDraft = () => {
    if (!manualReviewDraftFormRef.value || !manualReviewDraftOrder.value) return
    manualReviewDraftFormRef.value.validate((valid) => {
      if (!valid) return
      manualReviewDraftPreview.value = {
        order_no: manualReviewDraftOrder.value.order_no,
        plan_name: manualReviewDraftForm.value.plan_name.trim(),
        amount_cents: parseDraftYuanToCents(manualReviewDraftForm.value.amount_yuan),
        duration_days: Number(manualReviewDraftForm.value.duration_days),
        evidence_reference: manualReviewDraftForm.value.evidence_reference.trim(),
        reason: manualReviewDraftForm.value.reason.trim()
      }
      ElMessage.success('草稿仅保存在当前页面；尚未保存复核记录或更新订阅')
    })
  }
  const submitManualReview = async () => {
    if (!manualReviewDraftOrder.value || !manualReviewDraftPreview.value || !manualReviewDraftFormRef.value || savingManualReview.value) return
    let valid = false
    try {
      valid = await manualReviewDraftFormRef.value.validate()
    } catch {
      return
    }
    if (!valid) return
    const amountCents = parseDraftYuanToCents(manualReviewDraftForm.value.amount_yuan)
    if (!Number.isSafeInteger(amountCents)) return
    try {
      await ElMessageBox.confirm(
        `你将声明已核对历史订单 ${manualReviewDraftOrder.value.order_no} 的原始证据，并确认外部付款已经实际发生；系统会保存该断言和审计，按 ${manualReviewDraftForm.value.duration_days} 天更新订阅。系统不会调用支付渠道、生成 provider PaymentRecord、PaidAt 或渠道交易号。确认提交？`,
        '提交历史订阅人工复核',
        { type: 'warning', confirmButtonText: '保存复核并更新订阅', cancelButtonText: '返回检查' }
      )
    } catch {
      return
    }
    savingManualReview.value = true
    try {
      const res = await reviewLegacyMerchantSubscriptionOrder(manualReviewDraftOrder.value.id, {
        plan_name: manualReviewDraftForm.value.plan_name.trim(),
        amount_cents: amountCents,
        duration_days: Number(manualReviewDraftForm.value.duration_days),
        payment_occurred_attested: manualReviewDraftForm.value.payment_occurred_attested === true,
        evidence_reference: manualReviewDraftForm.value.evidence_reference.trim(),
        reason: manualReviewDraftForm.value.reason.trim()
      })
      manualReviewSavedResult.value = res.data || res
      manualReviewDraftPreview.value = null
      ElMessage.success('已保存 manually_verified 与审计记录；不会创建渠道支付流水')
      try { await load() } catch { /* The saved response remains visible for this session. */ }
    } catch (error) {
      ElMessage.error(error?.response?.data?.message || '保存人工复核失败；请刷新后核对订单状态')
    } finally {
      savingManualReview.value = false
    }
  }
  const planName = (row) => row?.manual_review?.plan_name
    ? `${row.manual_review.plan_name} · ${row.manual_review.duration_days} 天（人工核验）`
    : merchantSubscriptionSnapshotLabel(row)
  const expectedExpireText = (row) => {
    if (!hasValidSubscriptionSnapshot(row)) return '快照缺失，需人工复核'
    const merchant = row.merchant || merchantById(row.merchant_id)
    const currentExpire = dateValue(merchant?.subscription_expire_at || merchant?.subscription_expired_at)
    const duration = Number(row.merchant_plan_duration_days_snapshot || 0)
    if (!duration) return '快照缺失，需人工复核'
    const base = Math.max(currentExpire, Date.now())
    return formatTime(new Date(base + duration * 24 * 3600000).toISOString())
  }
  const merchantSubscriptionLabel = (row) => {
    const merchant = row.merchant || merchantById(row.merchant_id)
    if (!merchant) return row.status === 'paid' ? '商家状态待核对' : '待确认'
    if (isSubscriptionActive(merchant)) return '服务中'
    return merchant.subscription_status === 'paused' ? '已暂停' : '未生效'
  }
  const merchantSubscriptionType = (row) => merchantSubscriptionLabel(row) === '服务中' ? 'success' : 'warning'
  const subscriptionPaymentMarked = (row) => Array.isArray(row.operation_logs) && row.operation_logs.some((item) => item.action === 'merchant_subscription_paid_marked')
  const matchDate = (value) => {
    if (!dateRange.value?.length || !value) return true
    const day = String(value).slice(0, 10)
    return day >= dateRange.value[0] && day <= dateRange.value[1]
  }
  const isSubscriptionActive = (row) => {
    const expire = dateValue(row.subscription_expire_at || row.subscription_expired_at)
    return row.subscription_status === 'active' && expire > Date.now()
  }
  const dateValue = (value) => value ? new Date(value).getTime() || 0 : 0
  const formatMoney = (value) => `¥${(Number(value || 0) / 100).toFixed(2)}`
  const formatTime = (value) => value ? String(value).replace('T', ' ').slice(0, 19) : '-'
  const statusLabel = (status) => ({ pending: '待确认收款', paid: '已确认收入', manually_verified: '人工核验（外部凭证）', failed: '支付失败', closed: '已关闭', cancelled: '已取消', refunded: '已退款' }[status] || (status ? '其他状态' : '-'))
  const subscriptionStateLabel = (status) => ({ active: '订阅中', paused: '已暂停', expired: '已过期', free: '基础免费版', inactive: '未生效', none: '未订阅' }[status] || (status ? '其他状态' : '—'))
  const actorRoleLabel = (role) => ({ super_admin: '超级管理员', admin: '平台管理员', platform_admin: '平台管理员', merchant: '商家', merchant_staff: '店员' }[role] || (role ? '其他操作者' : '—'))
  const statusType = (status) => ({ pending: 'warning', paid: 'success', manually_verified: 'warning', failed: 'danger', closed: 'info' }[status] || 'info')
  const paymentChannelLabel = (channel) => ({
    platform_qr: '平台收款码',
    alipay: '支付宝',
    mock_wechat: '微信/模拟',
    merchant_qr: '商家收款码',
    admin_manual_verified: '管理员人工核验（非渠道自动确认）',
    wechat: '微信支付',
    wechat_pay: '微信支付',
    manual: '人工确认',
    demo_seed: '演示数据'
  }[channel] || (channel ? '其他渠道' : '-'))


    keyword.value = route.query.keyword || ''
  statusFilter.value = route.query.status || ''

  return {
      loading, exporting, auth, confirmingOrderId, orders, activeMerchantCount,
      expiringMerchants, manualReviews, dateRange, keyword, statusFilter,
      lastConfirmed, manualReviewDraftVisible, manualReviewDraftFormRef,
      manualReviewDraftOrder, manualReviewDraftPreview, manualReviewSavedResult,
      savingManualReview, manualReviewDraftForm, manualReviewDraftRules,
      subscriptionOrders, filteredSubscriptionOrders, pendingOrders,
      expiredUnpaidOrders, pendingSnapshotReviewCount, paidOrders,
      manualReviewedOrders, confirmedIncome, pendingAmount, expiringMerchantIds,
      quickFilters, workflowCards, loadExpiringMerchants, load, matchFilters,
      resetFilters, confirmSubscription, confirmEvidenceVisible, confirmEvidenceOrder,
      confirmEvidenceForm, submitConfirmEvidence, exportRevenue, orderAmount, merchantById,
      hasValidSubscriptionSnapshot, isExpiredUnpaidOrder, canConfirmSubscription,
      canOpenManualReviewDraft, openManualReviewDraft, clearManualReviewDraft,
      parseDraftYuanToCents, validateDraftAmount, validateDraftDuration,
      validatePaymentAttestation, prepareManualReviewDraft, submitManualReview,
      planName, expectedExpireText, merchantSubscriptionLabel,
      merchantSubscriptionType, subscriptionPaymentMarked, matchDate,
      isSubscriptionActive, dateValue, formatMoney, formatTime, statusLabel,
      statusType, paymentChannelLabel, subscriptionStateLabel, actorRoleLabel
    }
}
