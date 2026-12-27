// Shared mobile order-action judgement (H5-2A).
// Confirm-payment entry aligns with backend whitelist subset exposed on
// mobile: payment_confirming/accepted plus submitted/preparing (backend
// accepts them; without entry preparing-unpaid was a dead end).
// Visibility is display-only; backend re-validates ownership/role/amount/status.
export const MERCHANT_CONFIRM_PAYMENT_STATUSES = ['payment_confirming', 'accepted', 'submitted', 'preparing']

const amountOf = (order) => Number(order?.total_amount ?? order?.amount ?? 0)

export const canConfirmMerchantPayment = (order) => {
  if (!order || typeof order !== 'object') return false
  if (!MERCHANT_CONFIRM_PAYMENT_STATUSES.includes(order.status)) return false
  if (order.paid_at) return false
  const amount = amountOf(order)
  return Number.isFinite(amount) && amount > 0
}

// Reject (close+action=reject): backend money gate always refuses
// payment_confirming and paid-not-fully-refunded (received). Only
// submitted is exposed, matching preflight; no必失败按钮.
export const canRejectMerchantOrder = (order) => order?.status === 'submitted'

// Complete: backend requires payment satisfied (paid_at or zero amount).
export const canCompleteMerchantOrder = (order) => {
  if (!order || !['accepted', 'preparing'].includes(order.status)) return false
  return Boolean(order.paid_at) || amountOf(order) === 0
}

export const merchantPaymentStatusText = (order) => {
  if (order?.paid_at) return '商家已确认收款'
  if (order?.status === 'payment_confirming') return '顾客已标记付款，商家尚未确认'
  if (amountOf(order) === 0) return '零金额，无需付款'
  return '尚未确认收款'
}

export const merchantConfirmPaymentHint = (order) => {
  if (order?.status === 'payment_confirming') {
    return '顾客已标记付款，商家尚未确认到账；顾客标记不等于实际到账。请先在商户自己的收款账户核实实际到账，再手动确认；系统只记录商户的确认。'
  }
  if (['accepted', 'submitted', 'preparing'].includes(order?.status) && canConfirmMerchantPayment(order)) {
    return '待收款：请先核实实际到账，再确认收款；系统只记录商户的确认，不代表渠道到账。'
  }
  return ''
}

// Secondary-confirmation dialog content. formattedAmount is display text
// supplied by caller (formatCents). Cancel must not send any request.
export const merchantConfirmPaymentDialog = (order, formattedAmount) => {
  const place = Number(order?.table_no) > 0
    ? (order.table_label || `${order.table_no}号桌`)
    : (order?.store?.name || '门店订单')
  const lines = [
    `订单：${order?.order_no || order?.id || '-'}（${place}）`,
    `应确认金额：${formattedAmount}`,
    `当前付款状态：${merchantPaymentStatusText(order)}`,
    '顾客标记付款不等于商家确认收到款项。请先在自己的收款账户核实实际到账，再确认；系统只记录商户的确认，不代表渠道到账。'
  ]
  return { title: '确认收款', message: lines.join('\n'), confirmButtonText: '已核实，确认收款', cancelButtonText: '取消' }
}

// Display-only dine-in hint: backend re-validates channel + table detail.
export const canConfirmPaymentAndComplete = (order) =>
  canConfirmMerchantPayment(order) && order.channel === 'table' && Number(order.table_no) > 0

// Batch L: payment-mark rejection (退回核对). Display-only judgement;
// backend re-validates status/cycle/money facts. Rejection is not a
// refund: it only returns the order to its pre-mark status so the
// customer can re-check and pay again.
export const canRejectPaymentMark = (order) =>
  order?.status === 'payment_confirming' && !order?.paid_at && amountOf(order) > 0

export const PAYMENT_MARK_REJECT_REASONS = [
  { code: 'not_received', label: '未查到这笔到账' },
  { code: 'amount_mismatch', label: '到账金额与订单不一致' },
  { code: 'wrong_account', label: '付到了其他账户' },
  { code: 'other', label: '其他原因' }
]

export const paymentMarkRejectReasonLabel = (code) =>
  PAYMENT_MARK_REJECT_REASONS.find((item) => item.code === code)?.label || '商家暂未核实到这笔付款'
