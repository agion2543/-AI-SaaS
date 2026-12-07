export const merchantProfileRole = (storage) => {
  try {
    return JSON.parse(storage?.getItem('merchant_profile') || 'null')?.role || ''
  } catch {
    return ''
  }
}

export const isMerchantStaff = (storage) => merchantProfileRole(storage) === 'merchant_staff'

export const merchantStaffMobileAllowed = (path) => (
  path === '/m/merchant/home' ||
  path === '/m/merchant/orders' ||
  path.startsWith('/m/merchant/orders/') ||
  path === '/m/merchant/table-board' ||
  path === '/m/merchant/coupons' ||
  path === '/m/merchant/mine' ||
  path === '/m/merchant/settings' ||
  path === '/m/merchant/notifications'
)

export const merchantStaffPCAllowed = (path) => (
  path === '/merchant/orders' ||
  path.startsWith('/merchant/orders/') ||
  path === '/merchant/table-board' ||
  path === '/merchant/coupons' ||
  path === '/merchant/notifications'
)

const staffSubscriptionPlanText = (merchant) => {
  if (merchant?.subscription_status === 'free') return '基础免费版'
  const plan = String(merchant?.subscription_plan || '').trim()
  if (!plan || plan === 'none') return '未开通套餐'
  if (plan === 'month' || plan.includes('月')) return '月付增长版'
  if (plan === 'year' || plan.includes('年')) return '年付增长版'
  return plan
}

const staffSubscriptionExpiryText = (merchant) => {
  const expiry = merchant?.subscription_expire_at || merchant?.subscription_expired_at
  if (!expiry) return merchant?.subscription_status === 'free' ? '无到期时间' : ''
  const date = new Date(expiry)
  if (!Number.isFinite(date.getTime())) return ''
  const formatted = new Intl.DateTimeFormat('zh-CN', {
    timeZone: 'Asia/Shanghai', year: 'numeric', month: '2-digit', day: '2-digit'
  }).format(date).replaceAll('/', '-')
  return `到期 ${formatted}`
}

// Read-only display for staff: plan/status/expiry only, never price or payment.
export const merchantStaffSubscriptionSummary = (merchant, now = Date.now()) => {
  const planText = staffSubscriptionPlanText(merchant)
  const expiryText = staffSubscriptionExpiryText(merchant)
  const expiry = merchant?.subscription_expire_at || merchant?.subscription_expired_at
  const expiresAt = expiry ? new Date(expiry).getTime() : NaN
  let statusText = '状态待确认'
  if (merchant?.status === 'suspended' || merchant?.subscription_status === 'paused') statusText = '已暂停'
  else if (merchant?.subscription_status === 'free') statusText = '基础功能已开通'
  else if (merchant?.subscription_status === 'active' && Number.isFinite(expiresAt)) statusText = expiresAt > now ? '服务中' : '已到期'
  else if (merchant?.subscription_status === 'inactive') statusText = '未开通'

  const parts = ['店员账号', planText]
  if (!(merchant?.subscription_status === 'free' && statusText === '基础功能已开通')) parts.push(statusText)
  if (expiryText) parts.push(expiryText)
  return { planText, statusText, expiryText, summaryText: parts.join(' · ') }
}
