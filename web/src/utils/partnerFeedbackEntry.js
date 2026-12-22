// Z-1 partner feedback entry (pure jump, no order data is shared).
//
// The entry is configured at build time via VITE_PARTNER_FEEDBACK_URL.
// When the variable is unset or invalid the entry must not render, which
// is also the rollback switch: rebuild without the variable to disable.

export function resolvePartnerFeedbackUrl(rawUrl) {
  const text = String(rawUrl ?? '').trim()
  if (!text) return ''
  let parsed
  try {
    parsed = new URL(text)
  } catch {
    return ''
  }
  if (parsed.protocol !== 'https:' && parsed.protocol !== 'http:') return ''
  if (parsed.username || parsed.password) return ''
  return parsed.href
}

// Mirrors backend orderPaymentSatisfied (internal/service/order_safety.go):
// zero-amount orders need no payment; otherwise merchant-confirmed receipt
// (paid_at) is required. Manual confirmation is not channel arrival.
export function orderPaymentSatisfied(order) {
  if (!order) return false
  if (order.paid_at) return true
  const rawAmount = order.total_amount ?? order.amount
  if (rawAmount === null || rawAmount === undefined || rawAmount === '') return false
  const amount = Number(rawAmount)
  return Number.isFinite(amount) && amount === 0
}

// Only a completed order counts as consumption finished. accepted/ready
// (and every other status) must not show the entry.
export function shouldShowPartnerFeedbackEntry(order, rawUrl) {
  if (!resolvePartnerFeedbackUrl(rawUrl)) return false
  if (order?.status !== 'completed') return false
  return orderPaymentSatisfied(order)
}

// Same-window jump with a short click lock so rapid taps cannot trigger
// repeated navigation. The configured URL is used exactly as provided:
// no order number, access token, phone, or any order data is appended.
export function createPartnerFeedbackNavigator({ url, navigate, lockMs = 3000 } = {}) {
  const target = resolvePartnerFeedbackUrl(url)
  let lockedUntil = 0
  return {
    open(now = Date.now()) {
      if (!target || typeof navigate !== 'function') return false
      if (now < lockedUntil) return false
      lockedUntil = now + lockMs
      navigate(target)
      return true
    }
  }
}
