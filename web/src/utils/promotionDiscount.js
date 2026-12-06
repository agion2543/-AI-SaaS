// Mirrors backend bestPromotionForStore + coupon stacking order:
// promotion first (best single), coupon capped by remaining payable.
export function bestPromotionDiscount(promotions, amount) {
  const total = Math.max(0, Number(amount || 0))
  let best = 0
  for (const promotion of promotions || []) {
    const threshold = Number(promotion?.threshold || 0)
    if (total < threshold) continue
    let discount = Number(promotion?.discount || 0)
    const rate = Number(promotion?.discount_rate || 0)
    if (promotion?.type === 'discount' && rate > 0 && rate < 100) {
      discount = total - Math.floor(total * rate / 100)
    }
    discount = Math.min(Math.max(0, discount), total)
    if (discount > best) best = discount
  }
  return best
}

export function combinedDiscount(promotions, amount, couponValue) {
  const total = Math.max(0, Number(amount || 0))
  const promotion = bestPromotionDiscount(promotions, total)
  const coupon = Math.min(Math.max(0, Number(couponValue || 0)), total - promotion)
  return promotion + coupon
}
