export const segmentCouponMoney = (cents) => `¥${(Number(cents || 0) / 100).toFixed(2)}`

export const segmentCouponReviewText = (batch = {}) =>
  `发券 ${batch.issued_count || 0} 张 · 核销 ${batch.redeemed_count || 0} 张 · 用券订单 ${batch.order_count || 0} 单 · 已确认金额 ${segmentCouponMoney(batch.order_amount_cents)}`

export const segmentCouponDraftPayload = (draft = {}) => ({
  draft_id: draft.draft_id,
  segment: draft.segment,
  store_id: draft.store_id || 0,
  title: draft.title,
  threshold_cents: Number(draft.threshold_cents || 0),
  discount_cents: Number(draft.discount_cents || 0),
  valid_days: Number(draft.valid_days || 0)
})

export const segmentCouponCanConfirm = (draft) =>
  Boolean(draft?.draft_id && Number(draft.recipient_count) > 0 && Number(draft.discount_cents) > 0 && Number(draft.valid_days) > 0)
