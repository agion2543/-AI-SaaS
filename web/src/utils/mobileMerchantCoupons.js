// Backend contract for GET /merchant/coupons (share_controller.MerchantCoupons):
// data is { stats: { total, unused, locked, used, expired, voided, channels }, list, total }.
// These are issued reward coupons (ReferralCoupon), not merchant-created
// coupon templates, so there is no create/edit payload on this page.
export const merchantCouponStatusTabs = [
  { label: '全部', value: '' },
  { label: '未使用', value: 'unused' },
  { label: '订单占用', value: 'locked' },
  { label: '已核销', value: 'used' },
  { label: '已过期', value: 'expired' },
  { label: '已作废', value: 'voided' }
]

const statusLabels = {
  unused: '未使用',
  locked: '订单占用',
  used: '已核销',
  expired: '已过期',
  voided: '已作废'
}

const statusTypes = {
  unused: 'success',
  locked: 'warning',
  used: 'primary',
  expired: 'default',
  voided: 'danger'
}

export const merchantCouponStatusLabel = (status) => statusLabels[status] || status || '-'

export const merchantCouponStatusType = (status) => statusTypes[status] || 'default'

export const merchantCouponOwnerTypeLabel = (ownerType) => ({
  new_customer: '好友新客券',
  referrer: '分享人奖励券'
}[ownerType] || '奖励券')

export const emptyMerchantCouponStats = () => ({
  total: 0,
  unused: 0,
  locked: 0,
  used: 0,
  expired: 0,
  voided: 0
})

export const normalizeMerchantCouponPage = (payload) => {
  const data = payload && typeof payload === 'object' ? payload : {}
  const stats = data.stats && typeof data.stats === 'object' ? data.stats : {}
  return {
    stats: {
      total: Number(stats.total || 0),
      unused: Number(stats.unused || 0),
      locked: Number(stats.locked || 0),
      used: Number(stats.used || 0),
      expired: Number(stats.expired || 0),
      voided: Number(stats.voided || 0)
    },
    list: Array.isArray(data.list) ? data.list : [],
    total: Number(data.total || 0)
  }
}

export const buildMerchantCouponParams = ({ phone = '', status = '', page = 1, pageSize = 20 } = {}) => {
  const params = { page, page_size: pageSize }
  const trimmedPhone = String(phone || '').trim()
  if (trimmedPhone) params.phone = trimmedPhone
  if (status) params.status = status
  return params
}

// Manual redeem/void is only valid for an unused coupon while the merchant
// can still write; an expired subscription keeps the page read-only.
export const canActOnMerchantCoupon = (coupon, canWrite) =>
  Boolean(canWrite && coupon?.status === 'unused')
