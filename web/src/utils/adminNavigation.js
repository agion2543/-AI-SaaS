// 1-2A platform-admin navigation registry: the single frontend source for
// "path -> required permission". AdminLayout menu generation and the router
// guard both derive from this file, so a menu item can never again be
// visible to a role the guard would bounce (the operations store-ops /
// platform-matrix / platform-report drift). This is a UX consistency layer
// only; backend adminaccess permissions stay independent and default-deny.
//
// Entry permission semantics (unchanged from the previous guard):
// - permissions: []            -> any authenticated admin (limited-access)
// - permissions: ['a', 'b']    -> super admin, or any listed permission
// - superOnly: true            -> super admin only, no permission grants it
// Unknown or missing permissions never match: default deny.

const entry = (id, path, title, section, permission, extra = {}) => ({
  id,
  path,
  title,
  section,
  ...(permission === 'super' ? { superOnly: true } : { permissions: permission }),
  kind: 'page',
  ...extra
})

export const adminNavEntries = [
  entry('adminRoot', '/admin', '平台后台', '', ['read_only'], { kind: 'redirect', redirectTo: '/admin/dashboard' }),
  entry('dashboard', '/admin/dashboard', '运营总览', '平台总览', ['read_only']),
  entry('todos', '/admin/todos', '待办中心', '平台总览', ['operations']),
  entry('merchants', '/admin/merchants', '商家运营', '商家管理', ['read_only', 'operations'], { matchPrefix: true }),
  entry('merchantDetail', '/admin/merchants/:id', '商家详情', '商家管理', ['read_only', 'operations'], { kind: 'detail' }),
  entry('storeOps', '/admin/store-ops', '门店运营总览', '商家管理', 'super'),
  entry('platformMatrix', '/admin/platform-matrix', '平台矩阵与内容排期', '商家管理', 'super'),
  entry('platformReport', '/admin/platform-report', '平台运营日报/月报', '商家管理', 'super'),
  entry('groupBuyLinks', '/admin/group-buy-links', '团购入口审核', '商家管理', ['read_only', 'operations'], { matchPrefix: true }),
  entry('users', '/admin/users', '顾客运营', '商家管理', ['read_only', 'operations'], { matchPrefix: true }),
  entry('packages', '/admin/packages', '平台套餐', '财务', ['finance'], { matchPrefix: true }),
  entry('subscriptions', '/admin/subscriptions', '订阅营收', '财务', ['finance'], { kind: 'redirect', redirectTo: '/admin/subscriptions/pending', matchPrefix: true }),
  entry('subscriptionsPending', '/admin/subscriptions/pending', '待确认收款', '财务', ['finance']),
  entry('subscriptionsIncome', '/admin/subscriptions/income', '收入记录', '财务', ['finance']),
  entry('subscriptionsExpiring', '/admin/subscriptions/expiring', '到期与续费', '财务', ['finance']),
  entry('orders', '/admin/orders', '订单与支付', '财务', ['finance'], { matchPrefix: true }),
  entry('ordersAnomalies', '/admin/orders/anomalies', '异常中心', '财务', ['finance']),
  entry('refundReconciliations', '/admin/refund-reconciliations', '退款异常核对', '财务', ['finance'], { matchPrefix: true }),
  entry('refundReviews', '/admin/refund-reviews', '退款复核', '财务', 'super'),
  entry('cards', '/admin/cards', '卡密工具', '财务', ['finance'], { matchPrefix: true }),
  entry('platformCosts', '/admin/platform-costs', '成本与经营', '成本与经营', 'super', { kind: 'redirect', redirectTo: '/admin/platform-costs/expenses', matchPrefix: true }),
  entry('platformCostExpenses', '/admin/platform-costs/expenses', '平台支出', '成本与经营', 'super'),
  entry('platformCostAiUsage', '/admin/platform-costs/ai-usage', 'AI 用量与账单', '成本与经营', 'super'),
  entry('platformCostAiBudget', '/admin/platform-costs/ai-budget', 'AI 预算与风控', '成本与经营', 'super'),
  entry('platformCostTimeLogs', '/admin/platform-costs/time-logs', '时间成本', '成本与经营', 'super'),
  entry('platformCostIncome', '/admin/platform-costs/income', '收入台账', '成本与经营', 'super'),
  entry('platformCostMrr', '/admin/platform-costs/mrr', 'MRR 与保本', '成本与经营', 'super'),
  entry('merchantReviews', '/admin/merchant-reviews', '历史待处理商家', '审核与服务', 'super'),
  entry('supportTickets', '/admin/support-tickets', '服务工单', '审核与服务', 'super'),
  entry('auditLogs', '/admin/audit-logs', '操作审计', '系统管理', ['system_admin'], { matchPrefix: true }),
  entry('system', '/admin/system', '系统配置', '系统管理', ['system_admin'], { kind: 'redirect', redirectTo: '/admin/system/config', matchPrefix: true }),
  entry('systemConfig', '/admin/system/config', '系统配置', '系统管理', ['system_admin']),
  entry('systemPatrol', '/admin/system/patrol', '巡检与备份', '系统管理', ['system_admin']),
  entry('systemAi', '/admin/system/ai', 'AI 模块', '系统管理', ['system_admin']),
  entry('systemHealth', '/admin/system/health', '系统健康', '系统管理', ['system_admin']),
  entry('announcements', '/admin/announcements', '平台公告', '系统管理', 'super'),
  entry('maintenancePlans', '/admin/maintenance-plans', '维护计划', '系统管理', 'super'),
  entry('access', '/admin/access', '账号与权限', '系统管理', 'super'),
  entry('limitedAccess', '/admin/limited-access', '权限受限', '', [])
]

