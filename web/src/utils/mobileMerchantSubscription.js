import { ref } from 'vue'

const validMerchant = (merchant) => merchant && typeof merchant === 'object' && !Array.isArray(merchant)

export const merchantFromSubscriptionPayload = (payload) =>
  validMerchant(payload?.merchant) ? payload.merchant : null

export const mobileMerchantSubscriptionState = (payload, now = Date.now()) => {
  const merchant = merchantFromSubscriptionPayload(payload)
  if (!merchant) return 'unknown'
  // M-B1 follow-up: account status takes precedence over subscription
  // status. A pending/suspended account must never read as active/free
  // just because its subscription fields look valid; unknown account
  // states fail closed.
  if (merchant.status === 'pending') return 'pending'
  if (merchant.status === 'suspended') return 'paused'
  if (merchant.status !== 'active') return 'unknown'
  if (merchant.subscription_status === 'paused') return 'paused'
  if (merchant.subscription_status === 'free') return 'free'
  if (merchant.subscription_status !== 'active') return 'unknown'

  const expiry = merchant.subscription_expire_at || merchant.subscription_expired_at
  if (!expiry) return 'unknown'
  const expiresAt = new Date(expiry).getTime()
  if (!Number.isFinite(expiresAt)) return 'unknown'
  return expiresAt > now ? 'active' : 'expired'
}

export const mobileSubscriptionActions = (state) => ({
  canReadBusiness: ['active', 'free', 'expired'].includes(state),
  canWriteBusiness: state === 'active' || state === 'free',
  canUseGrowth: state === 'active',
  isBasicFree: state === 'free',
  canRenew: ['active', 'free', 'expired'].includes(state),
  canRecheck: ['pending', 'paused', 'unknown', 'error'].includes(state),
  showSupportPath: state === 'paused' || state === 'pending'
})

// M-B1 follow-up: classify a failed /info refresh by the real Axios error
// shape. Only 401/403 are authentication failures (clear login, back to
// login page); network errors, timeouts and 5xx keep the credential and
// surface as an unconfirmed ('error') subscription state.
export const classifyMobileMerchantInfoError = (error) => {
  const status = error?.response?.status
  return status === 401 || status === 403 ? 'auth' : 'error'
}

export const cachedMobileMerchantSubscriptionState = (now = Date.now()) => {
  try {
    const merchant = JSON.parse(localStorage.getItem('merchant_current') || 'null')
    return mobileMerchantSubscriptionState({ merchant }, now)
  } catch {
    return 'unknown'
  }
}

// M-B1: reactive shared subscription state. The route guard refreshes it
// from the server on every navigation (admin via /subscription, staff via
// /info which returns a read-only subscription summary); pages read this
// ref instead of a one-shot localStorage snapshot. Refresh failure sets
// 'error' and drops the cache so stale data never shows writable actions.
export const mobileSubscriptionState = ref('unknown')
export const mobileSubscriptionMerchant = ref(null)

export const setMobileMerchantSubscriptionMerchant = (merchant, now = Date.now()) => {
  const valid = merchant && typeof merchant === 'object' && !Array.isArray(merchant)
  mobileSubscriptionMerchant.value = valid ? merchant : null
  try {
    if (valid) localStorage.setItem('merchant_current', JSON.stringify(merchant))
    else localStorage.removeItem('merchant_current')
  } catch { /* storage unavailable: reactive state still updates */ }
  mobileSubscriptionState.value = mobileMerchantSubscriptionState({ merchant: valid ? merchant : null }, now)
  return mobileSubscriptionState.value
}

export const setMobileMerchantSubscriptionError = () => {
  mobileSubscriptionMerchant.value = null
  try { localStorage.removeItem('merchant_current') } catch { /* ignore */ }
  mobileSubscriptionState.value = 'error'
  return mobileSubscriptionState.value
}
