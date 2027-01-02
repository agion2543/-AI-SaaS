import { merchantRoleFromToken, merchantSubscriptionAccessState } from './merchantSubscriptionState.js'
import { isZhongcaokaOnly } from './productLine.js'

export const merchantProfileRole = (storage) => {
  try {
    return JSON.parse(storage?.getItem('merchant_profile') || 'null')?.role || ''
  } catch {
    return ''
  }
}

export const isMerchantStaff = (storage) => merchantProfileRole(storage) === 'merchant_staff'

// M-B1: mobile role display/entry decisions derive from the token claims,
// never from the forgeable merchant_profile cache. This is display-only;
// the backend re-verifies the JWT and DB role on every API call. Unknown
// or malformed tokens yield '' and must not default to admin.
export const merchantMobileRole = (storage) => merchantRoleFromToken(storage?.getItem('merchant_token') || '')
export const isMerchantStaffByToken = (storage) => merchantMobileRole(storage) === 'merchant_staff'

// M-B1: mobile action visibility mirroring the backend staff whitelist and
// subscription write gate. Staff keep accept/confirm-payment/complete,
// coupon redeem and table actions; reject/refund/manual-refund/void are
// admin-only. Unknown/error subscription states expose no writes.
export const merchantMobileActionVisibility = (role = '', subscriptionState = 'unknown') => {
  const isStaff = role === 'merchant_staff'
  const isAdmin = role === 'merchant_admin'
  const known = isStaff || isAdmin
  const canWrite = known && (subscriptionState === 'active' || subscriptionState === 'free')
  const canUseGrowth = known && subscriptionState === 'active'
  const adminWrite = isAdmin && canWrite
  // Batch L: expired merchants degrade to read-only plus in-flight
  // order handling (mirrors backend expiredMerchantInFlightWriteRoutes).
  const canHandleInFlight = known && (canWrite || subscriptionState === 'expired')
  const adminInFlight = isAdmin && canHandleInFlight
  return {
    role, isStaff, isAdmin, canWrite, canUseGrowth, canHandleInFlight,
    orders: { confirmPayment: canHandleInFlight, accept: canHandleInFlight, complete: canHandleInFlight, reject: adminWrite, refund: adminInFlight, rejectPaymentMark: canHandleInFlight },
    orderDetail: { confirmPayment: canHandleInFlight, accept: canHandleInFlight, complete: canHandleInFlight, reject: adminWrite, refund: adminInFlight, manualRefundRecord: adminInFlight, rejectPaymentMark: canHandleInFlight },
    coupons: { redeem: canUseGrowth, voidCoupon: isAdmin && canUseGrowth },
    tableBoard: { actions: canWrite }
  }
}

export const merchantStaffMobileAllowed = (path) => (
  path === '/m/merchant/home' ||
  path === '/m/merchant/operations' ||
  path === '/m/merchant/orders' ||
  path === '/m/merchant/counter-order' ||
  path.startsWith('/m/merchant/orders/') ||
  path === '/m/merchant/table-board' ||
  path === '/m/merchant/coupons' ||
  path === '/m/merchant/mine' ||
  path === '/m/merchant/settings' ||
  path === '/m/merchant/notifications'
)

// M-B1 follow-up: staff route decision by the server-confirmed account /
// subscription state. Pending and paused/suspended accounts are kept out
// of normal business pages (backend rejects every business API there) and
// land on Mine, where the shared status banner explains why. Expired
// keeps backend read-only pages; error/unknown keep read-only access with
// no write actions (action matrix) plus a retry banner.
const merchantStaffStatusPageAllowed = (path) => (
  path === '/m/merchant/mine' ||
  path === '/m/merchant/settings' ||
  path === '/m/merchant/notifications'
)

export const merchantStaffMobileRouteDecision = (path, state = 'unknown') => {
  if (!merchantStaffMobileAllowed(path)) return { allowed: false, redirect: '/m/merchant/home' }
  if ((state === 'pending' || state === 'paused') && !merchantStaffStatusPageAllowed(path)) {
    return { allowed: false, redirect: '/m/merchant/mine' }
  }
  return { allowed: true, redirect: '' }
}

export const merchantStaffPCAllowed = (path) => (
  path === '/merchant/orders' ||
  path.startsWith('/merchant/orders/') ||
  path === '/merchant/table-board' ||
  path === '/merchant/coupons' ||
  path === '/merchant/notifications'
)

