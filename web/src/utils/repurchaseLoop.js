// 复购漏斗汇总：只对后端返回的分层数字求和，不估算、不补数。
export const repurchaseTotals = (loop) => {
  const segments = Array.isArray(loop?.segments) ? loop.segments : []
  const sum = (key) => segments.reduce((total, segment) => total + (Number(segment?.[key]) || 0), 0)
  return {
    currentCustomers: sum('current_customers'),
    issuedCount: sum('issued_count'),
    redeemedCount: sum('redeemed_count'),
    repeatCustomers: sum('repeat_customers'),
    orderCount: sum('order_count'),
    orderAmountCents: sum('order_amount_cents'),
    discountCents: sum('discount_cents')
  }
}

export const repurchaseIsEmpty = (loop) => {
  const totals = repurchaseTotals(loop)
  return totals.currentCustomers === 0 && totals.issuedCount === 0
}

// 核销率后端未发券时为 null，页面显示“—”，不按 0% 处理。
export const formatRedemptionRate = (rate) => {
  if (rate === null || rate === undefined || !Number.isFinite(Number(rate))) return '—'
  return `${(Number(rate) * 100).toFixed(1)}%`
}
