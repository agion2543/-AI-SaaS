// 退款复核（M2）纯逻辑：金额一律整数分，禁止浮点参与财务计算。
// 视图（RefundReviewView.vue）与订单页（OrdersView.vue）共用，便于 node --test 覆盖。

export const REFUND_REVIEW_REJECT_REASON_MAX = 255
export const REFUND_REVIEW_THRESHOLD_MAX_CENTS = 100000000
export const REFUND_REVIEW_THRESHOLD_MAX_YUAN = 1000000

// 元 → 分：先 ×100 再四舍五入取整，避免 0.29*100=28.999… 这类浮点误差。
export const yuanToCents = (yuan) => Math.round(Number(yuan || 0) * 100)

export const centsToYuan = (cents) => (Number(cents || 0) / 100).toFixed(2)

// 拒绝原因校验：空（仅空白也算空）不提交；超过 255 字后端会 400。
export const rejectReasonError = (reason) => {
  const value = String(reason ?? '').trim()
  if (!value) return '请填写拒绝原因'
  if (value.length > REFUND_REVIEW_REJECT_REASON_MAX) return '拒绝原因不能超过 255 字'
  return ''
}
export const isRejectReasonValid = (reason) => rejectReasonError(reason) === ''

// 阈值（元）输入校验：允许 0（= 全部退款都要复核），上限 1000000 元。
export const thresholdYuanError = (yuan) => {
  const value = Number(yuan)
  if (!Number.isFinite(value) || value < 0) return '阈值不能小于 0 元'
  if (value > REFUND_REVIEW_THRESHOLD_MAX_YUAN) return '阈值不能超过 1000000 元'
  return ''
}

// 退款阈值是否越界（分）：后端 PUT 失败文案为
// "refund review threshold must be between 0 and 100000000 cents"。
export const isThresholdCentsValid = (cents) =>
  Number.isInteger(cents) && cents >= 0 && cents <= REFUND_REVIEW_THRESHOLD_MAX_CENTS

// 退款提交结果判定（M-D-02-A）：HTTP 200 不等于退款成功。只有后端明确
// refunded=true 才可提示成功；review_pending 时退款尚未执行；空/未知响应
// 一律按结果待核实处理，绝不默认成功。clearIdempotency 仅在结果已确定
// （成功或复核拒绝）时为 true：待复核/未知保留幂等键，重复提交由后端
// 按同一键回放/拦截，复核拒绝后清键才可重新申请。
export const refundSubmitOutcome = (data) => {
  const status = data?.refund?.status || data?.status
  if (data?.review_pending === true || status === 'pending_review') {
    return { kind: 'pending_review', message: '退款申请已提交，等待平台审核，审核通过后才能执行退款', clearIdempotency: false }
  }
  if (status === 'review_rejected') {
    return { kind: 'review_rejected', message: '退款复核未通过，未执行退款', clearIdempotency: true }
  }
  if (data?.refunded === true) {
    return { kind: 'success', message: '支付宝退款已确认成功', clearIdempotency: true }
  }
  return { kind: 'unknown', message: '退款结果待核实，请勿重复提交，先核对退款记录', clearIdempotency: false }
}
export const refundSubmitMessage = (data) => refundSubmitOutcome(data).message

// 退款请求报错后是否可清幂等键：仅后端明确终局拒绝（渠道明确拒绝或
// 复核拒绝，后端均要求换新键重试）才清；超时/网络/待复核等未知结果保留。
export const refundErrorClearsIdempotency = (message) => {
  const text = String(message || '').toLowerCase()
  return text.includes('definitively rejected') || text.includes('rejected during review')
}

// 退款记录状态中文映射：含 M2 新增的 pending_review / review_rejected。
export const refundRecordStatusLabel = (status) => ({
  success: '渠道已确认',
  processing: '处理中',
  unknown: '结果待核查',
  failed: '渠道明确拒绝',
  pending_review: '待超管复核',
  review_rejected: '复核已拒绝'
}[status] || status || '-')
export const refundRecordStatusType = (status) => ({
  success: 'success',
  processing: 'warning',
  unknown: 'danger',
  failed: 'info',
  pending_review: 'warning',
  review_rejected: 'danger'
}[status] || 'info')

export const operatorRoleLabel = (role) =>
  role === 'admin' ? '平台后台' : role === 'merchant' ? '商家端' : role || '—'

export const refundStatusLabel = (status) => ({
  none: '未退款',
  partial: '部分退款',
  full: '全额退款',
  processing: '退款待核查'
}[status] || '未退款')
