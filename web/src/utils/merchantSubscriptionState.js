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
  '订阅已到期：历史订单、顾客名单、优惠券、营业额及已开放的门店、商品、促销、团购等数据可只读查看；经营处理和未开放功能需续费后恢复。'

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
