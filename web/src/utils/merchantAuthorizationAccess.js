// M-C-B-PATCH-2B: where the authorization-revocation entry may appear on
// the subscription-status pages. Role comes from signed token claims and
// merchant state from the server subscription response; this only mirrors
// backend authorization for display — PATCH-2A backend checks (admin only,
// own merchant, idempotent) remain the final authority.
//
// Active/free/expired admins already reach the panel through the PC
// profile page / H5 settings page, so the subscription page must not add
// a duplicate entry for them. Pending/paused/suspended admins cannot
// reach those pages, so the subscription page (their guard landing page)
// carries a narrow authorization-only block instead. Staff and
// unconfirmed identity/state never see it.
export const merchantAuthorizationEntryState = (merchant = {}, now = Date.now()) => {
  if (!merchant || typeof merchant !== 'object' || Array.isArray(merchant)) return 'unknown'
  // Account status first, for this entry only: a suspended/pending
  // account must classify as such even if subscription fields look
  // active/free (PC global classification is a separate legacy issue).
  if (merchant.status === 'pending') return 'pending'
  if (merchant.status === 'suspended') return 'suspended'
  if (merchant.status !== 'active') return 'unknown'
  if (merchant.subscription_status === 'paused') return 'paused'
  if (merchant.subscription_status === 'free') return 'free'
  if (merchant.subscription_status !== 'active') return 'unknown'
  const expiry = merchant.subscription_expire_at || merchant.subscription_expired_at
  const expiresAt = expiry ? new Date(expiry).getTime() : NaN
  if (!Number.isFinite(expiresAt)) return 'unknown'
  return expiresAt > now ? 'active' : 'expired'
}

const SUBSCRIPTION_PAGE_STATES = ['pending', 'paused', 'suspended']

// PC subscription page: merchant object from the server response.
export const showAuthorizationOnPcSubscription = ({ role = '', merchant = {}, hasLoaded = false, now = Date.now() } = {}) =>
  role === 'merchant_admin' && hasLoaded === true &&
  SUBSCRIPTION_PAGE_STATES.includes(merchantAuthorizationEntryState(merchant, now))

// H5 subscription page: mobile state already maps suspended -> paused
// and pending -> pending; loading/error/unknown never show the entry.
export const showAuthorizationOnMobileSubscription = ({ role = '', state = 'unknown' } = {}) =>
  role === 'merchant_admin' && (state === 'pending' || state === 'paused')
