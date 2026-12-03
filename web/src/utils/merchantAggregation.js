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
