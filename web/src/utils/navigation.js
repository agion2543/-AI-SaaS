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

  if (isWithinRoute(pathname, '/merchant/orders') && pathname !== '/merchant/orders') {
    return '/merchant/orders'
  }
  if (isWithinRoute(pathname, '/merchant/stores') && pathname !== '/merchant/stores') {
    return '/merchant/stores'
  }
  if (isWithinRoute(pathname, '/merchant/share') && pathname !== '/merchant/share') {
    return '/merchant/share'
  }

  return pathname
}

export const getMerchantMobileActiveTab = (path) => {
  const pathname = normalizePath(path)

  if (
    isWithinRoute(pathname, '/m/merchant/table-board') ||
    isWithinRoute(pathname, '/m/merchant/orders') ||
    isWithinRoute(pathname, '/m/merchant/finance')
  ) return 1

  if (isWithinRoute(pathname, '/m/merchant/products')) return 2

  if (
    isWithinRoute(pathname, '/m/merchant/home') ||
    isWithinRoute(pathname, '/m/merchant/stores') ||
    isWithinRoute(pathname, '/m/merchant/quick-onboarding') ||
    isWithinRoute(pathname, '/m/merchant/group-buy') ||
    isWithinRoute(pathname, '/m/merchant/coupons') ||
    isWithinRoute(pathname, '/m/merchant/customers') ||
    isWithinRoute(pathname, '/m/merchant/ai')
  ) return 0

  if (
    isWithinRoute(pathname, '/m/merchant/mine') ||
    isWithinRoute(pathname, '/m/merchant/settings') ||
    isWithinRoute(pathname, '/m/merchant/subscription') ||
    // Tickets entry lives on the Mine page, so the tickets page highlights 我的.
    isWithinRoute(pathname, '/m/merchant/tickets')
  ) return 3

  // Keep a visible selection for future secondary merchant pages.
  return 0
}

// A-1 navigation registry: every merchant PC entry (sidebar leaves plus
// hidden/detail routes) with role + subscription tier. Guard and future
// sidebar rendering (A-4) share this; A-1 does not change menu appearance.
// access tiers: basic | basicNoExpired | growthReadOnly | growthOnly | service | subscription
export const merchantPcNavEntries = [
  { id: 'tableBoard', title: '桌台看板', path: '/merchant/table-board', group: '营业处理', order: 1, access: 'basic', staff: true },
  { id: 'orders', title: '订单管理', path: '/merchant/orders', group: '营业处理', order: 2, access: 'basic', staff: true, badge: 'orderAlerts' },
  { id: 'orderDetail', title: '订单详情', path: '/merchant/orders/:id', group: '营业处理', order: 3, access: 'basic', staff: true, hidden: true, highlight: '/merchant/orders' },
  { id: 'finance', title: '财务对账', path: '/merchant/finance', group: '营业处理', order: 4, access: 'growthReadOnly' },
  { id: 'stores', title: '门店管理', path: '/merchant/stores', group: '门店与商品', order: 5, access: 'basic' },
  { id: 'storeProducts', title: '商品管理', path: '/merchant/stores/:storeId/products', group: '门店与商品', order: 6, access: 'basic', hidden: true, highlight: '/merchant/stores' },
  { id: 'quickOnboarding', title: '快速开通', path: '/merchant/quick-onboarding', group: '门店与商品', order: 7, access: 'basic' },
  { id: 'dashboard', title: '经营概览', path: '/merchant/dashboard', group: '经营与营销', order: 8, access: 'basic' },
  { id: 'opsDashboard', title: '经营分析', path: '/merchant/ops-dashboard', group: '经营与营销', order: 9, access: 'growthOnly' },
  { id: 'monthlyReview', title: '月度复盘', path: '/merchant/monthly-review', group: '经营与营销', order: 10, access: 'growthOnly', hidden: true, highlight: '/merchant/ops-dashboard' },
  { id: 'customers', title: '顾客运营', path: '/merchant/customers', group: '经营与营销', order: 11, access: 'growthReadOnly' },
  { id: 'ai', title: 'AI 营销助手', path: '/merchant/ai', group: '经营与营销', order: 12, access: 'growthOnly' },
  { id: 'promotions', title: '优惠活动', path: '/merchant/promotions', group: '经营与营销', order: 13, access: 'growthReadOnly' },
  { id: 'share', title: '裂变活动', path: '/merchant/share', group: '经营与营销', order: 14, access: 'growthOnly', highlight: '/merchant/share' },
  { id: 'shareOverview', title: '裂变效果 · 看数', path: '/merchant/share/overview', group: '经营与营销', order: 15, access: 'growthOnly', hidden: true, highlight: '/merchant/share' },
  { id: 'shareSettings', title: '裂变效果 · 设置', path: '/merchant/share/settings', group: '经营与营销', order: 16, access: 'growthOnly', hidden: true, highlight: '/merchant/share' },
  { id: 'shareReview', title: '裂变效果 · 复盘', path: '/merchant/share/review', group: '经营与营销', order: 17, access: 'growthOnly', hidden: true, highlight: '/merchant/share' },
  { id: 'coupons', title: '券包与核销', path: '/merchant/coupons', group: '经营与营销', order: 18, access: 'growthReadOnly', staff: true },
  { id: 'promotionCalculator', title: '促销测算', path: '/merchant/promotion-calculator', group: '经营工具', order: 19, access: 'growthReadOnly' },
  { id: 'groupBuy', title: '团购入口', path: '/merchant/group-buy', group: '经营工具', order: 20, access: 'growthReadOnly' },
  { id: 'announcements', title: '平台公告', path: '/merchant/announcements', group: '服务中心', order: 21, access: 'service' },
  { id: 'tickets', title: '我的工单', path: '/merchant/tickets', group: '服务中心', order: 22, access: 'service' },
  { id: 'notifications', title: '站内通知', path: '/merchant/notifications', group: '服务中心', order: 23, access: 'service', staff: true, hidden: true },
  { id: 'paymentSettings', title: '收款设置', path: '/merchant/payment-settings', group: '服务与设置', order: 24, access: 'basic' },
  { id: 'profile', title: '商家资料', path: '/merchant/profile', group: '服务与设置', order: 25, access: 'basic' },
  // A-3: hidden registry entry only (no sidebar item, no staff flag so staff
  // can never enter); entry point stays in settings drawer until A-5.
  { id: 'staff', title: '店员账号', path: '/merchant/staff', group: '服务与设置', order: 26, access: 'basicNoExpired', hidden: true },
  { id: 'subscription', title: '订阅管理', path: '/merchant/subscription', group: '订阅', order: 27, access: 'subscription' }
]

const entryPathPattern = (entry) => new RegExp(
  `^${entry.path.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/:[^/]+/g, '[^/]+')}$`
)

export const merchantPcNavEntryForPath = (path) => {
  const pathname = normalizePath(path)
  return merchantPcNavEntries.find((entry) => entryPathPattern(entry).test(pathname)) || null
}