const staffSubscriptionPlanText = (merchant) => {
  if (isZhongcaokaOnly(merchant)) return '种草卡独立版'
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
// Account status wins over subscription fields: pending is 账号待审核 (never
// 未开通套餐/服务中), suspended is 账号不可用, and a missing merchant (refresh
// failed) is 状态暂时无法确认 rather than 未开通套餐.
export const merchantStaffSubscriptionSummary = (merchant, now = Date.now()) => {
  if (!merchant || typeof merchant !== 'object' || !merchant.status) {
    const planText = '订阅状态暂时无法确认'
    const statusText = '状态待确认'
    return { planText, statusText, expiryText: '', summaryText: `店员账号 · ${planText}` }
  }
  if (merchant.status === 'pending') {
    const planText = '账号待审核'
    const statusText = '待确认'
    return { planText, statusText, expiryText: '', summaryText: `店员账号 · ${planText} · ${statusText}` }
  }
  if (merchant.status === 'suspended') {
    const planText = '账号不可用'
    const statusText = '已暂停'
    return { planText, statusText, expiryText: '', summaryText: `店员账号 · ${planText} · ${statusText}` }
  }
  const planText = staffSubscriptionPlanText(merchant)
  const expiryText = staffSubscriptionExpiryText(merchant)
  const expiry = merchant?.subscription_expire_at || merchant?.subscription_expired_at
  const expiresAt = expiry ? new Date(expiry).getTime() : NaN
  let statusText = '状态待确认'
  if (merchant?.subscription_status === 'paused') statusText = '已暂停'
  else if (merchant?.subscription_status === 'free' && merchant.status === 'active') statusText = '基础功能已开通'
  else if (merchant?.subscription_status === 'active' && merchant.status === 'active' && Number.isFinite(expiresAt)) statusText = expiresAt > now ? '服务中' : '已到期'
  else if (merchant?.subscription_status === 'inactive') statusText = '未开通'

  const parts = ['店员账号', planText]
  if (!(merchant?.subscription_status === 'free' && statusText === '基础功能已开通')) parts.push(statusText)
  if (expiryText) parts.push(expiryText)
  return { planText, statusText, expiryText, summaryText: parts.join(' · ') }
}

// A-2: merchant PC in-page action visibility for the four staff-reachable
// pages (orders, order detail, coupons, table board). Role must come from
// merchantRoleFromToken (A-1); canWrite is the page's existing subscription
// write gate. This only mirrors the backend staff whitelist for display:
// admin-only actions are hidden from staff, staff legal actions stay open.
// Existing exports above keep their semantics for mobile callers.
export const merchantPcActionVisibility = (role = '', canWrite = true) => {
  const isStaff = role === 'merchant_staff'
  const isAdmin = role === 'merchant_admin'
  const adminWrite = isAdmin && canWrite
  return {
    isStaff,
    isAdmin,
    orders: {
      financeEntry: isAdmin,
      afterSalesEntry: isAdmin,
      closeOrder: adminWrite,
      noteEdit: adminWrite,
      confirmPayment: canWrite,
      accept: canWrite,
      complete: canWrite,
      batchAccept: canWrite,
      batchComplete: canWrite,
      print: true
    },
    orderDetail: {
      refundEntry: adminWrite,
      refundAdvice: adminWrite,
      manualRefundRecord: adminWrite,
      closeOrder: adminWrite,
      noteEdit: adminWrite,
      confirmPayment: canWrite,
      accept: canWrite,
      complete: canWrite,
      print: true,
      contactCustomer: true,
      refundRecordsView: true,
      // Read-only records entry for staff (any subscription state) and for
      // expired admins whose refundEntry is off; writable admins keep the
      // original 售后退款 entry instead.
      refundRecordsEntry: isStaff || (isAdmin && !canWrite)
    },
    coupons: {
      redeem: canWrite,
      voidCoupon: adminWrite
    },
    tableBoard: {
      configureTables: isAdmin,
      createStore: adminWrite,
      tableStatusActions: true,
      confirmPayment: true,
      accept: true,
      complete: true,
      print: true
    }
  }
}

// A-2 fix: coupon page description. Staff identity takes priority over
// subscription state so staff copy never implies void permission; expired
// staff only hear about query/trace and redemption being subscription-gated.
export const merchantCouponDescription = (isStaff = false, canWrite = true) => {
  if (isStaff) {
    return canWrite
      ? '集中查看 AI 裂变海报、好友下单和复购奖励产生的券，支持按手机号查询、手动核销和追溯来源订单。'
      : '集中查看 AI 裂变海报、好友下单和复购奖励产生的券，订阅到期后仅可查询券包和追溯来源订单，核销需续费后恢复。'
  }
  return `集中查看 AI 裂变海报、好友下单和复购奖励产生的券，${canWrite ? '支持按手机号查询、手动核销、作废和追溯来源订单。' : '订阅到期后仅可查询券包和追溯来源订单，核销与作废需续费后恢复。'}`
}

// A-3: shared disable-confirmation for the staff page and the legacy
// settings drawer. Disabling requires confirmDisable to resolve; a
// rejection (user cancel/close) must not call the status API. Enabling
// keeps the original one-click behaviour.
export const toggleMerchantStaffStatusWithConfirmation = async ({ staff, confirmDisable, updateStatus }) => {
  const disabling = staff?.status === 'active'
  if (disabling) {
    try {
      await confirmDisable(staff)
    } catch {
      return { changed: false, cancelled: true }
    }
  }
  const status = disabling ? 'disabled' : 'active'
  await updateStatus(staff.id, status)
  return { changed: true, cancelled: false, status }
}

// A-3/A-5: settings-drawer staff-management entry gate. Only free/active
// admins see the entry (which now only navigates to /merchant/staff);
// expired/paused/unavailable/pending admins, staff role and unconfirmed
// state do not, matching the staff page and the backend whitelist.
export const merchantStaffDrawerAccess = ({ isStaff = false, merchant = null, subscriptionConfirmed = false, now = Date.now() } = {}) => {
  if (isStaff || !subscriptionConfirmed || !merchant) return { visible: false, canLoad: false }
  const state = merchantSubscriptionAccessState(merchant, now)
  if (state !== 'free' && state !== 'active') return { visible: false, canLoad: false }
  return { visible: true, canLoad: true }
}

