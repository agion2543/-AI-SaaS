// 批次B：增长版老板首页收敛为简报+AI区+桌台紧凑条，经营概览与常用功能
// 不再堆叠（经营页已有入口）；非增长版保持原四段。
export const merchantMobileHomeSections = (state) => {
  if (state === 'active') return ['orders', 'ai', 'tables']
  return ['orders', 'overview', 'entries', 'tables']
}

// 首页常用功能聚合入口：只放已有功能，按套餐与店员权限过滤。
// 基础免费版隐藏非基础入口；店员只见订单/桌台/核销/通知/设置。
export const merchantMobileHomeEntries = (state, isStaff = false) => {
  if (isStaff) return [
    { key: 'orders', title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
    { key: 'tables', title: '桌台', icon: 'wap-home-o', to: '/m/merchant/table-board' },
    { key: 'coupons', title: '优惠券核销', icon: 'coupon-o', to: '/m/merchant/coupons' },
    { key: 'notifications', title: '站内通知', icon: 'bell', to: '/m/merchant/notifications' },
    { key: 'settings', title: '设置', icon: 'setting-o', to: '/m/merchant/settings' }
  ]
  const base = [
    { key: 'orders', title: '订单', icon: 'orders-o', to: '/m/merchant/orders' },
    { key: 'tables', title: '桌台', icon: 'wap-home-o', to: '/m/merchant/table-board' },
    { key: 'products', title: '商品', icon: 'shop-o', to: '/m/merchant/products' },
    { key: 'stores', title: '门店', icon: 'wap-home-o', to: '/m/merchant/stores' }
  ]
  const growth = state === 'active' || state === 'expired' ? [
    { key: 'finance', title: '财务', icon: 'chart-trending-o', to: '/m/merchant/finance' },
    { key: 'coupons', title: '优惠券', icon: 'coupon-o', to: '/m/merchant/coupons' },
    { key: 'customers', title: '顾客', icon: 'friends-o', to: '/m/merchant/customers' },
    ...(state === 'active' ? [{ key: 'ai', title: '营销工具', icon: 'volume-o', to: '/m/merchant/ai' }] : [])
  ] : []
  const settings = state === 'expired'
    ? [{ key: 'subscription', title: '订阅', icon: 'gem-o', to: '/m/merchant/subscription' }]
    : [{ key: 'settings', title: '设置', icon: 'setting-o', to: '/m/merchant/settings' }]
  return [...base, ...growth, ...settings]
}

export const merchantMobileMineGroups = (state) => {
  const growth = state === 'active'
  const expiredReadOnly = state === 'expired'
  const daily = [
    { key: 'products', title: '商品', icon: 'shop-o', to: '/m/merchant/products' },
    { key: 'stores', title: '门店管理', icon: 'wap-home-o', to: '/m/merchant/stores' },
    { key: 'quick-onboarding', title: '快速开通', icon: 'passed', to: '/m/merchant/quick-onboarding' }
  ]
  const growthItems = growth || expiredReadOnly ? [
    { key: 'coupons', title: '优惠券', icon: 'coupon-o', to: '/m/merchant/coupons' },
    { key: 'customers', title: '顾客', icon: 'friends-o', to: '/m/merchant/customers' },
    { key: 'group-buy', title: '团购运营', icon: 'gift-o', to: '/m/merchant/group-buy' },
    { key: 'finance', title: '订单汇总', icon: 'chart-trending-o', to: '/m/merchant/finance' },
    ...(growth ? [{ key: 'ai', title: '营销工具', icon: 'volume-o', to: '/m/merchant/ai' }] : [])
  ] : []
  return [
    { key: 'daily', title: '日常管理', items: daily },
    ...(growthItems.length ? [{ key: 'growth', title: expiredReadOnly ? '经营数据（只读）' : '增长经营', items: growthItems }] : []),
    {
      key: 'settings',
      title: '设置',
      items: [
        { key: 'account-settings', title: '账户与设置', icon: 'setting-o', to: '/m/merchant/settings' },
        { key: 'subscription', title: '订阅状态', icon: 'gem-o', to: '/m/merchant/subscription' },
        { key: 'notifications', title: '站内通知', icon: 'bell', to: '/m/merchant/notifications' },
        { key: 'tickets', title: '我的工单', icon: 'service-o', to: '/m/merchant/tickets' }
      ]
    }
  ]
}

export const shouldShowMerchantOrderAlertPanel = (path) => path === '/m/merchant/home'
