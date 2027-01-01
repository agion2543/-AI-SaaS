import { merchantEntryAccess } from './merchantSubscriptionState.js'

const normalizePath = (value = '/') => {
  const pathname = String(value || '/').split(/[?#]/, 1)[0]
  const withLeadingSlash = pathname.startsWith('/') ? pathname : `/${pathname}`
  return withLeadingSlash.replace(/\/+$/, '') || '/'
}

const isWithinRoute = (pathname, basePath) => (
  pathname === basePath || pathname.startsWith(`${basePath}/`)
)

export const getMerchantPcActivePath = (path) => {
  const pathname = normalizePath(path)
  const entry = merchantPcNavEntryForPath(pathname)
  if (entry?.highlight) return entry.highlight
  if (entry && !entry.path.includes(':')) return entry.path
  return pathname
}

export const getMerchantMobileActiveTab = (path) => {
  const pathname = normalizePath(path)
  if (isWithinRoute(pathname, '/m/merchant/ai/chat')) return 0
  if (
    isWithinRoute(pathname, '/m/merchant/orders') ||
    isWithinRoute(pathname, '/m/merchant/tasks') ||
    isWithinRoute(pathname, '/m/merchant/notifications')
  ) return 2
  if (
    isWithinRoute(pathname, '/m/merchant/operations') ||
    isWithinRoute(pathname, '/m/merchant/products') ||
    isWithinRoute(pathname, '/m/merchant/table-board') ||
    isWithinRoute(pathname, '/m/merchant/customers') ||
    isWithinRoute(pathname, '/m/merchant/coupons') ||
    isWithinRoute(pathname, '/m/merchant/group-buy') ||
    isWithinRoute(pathname, '/m/merchant/finance') ||
    isWithinRoute(pathname, '/m/merchant/ai') ||
    isWithinRoute(pathname, '/m/merchant/stores')
  ) return 1
  if (
    isWithinRoute(pathname, '/m/merchant/mine') ||
    isWithinRoute(pathname, '/m/merchant/settings') ||
    isWithinRoute(pathname, '/m/merchant/subscription') ||
    isWithinRoute(pathname, '/m/merchant/tickets')
  ) return 3
  return 0
}

// A-1 navigation registry, A-4 sidebar structure: every merchant PC entry
// (sidebar leaves plus hidden/detail routes) with role + subscription tier.
// Guard and sidebar rendering share this single source; titles keep the
// wording merchants already see in the sidebar. access tiers:
// basic | basicNoExpired | growthReadOnly | growthOnly | service | subscription
// sidebar:false entries stay routable (drawer/deep link) but never render
// in the sidebar (profile/payment/subscription/staff move to drawer in A-5).
export const merchantPcNavEntries = [
  { id: 'dashboard', title: '经营概览', path: '/merchant/dashboard', group: '', order: 1, access: 'basic' },
  { id: 'tableBoard', title: '桌台看板', path: '/merchant/table-board', group: '营业处理', order: 2, access: 'basic', staff: true },
  { id: 'orders', title: '订单管理', path: '/merchant/orders', group: '营业处理', order: 3, access: 'basic', staff: true, badge: 'orderAlerts' },
  { id: 'orderDetail', title: '订单详情', path: '/merchant/orders/:id', group: '营业处理', order: 4, access: 'basic', staff: true, hidden: true, highlight: '/merchant/orders' },
  { id: 'coupons', title: '券包 / 核销', path: '/merchant/coupons', group: '营业处理', order: 5, access: 'growthReadOnly', staff: true },
  { id: 'stores', title: '门店管理', path: '/merchant/stores', group: '门店与商品', order: 6, access: 'basic' },
  { id: 'storeProducts', title: '商品管理', path: '/merchant/stores/:storeId/products', group: '门店与商品', order: 7, access: 'basic', hidden: true, highlight: '/merchant/stores' },
  // Quick onboarding stays for every admin in an allowed subscription
  // state regardless of onboarding completion; the layout makes no
  // onboarding-status request, so a failed request can never hide it.
  { id: 'quickOnboarding', title: '快速开通', path: '/merchant/quick-onboarding', group: '门店与商品', order: 8, access: 'basic' },
  { id: 'customers', title: '顾客列表', path: '/merchant/customers', group: '顾客与营销', order: 9, access: 'growthReadOnly' },
  { id: 'promotions', title: '优惠活动', path: '/merchant/promotions', group: '顾客与营销', order: 10, access: 'growthReadOnly' },
  { id: 'share', title: '裂变效果报告', path: '/merchant/share', group: '顾客与营销', order: 11, access: 'growthOnly', sidebar: false, highlight: '/merchant/share' }, // PC收敛:裂变/海报/文案在手机端,PC侧栏隐藏,深链保留
  { id: 'shareOverview', title: '裂变效果 · 看数', path: '/merchant/share/overview', group: '顾客与营销', order: 12, access: 'growthOnly', hidden: true, highlight: '/merchant/share' },
  { id: 'shareSettings', title: '裂变效果 · 设置', path: '/merchant/share/settings', group: '顾客与营销', order: 13, access: 'growthOnly', hidden: true, highlight: '/merchant/share' },
  { id: 'shareReview', title: '裂变效果 · 复盘', path: '/merchant/share/review', group: '顾客与营销', order: 14, access: 'growthOnly', hidden: true, highlight: '/merchant/share' },
  { id: 'groupBuy', title: '外部团购跳转入口', path: '/merchant/group-buy', group: '顾客与营销', order: 15, access: 'growthReadOnly' },
  { id: 'promotionCalculator', title: '促销测算', path: '/merchant/promotion-calculator', group: '顾客与营销', order: 16, access: 'growthReadOnly' },
  { id: 'opsDashboard', title: '经营分析', path: '/merchant/ops-dashboard', group: '数据与 AI', order: 17, access: 'growthOnly' },
  { id: 'monthlyReview', title: '月度复盘', path: '/merchant/monthly-review', group: '数据与 AI', order: 18, access: 'growthOnly', hidden: true, highlight: '/merchant/ops-dashboard' },
  { id: 'ai', title: '营销工具', path: '/merchant/ai', group: '数据与 AI', order: 19, access: 'growthOnly', sidebar: false }, // PC收敛:AI运营/海报/文案在手机助手,PC侧栏隐藏,深链保留
  { id: 'finance', title: '财务对账', path: '/merchant/finance', group: '财务', order: 20, access: 'growthReadOnly' },
  { id: 'announcements', title: '平台公告', path: '/merchant/announcements', group: '服务中心', order: 21, access: 'service' },
  { id: 'tickets', title: '我的工单', path: '/merchant/tickets', group: '服务中心', order: 22, access: 'service' },
  { id: 'notifications', title: '站内通知', path: '/merchant/notifications', group: '服务中心', order: 23, access: 'service', staff: true, hidden: true },
  { id: 'paymentSettings', title: '收款设置', path: '/merchant/payment-settings', group: '服务与设置', order: 24, access: 'basic', sidebar: false },
  { id: 'profile', title: '商家信息', path: '/merchant/profile', group: '服务与设置', order: 25, access: 'basic', sidebar: false },
  // A-3: hidden registry entry only (no sidebar item, no staff flag so staff
  // can never enter); entry point stays in settings drawer until A-5.
  { id: 'staff', title: '店员账号', path: '/merchant/staff', group: '服务与设置', order: 26, access: 'basicNoExpired', hidden: true, sidebar: false },
  { id: 'subscription', title: '订阅状态 / 升级', path: '/merchant/subscription', group: '订阅', order: 27, access: 'subscription', sidebar: false }
]

const entryPathPattern = (entry) => new RegExp(
  `^${entry.path.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/:[^/]+/g, '[^/]+')}$`
)

export const merchantPcNavEntryForPath = (path) => {
  const pathname = normalizePath(path)
  return merchantPcNavEntries.find((entry) => entryPathPattern(entry).test(pathname)) || null
}

// A-4: sidebar groups derived from the registry + A-1 entry判定. Basic
// free therefore never renders growth entries or growth badges; paused /
// unavailable / pending collapse to the service centre; staff only ever
// get their flagged entries. While the subscription state is unconfirmed
// the sidebar must not present a full usable menu: service centre only.
export const merchantPcSidebarGroups = ({ role = '', merchant = {}, now = Date.now(), confirmed = true } = {}) => {
  const groups = []
  const byGroup = new Map()
  const entries = [...merchantPcNavEntries].sort((a, b) => a.order - b.order)
  for (const entry of entries) {
    if (entry.hidden || entry.sidebar === false) continue
    if (!confirmed && entry.group !== '服务中心') continue
    if (!merchantEntryAccess(entry, { role, merchant, now }).visible) continue
    if (!byGroup.has(entry.group)) {
      const group = { group: entry.group, entries: [] }
      byGroup.set(entry.group, group)
      groups.push(group)
    }
    byGroup.get(entry.group).entries.push(entry)
  }
  return groups
}

// A-4 banner priority: at most one business banner at a time.
// paused lock > pending orders > renewal > expired read-only > basic-free
// note. Maintenance notice renders independently and never competes.
export const merchantPcActiveBanner = ({ paused = false, pendingOrders = false, renewal = false, expired = false, basicFree = false } = {}) => {
  if (paused) return 'paused'
  if (pendingOrders) return 'pendingOrders'
  if (renewal) return 'renewal'
  if (expired) return 'expired'
  if (basicFree) return 'basicFree'
  return null
}
