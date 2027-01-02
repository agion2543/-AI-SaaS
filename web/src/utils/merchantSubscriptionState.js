import { isZhongcaokaOnly } from './productLine.js'

export const merchantSubscriptionExpiry = (merchant = {}) =>
  merchant.subscription_expire_at || merchant.subscription_expired_at || null

export const isMerchantSubscriptionActive = (merchant = {}, now = Date.now()) => {
  if (merchant.subscription_status !== 'active') return false
  const expiry = merchantSubscriptionExpiry(merchant)
  if (!expiry) return false
  const expiresAt = new Date(expiry).getTime()
  return Number.isFinite(expiresAt) && expiresAt > now
}

export const isMerchantBasicFree = (merchant = {}) =>
  merchant.subscription_status === 'free' && !['pending', 'suspended', 'inactive'].includes(merchant.status)

export const merchantSubscriptionAccessState = (merchant = {}, now = Date.now()) => {
  if (merchant.subscription_status === 'paused') return 'paused'
  if (isMerchantBasicFree(merchant)) return 'free'
  if (isMerchantSubscriptionActive(merchant, now)) return 'active'
  if (merchant.subscription_status === 'active') {
    const expiry = merchantSubscriptionExpiry(merchant)
    const expiresAt = expiry ? new Date(expiry).getTime() : NaN
    if (Number.isFinite(expiresAt) && expiresAt <= now) return 'expired'
  }
  return 'unavailable'
}

// P3 fix: whether a merchant route may open under the given subscription
// access state. Support tickets and announcements carry
// meta.allowNoSubscription so merchants who never subscribed or whose
// subscription is paused can still reach support and read announcements.
// This only reads the access state; it does not change what
// merchantSubscriptionAccessState returns.
export const isMerchantRouteAllowedBySubscription = (accessState, meta = {}) => {
  if (accessState === 'active') return true
  if (accessState === 'free' && meta.allowBasicFree) return true
  if (accessState === 'expired' && meta.allowExpiredReadOnly) return true
  if (meta.allowNoSubscription) return true
  return false
}

export const expiredMerchantReadOnlyNotice =
  '订阅已到期：可只读查看历史数据，并可继续处理在途订单（确认收款、退回核对、接单、完成、退款登记）；不能新增或修改门店/商品/收款配置，AI 助手等增长功能需续费后恢复。'

export const merchantSubscriptionActions = (accessState) => ({
  canReadBusiness: ['active', 'free', 'expired'].includes(accessState),
  canWriteBusiness: accessState === 'active' || accessState === 'free',
  canUseGrowth: accessState === 'active',
  isBasicFree: accessState === 'free',
  isExpiredReadOnly: accessState === 'expired'
})

export const merchantCanWriteBusiness = (merchant = {}, now = Date.now()) =>
  merchantSubscriptionActions(merchantSubscriptionAccessState(merchant, now)).canWriteBusiness

export const merchantSubscriptionDisplayState = (merchant = {}, now = Date.now()) => {
  const status = String(merchant.subscription_status || '')
  const expiry = merchantSubscriptionExpiry(merchant)
  const expiresAt = expiry ? new Date(expiry).getTime() : 0

  if (status === 'free' && !['pending', 'suspended', 'inactive'].includes(merchant.status)) {
    if (isZhongcaokaOnly(merchant)) {
      return { title: '种草卡独立版', hint: '评价宣传获客，升级商擎后数据保留' }
    }
    return { title: '基础免费版', hint: '基础经营功能可直接使用，增长功能升级后开放' }
  }
  if (status === 'paused') {
    if (Number.isFinite(expiresAt) && expiresAt > now) {
      return {
        title: '已暂停',
        hint: merchant.subscription_pause_reason || '订阅仍在有效期内，但当前已暂停使用'
      }
    }
    return { title: '已过期', hint: '暂停期间订阅已到期，续费后可以恢复' }
  }
  if (expiry && (!Number.isFinite(expiresAt) || expiresAt <= now)) {
    return { title: '已过期', hint: '续费后可恢复商家工作台服务' }
  }
  if (status === 'active') {
    if (!expiry) return { title: '状态异常', hint: '订阅缺少到期时间，当前不可使用' }
    const daysRemaining = Math.ceil((expiresAt - now) / 86400000)
    if (daysRemaining <= 7) return { title: '即将到期', hint: '建议提前续费，避免影响使用' }
    return { title: '服务中', hint: '当前订阅可正常使用' }
  }
  if (status === 'pending') return { title: '待确认', hint: '付款确认后才会开通商家工作台' }
  return { title: '未开通', hint: '基础免费版可直接使用，增长功能需升级后开放' }
}

