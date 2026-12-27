export const buildMerchantQuickOnboardingView = (payload, { soundEnabled = false } = {}) => {
  const summary = payload?.summary || payload || {}
  const serverItems = Array.isArray(summary.items) ? summary.items : []
  const items = [
    ...serverItems.map((item) => ({ ...item, required: Boolean(item.required), completed: Boolean(item.completed) })),
    {
      key: 'order_alert_sound',
      title: '订单提醒声音',
      required: false,
      completed: Boolean(soundEnabled),
      status_text: soundEnabled ? '本机已开启' : '本机未开启',
      reason: soundEnabled
        ? '这台设备会在新待处理订单出现时响铃；换设备需要重新开启。'
        : '可选：开启后这台设备会在新待处理订单出现时响铃，默认关闭。',
      action_label: soundEnabled ? '已开启' : '开启提示音',
      pc_path: '',
      mobile_path: ''
    }
  ]
  const requiredItems = items.filter((item) => item.required)
  const optionalItems = items.filter((item) => !item.required)
  const requiredCompleted = requiredItems.filter((item) => item.completed).length
  const optionalCompleted = optionalItems.filter((item) => item.completed).length
  const total = items.length
  const completed = items.filter((item) => item.completed).length
  return {
    items,
    requiredItems,
    optionalItems,
    requiredTotal: requiredItems.length,
    requiredCompleted,
    optionalTotal: optionalItems.length,
    optionalCompleted,
    total,
    completed,
    percent: total ? Math.round((completed / total) * 100) : 0,
    requiredPercent: requiredItems.length ? Math.round((requiredCompleted / requiredItems.length) * 100) : 0,
    readyToOpen: requiredItems.length > 0 && requiredCompleted === requiredItems.length
  }
}

const WIZARD_ORDER = ['store_info', 'products', 'tables', 'payment']

export const buildMerchantOnboardingWizard = (view) => {
  const byKey = new Map((view?.requiredItems || []).map((item) => [item.key, item]))
  const steps = WIZARD_ORDER.map((key, index) => {
    const item = byKey.get(key) || { key, title: key, completed: false, status_text: '未开始' }
    return { ...item, step: index + 1 }
  })
  const currentIndex = steps.findIndex((step) => !step.completed)
  const withState = steps.map((step, index) => ({
    ...step,
    state: step.completed ? 'done' : index === currentIndex ? 'current' : 'upcoming'
  }))
  return {
    steps: withState,
    currentStep: currentIndex >= 0 ? withState[currentIndex] : null,
    activeIndex: currentIndex >= 0 ? currentIndex : withState.length,
    readyToOpen: Boolean(view?.readyToOpen)
  }
}

export const merchantQuickOnboardingActionPath = (item, platform = 'pc') => {
  if (!item) return ''
  if (platform === 'mobile') {
    if (item.key === 'products' && item.store_id) return `/m/merchant/products?storeId=${item.store_id}`
    return item.mobile_path || ''
  }
  if (item.key === 'products' && item.store_id) return `/merchant/stores/${item.store_id}/products`
  return item.pc_path || ''
}

export const merchantQuickOnboardingActionLabel = (item, { canWrite = true } = {}) => {
  if (!item) return '查看'
  if (item.key === 'order_alert_sound') return item.completed ? '已开启' : '开启提示音'
  if (!canWrite) {
    return {
      store_info: '查看门店',
      products: '查看商品',
      tables: '查看桌台',
      payment: '查看收款配置',
      coupons: '查看活动'
    }[item.key] || '查看配置'
  }
  return item.action_label || (item.completed ? '查看配置' : '去配置')
}

// 首页零配置引导：商品或桌台任一未完成才显示；响应无效时返回 null 不误报。
export const merchantHomeOnboardingGuide = (payload) => {
  const summary = payload?.summary || payload || {}
  const items = Array.isArray(summary.items) ? summary.items : null
  if (!items) return null
  const byKey = new Map(items.map((item) => [item.key, item]))
  const missing = ['products', 'tables'].filter((key) => byKey.has(key) && !byKey.get(key).completed)
  if (!missing.length) return null
  const labels = { products: '商品', tables: '桌台' }
  return {
    missing,
    text: `还差${missing.map((key) => labels[key]).join('和')}配置，配好后顾客就能扫码点单。`,
    path: '/m/merchant/quick-onboarding'
  }
}
