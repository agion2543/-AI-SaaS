export function formatOrderMoney(cents) {
  return Number.isSafeInteger(cents) && cents >= 0 ? '¥' + (cents / 100).toFixed(2) : '—'
}
export function formatOrderTime(value) {
  const date = new Date(value)
  return value && !Number.isNaN(date.getTime()) ? date.toLocaleString('zh-CN', { hour12: false }) : '—'
}
export function externalExperienceItems(items) {
  return (Array.isArray(items) ? items : []).map(item => ({
    name: item.name, quantity: item.quantity,
    unitPriceCents: item.unit_price_cents, amountCents: item.amount_cents,
  }))
}
