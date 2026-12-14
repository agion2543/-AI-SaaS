import { ref } from 'vue'

const validMerchant = (merchant) => merchant && typeof merchant === 'object' && !Array.isArray(merchant)

export const merchantFromSubscriptionPayload = (payload) =>
  validMerchant(payload?.merchant) ? payload.merchant : null

export const mobileMerchantSubscriptionState = (payload, now = Date.now()) => {
  const merchant = merchantFromSubscriptionPayload(payload)
  if (!merchant) return 'unknown'
  if (merchant.status === 'suspended' || merchant.subscription_status === 'paused') return 'paused'
  if (merchant.subscription_status === 'free' && merchant.status === 'active') return 'free'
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
  canRecheck: state === 'paused' || state === 'unknown' || state === 'error',
  showSupportPath: state === 'paused'
})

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
