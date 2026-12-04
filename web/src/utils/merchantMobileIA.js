export const merchantMobileHomeSections = (state) => {
  const sections = ['orders', 'tables']
  if (state === 'active') sections.push('ai')
  return sections
}

export const merchantMobileMineGroups = (state) => {
  const growth = state === 'active'
  const expiredReadOnly = state === 'expired'
  const daily = [
    { key: 'products', title: '商品', icon: 'shop-o', to: '/m/merchant/products' },
    { key: 'stores', title: '门店管理', icon: 'wap-home-o', to: '/m/merchant/stores' },
    { key: 'quick-onboarding', title: '快速开通', icon: 'passed', to: '/m/merchant/quick-onboarding' },
    ...(!expiredReadOnly ? [{ key: 'settings', title: '商家设置', icon: 'setting-o', to: '/m/merchant/settings' }] : [])
  ]
  const growthItems = growth || expiredReadOnly ? [
    { key: 'coupons', title: '优惠券', icon: 'coupon-o', to: '/m/merchant/coupons' },
    { key: 'customers', title: '顾客', icon: 'friends-o', to: '/m/merchant/customers' },
    { key: 'group-buy', title: '团购运营', icon: 'gift-o', to: '/m/merchant/group-buy' },
    { key: 'finance', title: '订单汇总', icon: 'chart-trending-o', to: '/m/merchant/finance' },
    ...(growth ? [{ key: 'ai', title: 'AI运营助手', icon: 'chat-o', to: '/m/merchant/ai' }] : [])
  ] : []
  return [
    { key: 'daily', title: '日常管理', items: daily },
    ...(growthItems.length ? [{ key: 'growth', title: expiredReadOnly ? '经营数据（只读）' : '增长经营', items: growthItems }] : []),
    {
      key: 'settings',
      title: '设置',
      items: [
        { key: 'account', title: '账号与版本', icon: 'manager-o', to: '/m/merchant/subscription' },
        { key: 'tickets', title: '我的工单', icon: 'service-o', to: '/m/merchant/tickets' },
        ...(!expiredReadOnly ? [{ key: 'account-settings', title: '账户与设置', icon: 'setting-o', to: '/m/merchant/settings' }] : []),
        { key: 'subscription', title: '订阅状态', icon: 'gem-o', to: '/m/merchant/subscription' }
      ]
    }
  ]
}

export const shouldShowMerchantOrderAlertPanel = (path) => path === '/m/merchant/home'
