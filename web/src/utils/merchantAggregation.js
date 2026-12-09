// Backend aggregation responses are the source of truth for finance and
// promotion totals. These helpers only normalize missing fields for display;
// they never recompute totals from order detail rows.
export const emptyMerchantFinanceSummary = () => ({
  order_count: 0,
  receivable_amount: 0,
  pending_customer_count: 0,
  pending_customer_amount: 0,
  unconfirmed_count: 0,
  unconfirmed_amount: 0,
  paid_count: 0,
  paid_amount: 0,
  refund_count: 0,
  refund_amount: 0,
  net_amount: 0,
  refund_rate_percent: 0,
  exception_count: 0,
  pending_settlement_count: 0
})

export const normalizeMerchantFinanceSummary = (summary = {}) => ({
  ...emptyMerchantFinanceSummary(),
  ...(summary || {})
})

// Mobile monthly finance contract (MerchantFinanceMonthly in
// merchant_finance_aggregation.go): amounts are fen, the daily trend rows are
// { day, orders, revenue } for the last 14 days of the selected month.
export const emptyMerchantFinanceMonthly = () => ({
  month: '',
  month_orders: 0,
  paid_count: 0,
  paid_amount: 0,
  avg_paid_order_amount: 0,
  refund_amount: 0,
  merchant_confirmed_amount: 0,
  channel_verified_amount: null,
  unverified_amount: 0,
  manual_refund_amount: 0,
  channel_refund_amount: null,
  unverified_refund_amount: 0,
  net_amount: 0,
  completed_count: 0,
  refunded_order_count: 0,
  refund_rate_percent: 0,
  daily: []
})

export const normalizeMerchantFinanceMonthly = (summary) => {
  const data = summary && typeof summary === 'object' ? summary : {}
  return {
    month: String(data.month || ''),
    month_orders: Number(data.month_orders || 0),
    paid_count: Number(data.paid_count || 0),
    paid_amount: Number(data.paid_amount || 0),
    avg_paid_order_amount: Number(data.avg_paid_order_amount || 0),
    refund_amount: Number(data.refund_amount || 0),
    merchant_confirmed_amount: Number(data.merchant_confirmed_amount || 0),
    channel_verified_amount: data.channel_verified_amount == null ? null : Number(data.channel_verified_amount),
    unverified_amount: Number(data.unverified_amount || 0),
    manual_refund_amount: Number(data.manual_refund_amount || 0),
    channel_refund_amount: data.channel_refund_amount == null ? null : Number(data.channel_refund_amount),
    unverified_refund_amount: Number(data.unverified_refund_amount || 0),
    net_amount: Number(data.net_amount || 0),
    completed_count: Number(data.completed_count || 0),
    refunded_order_count: Number(data.refunded_order_count || 0),
    refund_rate_percent: Number(data.refund_rate_percent || 0),
    daily: (Array.isArray(data.daily) ? data.daily : []).map((item) => ({
      day: String(item?.day || ''),
      orders: Number(item?.orders || 0),
      revenue: Number(item?.revenue || 0)
    }))
  }
}

export const emptyMerchantPromotionEffect = () => ({
  order_count: 0,
  paid_count: 0,
  discount_amount: 0,
  revenue_amount: 0
})

export const promotionEffectMap = (effects = []) => Object.fromEntries(
  (Array.isArray(effects) ? effects : []).map((item) => [Number(item.promotion_id), {
    order_count: Number(item.order_count || 0),
    paid_count: Number(item.paid_count || 0),
    discount_amount: Number(item.discount_amount || 0),
    revenue_amount: Number(item.revenue_amount || 0)
  }])
)
