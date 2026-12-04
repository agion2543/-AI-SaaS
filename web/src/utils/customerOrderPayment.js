const merchantQrPayableStatuses = new Set(['pending', 'submitted', 'preparing'])

export function isMerchantQrPayableOrder(order, merchantQrCount = 0) {
  const amount = Number(order?.total_amount ?? order?.amount ?? 0)
  if (amount <= 0 || order?.paid_at || order?.expired_unpaid || Number(merchantQrCount) <= 0) return false
  if (order?.status === 'pending') {
    return Number(order?.table_no || 0) > 0 && order?.payment_channel === 'merchant_qr'
  }
  return merchantQrPayableStatuses.has(order?.status)
}

export function shouldPromptMerchantQrPaymentReturn({
  armed = false,
  order = null,
  merchantQrCount = 0,
  deadlineReached = false,
  prompting = false
} = {}) {
  return Boolean(armed && !prompting && !deadlineReached && isMerchantQrPayableOrder(order, merchantQrCount))
}

export function truncatedOrderNo(orderNo) {
  const text = String(orderNo || '').trim()
  if (!text) return '-'
  if (text.length <= 18) return text
  return `${text.slice(0, 10)}…${text.slice(-6)}`
}

export function merchantQrPaymentState(order) {
  const amount = Number(order?.total_amount ?? order?.amount ?? 0)
  if (order?.expired_unpaid) return '已过期 · 未付款'
  if (amount <= 0) return '无需付款'
  if (order?.status === 'payment_confirming') return '待商家核对收款'
  if (order?.paid_at) return '商家已确认收款'
  if (order?.status === 'pending' || order?.status === 'failed') return '待付款'
  if (order?.status === 'submitted' || order?.status === 'preparing') return '已提交 · 待付款/核对'
  return '待核对'
}
