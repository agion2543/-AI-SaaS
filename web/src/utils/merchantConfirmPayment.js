// M-D-02-B: shared mobile confirm-payment entry judgement.
//
// Scope is deliberately narrow: only `payment_confirming` (existing entry)
// and `accepted` (post-settlement order the merchant already accepted but
// has not confirmed payment for) expose the entry. `submitted`/`preparing`
// are NOT added in this batch even though the backend whitelist accepts
// them. Visibility is display-only; the backend re-validates merchant
// ownership, role, amount and status on confirm-payment.
export const MERCHANT_CONFIRM_PAYMENT_STATUSES = ['payment_confirming', 'accepted']

export const canConfirmMerchantPayment = (order) => {
  if (!order || typeof order !== 'object') return false
  if (!MERCHANT_CONFIRM_PAYMENT_STATUSES.includes(order.status)) return false
  if (order.paid_at) return false
  const amount = Number(order.total_amount ?? order.amount ?? 0)
  return Number.isFinite(amount) && amount > 0
}

// Wording must keep the two states distinct: a customer payment mark is
// not verified arrival, and an accepted order is simply awaiting the
// merchant's own arrival check.
export const merchantConfirmPaymentHint = (order) => {
  if (order?.status === 'payment_confirming') {
    return '顾客已标记付款，商家尚未确认到账；顾客标记不等于实际到账。请先在商户自己的收款账户核实实际到账，再手动确认；系统只记录商户的确认。'
  }
  if (order?.status === 'accepted') {
    return '已接单、待收款：请先核实实际到账，再确认收款；系统只记录商户的确认。'
  }
  return ''
}
