// Partner feedback entry (Z-1 entry, Z-2a one-time ticket jump).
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

// Z-2a: the jump carries only the one-time ticket issued by the backend.
// No order number, access token, phone, or order data is appended.
export function buildPartnerFeedbackUrl(rawUrl, ticket) {
  const target = resolvePartnerFeedbackUrl(rawUrl)
  const value = String(ticket ?? '').trim()
  if (!target || !value) return ''
  const parsed = new URL(target)
  parsed.searchParams.set('ticket', value)
  return parsed.href
}

// Same-window jump with a short click lock so rapid taps cannot trigger
// repeated navigation.
export function createPartnerFeedbackNavigator({ url, navigate, lockMs = 3000 } = {}) {
  let lockedUntil = 0
  return {
    open(ticket, now = Date.now()) {
      const target = buildPartnerFeedbackUrl(url, ticket)
      if (!target || typeof navigate !== 'function') return false
      if (now < lockedUntil) return false
      lockedUntil = now + lockMs
      navigate(target)
      return true
    }
  }
}

// Self-built experience share takes precedence: when the store has it
// enabled (localAvailable === true) the partner card is hidden so the
// customer never sees two same-name cards. While availability is still
// unknown (null) and the local entry may appear, keep the partner card
// hidden to avoid a flash; once known disabled (false) it shows again.
export function shouldShowPartnerEntryWithLocal(partnerEligible, localMayShow, localAvailable) {
  if (!partnerEligible) return false
  if (!localMayShow) return true
  return localAvailable === false
}
