// M-C-B-PATCH-2B: where the authorization-revocation entry may appear on
// the subscription-status pages. Role comes from signed token claims and
// merchant state from the server subscription response; this only mirrors
// backend authorization for display — PATCH-2A backend checks (admin only,
// own merchant, idempotent) remain the final authority.
//
// Admins who already reach the panel through the PC profile page / H5
// settings page must not get a duplicate entry on the subscription page.
// PATCH-2B-PATCH-1: on PC that reachability is decided by the existing PC
// permission matrix (merchantEntryAccess over the registry profile entry),
// not by a hard-coded state list — pending admins can open the profile
// page, and a suspended account whose subscription fields still classify
// as active/expired can too, so both already have the entry there.
// Paused admins, and suspended admins whose profile entry the matrix
// denies, get the narrow authorization-only block on the subscription
// page (their guard landing page) instead. Staff and unconfirmed
// identity/state never see it.
import { merchantEntryAccess } from './merchantSubscriptionState.js'
import { merchantPcNavEntries } from './navigation.js'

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

// The registry entry the PC guard itself uses for /merchant/profile, so
// this check can never drift from actual profile reachability.
const PC_PROFILE_ENTRY = merchantPcNavEntries.find((entry) => entry.id === 'profile')

// PC subscription page: merchant object from the server response. Show
// the narrow entry only for a confirmed admin in a state that may need
// it AND whose profile page (which already carries the panel) is not
// reachable under the existing PC permission matrix.
export const showAuthorizationOnPcSubscription = ({ role = '', merchant = {}, hasLoaded = false, now = Date.now() } = {}) =>
  role === 'merchant_admin' && hasLoaded === true &&
  SUBSCRIPTION_PAGE_STATES.includes(merchantAuthorizationEntryState(merchant, now)) &&
  !merchantEntryAccess(PC_PROFILE_ENTRY, { role, merchant, now }).visible

// H5 subscription page: mobile state already maps suspended -> paused
// and pending -> pending; loading/error/unknown never show the entry.
export const showAuthorizationOnMobileSubscription = ({ role = '', state = 'unknown' } = {}) =>
  role === 'merchant_admin' && (state === 'pending' || state === 'paused')