// A-1: single source of truth for merchant PC entry visibility.
// Role comes from the signed token claims (backend re-verifies the token on
// every API call); localStorage profile data is never a fact source.
export const merchantRoleFromToken = (token = '') => {
  try {
    const payload = String(token).split('.')[1]
    if (!payload) return ''
    const normalized = payload.replace(/-/g, '+').replace(/_/g, '/')
    const padded = normalized.padEnd(Math.ceil(normalized.length / 4) * 4, '=')
    const claims = JSON.parse(atob(padded))
    return ['merchant_admin', 'merchant_staff'].includes(claims.role) ? claims.role : ''
  } catch {
    return ''
  }
}

const PENDING_ALLOWED_IDS = ['profile', 'subscription', 'announcements', 'tickets', 'notifications']

// entry.access tiers mirror existing route meta + backend subscription
// middleware; this function must never widen what the backend allows:
// basic | basicNoExpired (A-3 staff page: free/active admin only, expired
// denied to match backend whitelist without /staff) | growthReadOnly
// (expired read-only) | growthOnly | service | subscription
export const merchantEntryAccess = (entry = {}, { role = '', merchant = {}, now = Date.now() } = {}) => {
  const denied = { visible: false, readOnly: false, canWrite: false }
  const isStaff = role === 'merchant_staff'
  if (isStaff && !entry.staff) return denied
  if (!isStaff && role !== 'merchant_admin') return denied
  if (merchant.status === 'pending') {
    if (isStaff) return entry.id === 'notifications' ? { visible: true, readOnly: false, canWrite: true } : denied
    if (!PENDING_ALLOWED_IDS.includes(entry.id)) return denied
    return { visible: true, readOnly: entry.id !== 'profile' && entry.id !== 'tickets', canWrite: entry.id === 'profile' || entry.id === 'tickets' }
  }
  const state = merchantSubscriptionAccessState(merchant, now)
  const tier = entry.access || 'growthOnly'
  if (tier === 'service') return { visible: true, readOnly: false, canWrite: true }
  if (tier === 'subscription') return isStaff ? denied : { visible: true, readOnly: false, canWrite: true }
  if (state === 'active') return { visible: true, readOnly: false, canWrite: true }
  if (state === 'free' && (tier === 'basic' || tier === 'basicNoExpired')) return { visible: true, readOnly: false, canWrite: true }
  if (state === 'expired' && (tier === 'basic' || tier === 'growthReadOnly')) {
    return { visible: true, readOnly: true, canWrite: false }
  }
  return denied
}

export const merchantAccessState = ({ role = '', merchant = {}, entries = [], now = Date.now() } = {}) => {
  const access = {}
  for (const entry of entries) access[entry.id] = merchantEntryAccess(entry, { role, merchant, now })
  return {
    role,
    isStaff: role === 'merchant_staff',
    subscriptionState: merchant.status === 'pending' ? 'pending' : merchantSubscriptionAccessState(merchant, now),
    entries: access,
    landingPath: role === 'merchant_staff' ? '/merchant/orders' : '/merchant/dashboard'
  }
}
