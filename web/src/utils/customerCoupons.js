export function couponAvailability(coupon, orderAmount = 0, now = Date.now()) {
  const amount = Number(orderAmount || 0)
  const threshold = Number(coupon?.threshold || 0)
  if (coupon?.status === 'used') return { usable: false, reason: '已使用' }
  if (coupon?.status === 'expired') return { usable: false, reason: '已过期' }
  if (coupon?.status === 'voided') return { usable: false, reason: '已作废' }
  if (coupon?.status === 'locked') return { usable: false, reason: '已被未付款订单占用' }
  if (coupon?.status && coupon.status !== 'unused') return { usable: false, reason: '当前不可用' }
  const validFrom = coupon?.valid_from ? Date.parse(coupon.valid_from) : NaN
  const validTo = coupon?.valid_to ? Date.parse(coupon.valid_to) : NaN
  if (Number.isFinite(validFrom) && validFrom > now) return { usable: false, reason: '尚未生效' }
  if (Number.isFinite(validTo) && validTo < now) return { usable: false, reason: '已过期' }
  if (amount > 0 && amount < threshold) {
    return { usable: false, reason: `还差 ¥${((threshold - amount) / 100).toFixed(2)} 达到使用门槛` }
  }
  return { usable: true, reason: threshold > 0 ? `满 ¥${(threshold / 100).toFixed(2)} 可用` : '无门槛可用' }
}

export function decorateCoupons(coupons = [], orderAmount = 0, now = Date.now()) {
  return (Array.isArray(coupons) ? coupons : []).map((coupon) => ({
    ...coupon,
    value: Number(coupon.amount || 0),
    ...couponAvailability(coupon, orderAmount, now)
  }))
}

export function bestUsableCoupon(coupons = []) {
  return coupons.filter((coupon) => coupon.usable)
    .sort((a, b) => Number(b.value || b.amount || 0) - Number(a.value || a.amount || 0))[0] || null
}

export const customerPhoneStorageKey = (storeId) => `customer_phone_store_${storeId}`

export function readSavedCustomerPhone(storage, storeId) {
  try { return storage?.getItem(customerPhoneStorageKey(storeId)) || '' } catch { return '' }
}

export function saveCustomerPhone(storage, storeId, phone) {
  try {
    if (/^1\d{10}$/.test(String(phone || '').trim())) {
      storage?.setItem(customerPhoneStorageKey(storeId), String(phone).trim())
    }
  } catch { /* session storage is optional */ }
}