const entryById = new Map(adminNavEntries.map(item => [item.id, item]))

const normalizePath = (value = '/') => {
  const pathname = String(value || '/').split(/[?#]/, 1)[0]
  const withLeadingSlash = pathname.startsWith('/') ? pathname : `/${pathname}`
  return withLeadingSlash.replace(/\/+$/, '') || '/'
}

const entryPattern = item => new RegExp(
  `^${item.path.replace(/[.*+?^${}()|[\]\\]/g, '\\$&').replace(/:[^/]+/g, '[^/]+')}$`
)

// Exact and detail-pattern entries win over prefix entries, so e.g.
// /admin/orders/anomalies resolves to its own entry, not orders.
export const adminNavEntryForPath = (path) => {
  const pathname = normalizePath(path)
  const exact = adminNavEntries.find(item => entryPattern(item).test(pathname))
  if (exact) return exact
  return adminNavEntries.find(item => item.matchPrefix && pathname.startsWith(`${item.path}/`)) || null
}

const permissionSet = permissions => new Set(
  Array.isArray(permissions) || permissions instanceof Set ? permissions : []
)

// Menu section conditions keep the historical has() semantics: the super
// admin counts as holding every permission (so the read-only-only section,
// which requires read_only without operations, stays hidden for super).
const hasPermission = (context, code) => context.isSuperAdmin || context.permissions.has(code)

export const adminEntryAllowed = (item, { isSuperAdmin = false, permissions = [] } = {}) => {
  if (!item) return false
  if (item.superOnly) return Boolean(isSuperAdmin)
  if (!item.permissions.length) return true
  if (isSuperAdmin) return true
  const held = permissionSet(permissions)
  return item.permissions.some(code => held.has(code))
}

export const adminPathAllowed = (path, context = {}) => adminEntryAllowed(adminNavEntryForPath(path), context)

// Landing page after login or a guard bounce, in historical priority order.
const landingEntryIds = ['dashboard', 'todos', 'packages', 'auditLogs', 'limitedAccess']
export const adminFirstAllowedPath = (context = {}) => {
  for (const id of landingEntryIds) {
    const item = entryById.get(id)
    if (adminEntryAllowed(item, context)) return item.path
  }
  return '/admin/limited-access'
}

// Menu structure: section order, grouping, titles and descriptions are the
// pre-1-2A layout verbatim (no regrouping this batch). Item visibility is
// section condition AND the registry entry permission, which is what hides
// the three super-only pages from operations while keeping them for super.
const menuItem = (id, description, extra = {}) => ({ id, description, ...extra })

export const adminMenuSections = [
  {
    title: '只读查询',
    visibleWhen: context => hasPermission(context, 'read_only') && !hasPermission(context, 'operations'),
    items: [
      menuItem('dashboard', '经营概览与平台指标'),
      menuItem('merchants', '查看商家与门店运营资料', { title: '商家资料' }),
      menuItem('groupBuyLinks', '查看团购入口与审核记录', { title: '团购入口' }),
      menuItem('users', '查看顾客资料与消费沉淀', { title: '顾客数据' })
    ]
  },
  {
    title: '平台总览',
    visibleWhen: context => hasPermission(context, 'operations'),
    items: [
      menuItem('dashboard', '经营概览与平台指标'),
      menuItem('todos', '风险、退款、结算、复查入口')
    ]
  },
  {
    title: '商家管理',
    visibleWhen: context => hasPermission(context, 'operations'),
    items: [
      menuItem('merchants', '商家、门店与线索管理'),
      menuItem('storeOps', '每店健康、订单、顾客、活动与 AI 用量'),
      menuItem('platformMatrix', '手工录入各平台数据、内容排期与预警'),
      menuItem('platformReport', '注册、订阅、活跃、钩子、AI 成本与异常'),
      menuItem('groupBuyLinks', '审核入口、暂停与恢复'),
      menuItem('users', '维护顾客状态与资料')
    ]
  },
  {
    title: '财务',
    visibleWhen: context => hasPermission(context, 'finance'),
    items: [
      menuItem('packages', '商家月付与年付方案'),
      menuItem('subscriptions', '待确认、收入与到期续费', {
        children: [
          menuItem('subscriptionsPending', '订阅到账确认与人工核验'),
          menuItem('subscriptionsIncome', '已确认订阅收入与订单明细'),
          menuItem('subscriptionsExpiring', '7 天内到期商家与续费跟进')
        ]
      }),
      menuItem('orders', '订阅收入、顾客交易与退款', {
        children: [
          menuItem('orders', '订阅收款、订单、支付与退款记录'),
          menuItem('ordersAnomalies', '高风险与待核对订单处理')
        ]
      }),
      menuItem('refundReconciliations', '逾期预留、凭证与核验'),
      menuItem('refundReviews', '超阈值退款通过 / 拒绝与阈值'),
      menuItem('cards', '生成和查看兑换卡密')
    ]
  },
  {
    title: '成本与经营',
    submenu: true,
    icon: 'DataBoard',
    description: '平台支出、AI 用量与经营指标',
    visibleWhen: context => context.isSuperAdmin,
    items: [
      menuItem('platformCostExpenses', '费用录入、费用表、冲正与月度汇总'),
      menuItem('platformCostAiUsage', '用量统计、模型价格与供应商账单'),
      menuItem('platformCostAiBudget', '商家预算、预算预警与紧急关闭'),
      menuItem('platformCostTimeLogs', '时间投入记录与成本核算'),
      menuItem('platformCostIncome', '平台真实收入记录与状态流转'),
      menuItem('platformCostMrr', '月经常性收入与保本测算')
    ]
  },
  {
    title: '审核与服务',
    submenu: true,
    icon: 'ChatDotRound',
    description: '历史待处理、风险处置与商家服务工单',
    visibleWhen: context => context.isSuperAdmin,
    items: [
      menuItem('merchantReviews', '历史 pending / 风险处置'),
      menuItem('supportTickets', '商家服务请求处理与回复')
    ]
  },
  {
    title: '系统管理',
    visibleWhen: context => hasPermission(context, 'system_admin'),
    items: [
      menuItem('auditLogs', '审核、退款与配置变更留痕'),
      menuItem('system', '站点、策略、巡检与 AI 模块', {
        children: [
          menuItem('systemConfig', '站点名称、收款策略与公告设置'),
          menuItem('systemPatrol', '健康摘要、巡检、备份与上线检查'),
          menuItem('systemAi', '已接入试用，用量成本在成本中心'),
          menuItem('systemHealth', '数据质量与运行状态只读检查')
        ]
      }),
      menuItem('announcements', '发布系统更新、促销与价格变动'),
      menuItem('maintenancePlans', '排期维护窗口与在途订单安全'),
      menuItem('access', '管理员账号、角色与权限组')
    ]
  }
]

const resolveMenuItem = (item, context) => {
  const navEntry = entryById.get(item.id)
  if (!navEntry || !adminEntryAllowed(navEntry, context)) return null
  const resolved = {
    path: navEntry.path,
    title: item.title || navEntry.title,
    description: item.description
  }
  if (item.children) {
    resolved.children = item.children.map(child => resolveMenuItem(child, context)).filter(Boolean)
  }
  return resolved
}

export const adminVisibleSections = ({ isSuperAdmin = false, permissions = [] } = {}) => {
  const context = { isSuperAdmin: Boolean(isSuperAdmin), permissions: permissionSet(permissions) }
  return adminMenuSections
    .filter(section => section.visibleWhen(context))
    .map(section => ({
      title: section.title,
      ...(section.submenu ? { submenu: true, icon: section.icon, description: section.description } : {}),
      items: section.items.map(item => resolveMenuItem(item, context)).filter(Boolean)
    }))
    .filter(section => section.items.length)
}
