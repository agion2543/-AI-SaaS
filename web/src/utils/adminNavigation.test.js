import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  adminFirstAllowedPath,
  adminMenuSections,
  adminNavEntries,
  adminNavEntryForPath,
  adminPathAllowed,
  adminVisibleSections
} from './adminNavigation.js'

const roles = {
  super_admin: { isSuperAdmin: true, permissions: ['read_only', 'operations', 'finance', 'system_admin'] },
  operations: { isSuperAdmin: false, permissions: ['operations'] },
  operations_read: { isSuperAdmin: false, permissions: ['operations', 'read_only'] },
  read_only: { isSuperAdmin: false, permissions: ['read_only'] },
  finance: { isSuperAdmin: false, permissions: ['finance'] },
  system_admin: { isSuperAdmin: false, permissions: ['system_admin'] },
  contact_only: { isSuperAdmin: false, permissions: ['customer_contact_view', 'customer_order_export'] },
  unknown: { isSuperAdmin: false, permissions: ['bogus_permission'] },
  missing: { isSuperAdmin: false, permissions: [] },
  undefined_permissions: { isSuperAdmin: false }
}

const menuLeafPaths = (context) => {
  const paths = []
  const walk = items => items.forEach(item => {
    paths.push(item.path)
    if (item.children) walk(item.children)
  })
  adminVisibleSections(context).forEach(section => walk(section.items))
  return paths
}

const sectionTitles = context => adminVisibleSections(context).map(section => section.title)

test('1-2A every visible menu entry is reachable through the guard for every role', () => {
  for (const [role, context] of Object.entries(roles)) {
    for (const path of menuLeafPaths(context)) {
      assert.equal(adminPathAllowed(path, context), true, `${role} sees ${path} but guard denies it`)
    }
  }
})

test('1-2A three super-only pages are hidden from operations and denied by URL', () => {
  const driftPaths = ['/admin/store-ops', '/admin/platform-matrix', '/admin/platform-report']
  for (const path of driftPaths) {
    assert.equal(menuLeafPaths(roles.super_admin).includes(path), true, `super menu missing ${path}`)
    assert.equal(adminPathAllowed(path, roles.super_admin), true)
    for (const role of ['operations', 'operations_read', 'read_only', 'finance', 'system_admin', 'unknown', 'missing']) {
      assert.equal(menuLeafPaths(roles[role]).includes(path), false, `${role} menu must hide ${path}`)
      assert.equal(adminPathAllowed(path, roles[role]), false, `${role} guard must deny ${path}`)
    }
  }
})

test('1-2B role menus use the six business domains with unchanged access', () => {
  assert.deepEqual(sectionTitles(roles.super_admin),
    ['平台总览', '商家与门店', '交易与财务', '内容与服务', '成本与经营', '系统与安全'])
  assert.deepEqual(sectionTitles(roles.operations), ['平台总览', '商家与门店'])
  assert.deepEqual(menuLeafPaths(roles.operations),
    ['/admin/todos', '/admin/merchants', '/admin/group-buy-links', '/admin/users'])
  assert.deepEqual(menuLeafPaths(roles.operations_read),
    ['/admin/dashboard', '/admin/todos', '/admin/merchants', '/admin/group-buy-links', '/admin/users'])
  assert.deepEqual(sectionTitles(roles.read_only), ['平台总览', '商家与门店'])
  const readOnlyItems = adminVisibleSections(roles.read_only).flatMap(section => section.items)
  assert.deepEqual(readOnlyItems.map(item => item.title), ['运营总览', '商家运营', '团购入口审核', '顾客运营'])
  assert.deepEqual(sectionTitles(roles.finance), ['交易与财务'])
  assert.equal(menuLeafPaths(roles.finance).includes('/admin/refund-reviews'), false)
  assert.equal(menuLeafPaths(roles.finance).includes('/admin/subscriptions/pending'), true)
  assert.deepEqual(sectionTitles(roles.system_admin), ['系统与安全'])
  assert.deepEqual(menuLeafPaths(roles.system_admin),
    ['/admin/audit-logs', '/admin/system', '/admin/system/config', '/admin/system/patrol', '/admin/system/ai', '/admin/system/health'])
  for (const role of ['contact_only', 'unknown', 'missing', 'undefined_permissions']) {
    assert.deepEqual(adminVisibleSections(roles[role]), [], `${role} must see no menu`)
  }
})

test('1-2A guard matrix: detail, prefix, unknown paths and default deny', () => {
  assert.equal(adminPathAllowed('/admin/merchants/123', roles.read_only), true)
  assert.equal(adminPathAllowed('/admin/merchants/123', roles.operations), true)
  assert.equal(adminPathAllowed('/admin/merchants/123', roles.finance), false)
  assert.equal(adminPathAllowed('/admin/orders/anything', roles.finance), true)
  assert.equal(adminPathAllowed('/admin/dashboard/extra', roles.read_only), false)
  assert.equal(adminPathAllowed('/admin/todos', roles.read_only), false)
  assert.equal(adminPathAllowed('/admin/access', roles.system_admin), false)
  assert.equal(adminPathAllowed('/admin/support-tickets', roles.operations), false)
  assert.equal(adminPathAllowed('/admin/merchant-reviews', roles.operations), false)
  for (const context of Object.values(roles)) {
    assert.equal(adminPathAllowed('/admin/no-such-page', context), false)
    assert.equal(adminPathAllowed('/admin/limited-access', context), true)
  }
  assert.equal(adminNavEntryForPath('/admin/no-such-page'), null)
})

test('1-2A first allowed landing path per role is unchanged', () => {
  assert.equal(adminFirstAllowedPath(roles.super_admin), '/admin/dashboard')
  assert.equal(adminFirstAllowedPath(roles.read_only), '/admin/dashboard')
  assert.equal(adminFirstAllowedPath(roles.operations), '/admin/todos')
  assert.equal(adminFirstAllowedPath(roles.finance), '/admin/packages')
  assert.equal(adminFirstAllowedPath(roles.system_admin), '/admin/audit-logs')
  assert.equal(adminFirstAllowedPath(roles.unknown), '/admin/limited-access')
  assert.equal(adminFirstAllowedPath(roles.missing), '/admin/limited-access')
})

test('1-2A registry covers every admin child route and is the single frontend source', () => {
  const router = readFileSync(new URL('../router/index.js', import.meta.url), 'utf8')
  const layout = readFileSync(new URL('../layout/AdminLayout.vue', import.meta.url), 'utf8')
  const adminBlock = router.slice(router.indexOf("path: '/admin'"), router.indexOf("path: '/merchant'"))
  const childPaths = [...adminBlock.matchAll(/\{ path: '([^']*)'/g)].map(match => match[1])
  assert.ok(childPaths.length >= 38)
  for (const child of childPaths) {
    // Absolute paths are redirect targets (e.g. subscriptions -> pending), not child routes.
    if (child.startsWith('/')) continue
    const full = child === '' ? '/admin' : `/admin/${child}`
    assert.ok(adminNavEntryForPath(full), `registry missing route ${full}`)
  }
  assert.match(layout, /adminVisibleSections/)
  assert.match(router, /adminPathAllowed/)
  assert.match(router, /adminFirstAllowedPath/)
  assert.doesNotMatch(router, /hasAny\(|firstAllowedPath =/)
  assert.doesNotMatch(layout, /has\('operations'\)|has\('finance'\)/)
  const ids = adminNavEntries.map(item => item.id)
  assert.equal(new Set(ids).size, ids.length)
})

test('1-2B six-domain placement and unified names, no access change', () => {
  const superSections = adminVisibleSections(roles.super_admin)
  const byTitle = Object.fromEntries(superSections.map(section => [section.title, section.items.map(item => item.title)]))
  assert.deepEqual(byTitle['平台总览'], ['运营总览', '待办中心'])
  assert.deepEqual(byTitle['商家与门店'], ['商家运营', '门店运营总览', '团购入口审核', '顾客运营', '历史待处理商家'])
  assert.deepEqual(byTitle['内容与服务'], ['平台矩阵与内容排期', '平台运营日报/月报', '平台公告', '服务工单'])
  assert.ok(byTitle['交易与财务'].includes('退款复核'))
  assert.ok(byTitle['成本与经营'].includes('MRR 与保本分析'))
  assert.deepEqual(byTitle['系统与安全'].slice(-2), ['维护计划', '账号与权限'])
  // Same entry, same name for every role (no read-only alternate labels).
  for (const role of ['super_admin', 'operations', 'read_only']) {
    const titles = adminVisibleSections(roles[role]).flatMap(section => section.items).map(item => item.title)
    assert.ok(titles.includes('商家运营'), `${role} must see unified 商家运营`)
    assert.equal(titles.includes('商家资料'), false)
  }
  // Regrouping must not widen access: super-only pages stay hidden/denied.
  for (const path of ['/admin/announcements', '/admin/support-tickets', '/admin/merchant-reviews', '/admin/access']) {
    assert.equal(menuLeafPaths(roles.operations).includes(path), false)
    assert.equal(adminPathAllowed(path, roles.operations), false)
  }
})

test('1-2B six-domain menu leaf IDs are complete, unique and correctly placed', () => {
  // Navigable leaf entries only: a parent with children renders as a submenu
  // title (subscriptions / orders / system), its children are the leaves.
  const expectedBySection = {
    '平台总览': ['dashboard', 'todos'],
    '商家与门店': ['merchants', 'storeOps', 'groupBuyLinks', 'users', 'merchantReviews'],
    '交易与财务': ['packages', 'subscriptionsPending', 'subscriptionsIncome', 'subscriptionsExpiring',
      'orders', 'ordersAnomalies', 'refundReconciliations', 'refundReviews', 'cards'],
    '内容与服务': ['platformMatrix', 'platformReport', 'announcements', 'supportTickets'],
    '成本与经营': ['platformCostExpenses', 'platformCostAiUsage', 'platformCostAiBudget',
      'platformCostTimeLogs', 'platformCostIncome', 'platformCostMrr'],
    '系统与安全': ['auditLogs', 'systemConfig', 'systemPatrol', 'systemAi', 'systemHealth',
      'maintenancePlans', 'access']
  }
  const leafIdsBySection = {}
  for (const section of adminMenuSections) {
    const leafIds = []
    const walk = items => items.forEach(item => {
      if (item.children) walk(item.children)
      else leafIds.push(item.id)
    })
    walk(section.items)
    leafIdsBySection[section.title] = leafIds
  }
  assert.deepEqual(leafIdsBySection, expectedBySection)
  const allLeafIds = Object.values(leafIdsBySection).flat()
  assert.equal(allLeafIds.length, 33)
  assert.equal(new Set(allLeafIds).size, allLeafIds.length, 'each nav ID must appear exactly once')
  // Every leaf ID exists in the registry and its registry section matches
  // the menu domain it is placed in (no omission, no misplacement).
  const registryById = new Map(adminNavEntries.map(item => [item.id, item]))
  for (const [sectionTitle, ids] of Object.entries(expectedBySection)) {
    for (const id of ids) {
      assert.ok(registryById.has(id), `menu leaf ${id} missing from registry`)
      assert.equal(registryById.get(id).section, sectionTitle, `${id} placed outside its registry section`)
    }
  }
  // Non-menu registry entries stay out of the menu: root redirect, detail
  // page, redirect parents and the limited-access page.
  for (const id of ['adminRoot', 'merchantDetail', 'subscriptions', 'platformCosts', 'system', 'limitedAccess']) {
    assert.equal(allLeafIds.includes(id), false, `${id} must not be a menu leaf`)
  }
})

// 1-2G-A subset A: navigation location, sidebar description removal,
// subscription deep-link query preservation. Registry/permissions unchanged.
const readSrc = rel => readFileSync(new URL(rel, import.meta.url), 'utf8')

// Reference derivation over the visible menu, mirroring AdminLayout's
// longest-leaf-prefix rule; layout source assertions below pin the rule.
const locateInMenu = (sections, routePath) => {
  let best = null
  const consider = (path, openeds) => {
    if (routePath !== path && !routePath.startsWith(`${path}/`)) return
    if (!best || path.length > best.activePath.length) best = { activePath: path, openeds }
  }
  for (const section of sections) {
    const sectionOpeneds = section.submenu ? [`admin-submenu-${section.title}`] : []
    for (const item of section.items) {
      if (item.children) {
        for (const child of item.children) consider(child.path, [...sectionOpeneds, `admin-item-submenu-${item.path}`])
      } else consider(item.path, sectionOpeneds)
    }
  }
  return best || { activePath: '', openeds: [] }
}

test('1-2G-A current domain auto-expands and detail pages highlight the parent leaf', () => {
  const sections = adminVisibleSections(roles.super_admin)
  // Detail page highlights its parent leaf, no submenu to open.
  assert.deepEqual(locateInMenu(sections, '/admin/merchants/123'),
    { activePath: '/admin/merchants', openeds: [] })
  // Longest leaf wins: anomalies is its own leaf inside the orders parent.
  assert.deepEqual(locateInMenu(sections, '/admin/orders/anomalies'),
    { activePath: '/admin/orders/anomalies', openeds: ['admin-item-submenu-/admin/orders'] })
  // Parent/child same name+path: exactly the child leaf is active.
  assert.deepEqual(locateInMenu(sections, '/admin/orders'),
    { activePath: '/admin/orders', openeds: ['admin-item-submenu-/admin/orders'] })
  assert.deepEqual(locateInMenu(sections, '/admin/subscriptions/pending'),
    { activePath: '/admin/subscriptions/pending', openeds: ['admin-item-submenu-/admin/subscriptions'] })
  assert.deepEqual(locateInMenu(sections, '/admin/system/config'),
    { activePath: '/admin/system/config', openeds: ['admin-item-submenu-/admin/system'] })
  // Submenu domains open on deep link / refresh.
  assert.deepEqual(locateInMenu(sections, '/admin/announcements'),
    { activePath: '/admin/announcements', openeds: ['admin-submenu-内容与服务'] })
  assert.deepEqual(locateInMenu(sections, '/admin/platform-costs/ai-usage'),
    { activePath: '/admin/platform-costs/ai-usage', openeds: ['admin-submenu-成本与经营'] })
  assert.deepEqual(locateInMenu(sections, '/admin/dashboard'),
    { activePath: '/admin/dashboard', openeds: [] })
  assert.deepEqual(locateInMenu(sections, '/admin/limited-access'),
    { activePath: '', openeds: [] })
  // Role-limited menus locate only within what the role can see.
  const finance = adminVisibleSections(roles.finance)
  assert.deepEqual(locateInMenu(finance, '/admin/subscriptions/income'),
    { activePath: '/admin/subscriptions/income', openeds: ['admin-item-submenu-/admin/subscriptions'] })
  assert.deepEqual(locateInMenu(finance, '/admin/merchants/123'), { activePath: '', openeds: [] })
})

test('1-2G-A AdminLayout wires active/openeds, reopen on expand, no sidebar description, no double highlight', () => {
  const layout = readSrc('../layout/AdminLayout.vue')
  assert.match(layout, /:default-active="activePath"/)
  assert.match(layout, /:default-openeds="openeds"/)
  assert.doesNotMatch(layout, /:default-active="\$route\.path"/)
  // Longest-prefix leaf matching; parents are containers only.
  assert.match(layout, /route\.path\.startsWith\(`\$\{path\}\/`\)/)
  assert.match(layout, /path\.length > best\.activePath\.length/)
  assert.match(layout, /admin-submenu-\$\{section\.title\}/)
  assert.match(layout, /admin-item-submenu-\$\{item\.path\}/)
  // In-app navigation and collapse->expand reopen the current domain.
  assert.match(layout, /watch\(\[activePath, collapsed, isNarrow\], openCurrentDomain\)/)
  assert.match(layout, /menuRef\.value\?\.open\?\.\(index\)/)
  // Sidebar no longer renders descriptions (registry data stays untouched).
  assert.doesNotMatch(layout, /\{\{ (section|item|child)\.description \}\}/)
  // Parent title is a lighter marker than the active leaf; only the
  // collapsed rail (leaf hidden) gives the parent the full highlight.
  assert.match(layout, /\.el-sub-menu\.is-active>\.el-sub-menu__title\)\{color:#fff!important;background:rgba\(37,99,235,\.28\)\}/)
  assert.match(layout, /\.layout-shell--collapsed \.menu :deep\(\.el-sub-menu\.is-active>\.el-sub-menu__title\)\{background:var\(--brand\)\}/)
  assert.match(layout, /\.el-menu-item\.is-active\)\{color:#fff!important;background:var\(--brand\)\}/)
})

test('1-2G-A every menu leaf page carries a header subtitle after sidebar description removal', () => {
  // 30 leaves use PageHeader description; the 3 without PageHeader keep
  // their own header intro carrying the same information.
  const pageHeaderPages = [
    '../views/dashboard/DashboardView.vue', '../views/system/FollowUpTodosView.vue',
    '../views/merchants/MerchantsView.vue', '../views/platform/StoreOpsOverviewView.vue',
    '../views/platform/GroupBuyLinksView.vue', '../views/platform/MerchantReviewView.vue',
    '../views/packages/PackagesView.vue',
    '../views/orders/subscription-revenue/SubscriptionPendingView.vue',
    '../views/orders/subscription-revenue/SubscriptionIncomeView.vue',
    '../views/orders/subscription-revenue/SubscriptionExpiringView.vue',
    '../views/orders/OrdersView.vue', '../views/orders/OrdersAnomaliesView.vue',
    '../views/cards/CardsView.vue', '../views/platform/PlatformMatrixView.vue',
    '../views/platform/PlatformReportView.vue', '../views/system/AnnouncementsView.vue',
    '../views/platform/SupportTicketsView.vue',
    '../views/system/platform-cost/PlatformCostExpensesView.vue',
    '../views/system/platform-cost/PlatformCostAiUsageView.vue',
    '../views/system/platform-cost/PlatformCostAiBudgetView.vue',
    '../views/system/platform-cost/PlatformCostTimeLogsView.vue',
    '../views/system/platform-cost/PlatformCostIncomeView.vue',
    '../views/system/platform-cost/PlatformCostMrrView.vue',
    '../views/system/AuditLogsView.vue',
    '../views/system/system-config/SystemConfigView.vue',
    '../views/system/system-config/SystemPatrolView.vue',
    '../views/system/system-config/SystemAiView.vue',
    '../views/system/SystemHealthView.vue', '../views/system/MaintenancePlansView.vue',
    '../views/system/AdminAccessView.vue', '../views/merchants/MerchantDetailView.vue'
  ]
  for (const rel of pageHeaderPages) {
    assert.match(readSrc(rel), /<PageHeader[^>]*:?description=/, `${rel} missing PageHeader subtitle`)
  }
  assert.match(readSrc('../views/users/UsersView.vue'), /class="muted">沉淀扫码点单顾客/)
  assert.match(readSrc('../views/platform/RefundReconciliationView.vue'), /class="intro">处理中超过 15 分钟/)
  assert.match(readSrc('../views/platform/RefundReviewView.vue'), /class="intro">超过复核阈值的退款/)
})

test('1-2G-A subscription redirect preserves query and target page initialises filters from it', () => {
  const router = readSrc('../router/index.js')
  assert.match(router, /\{ path: 'subscriptions', redirect: to => \(\{ path: '\/admin\/subscriptions\/pending', query: to\.query \}\) \}/)
  assert.doesNotMatch(router, /\{ path: 'subscriptions', redirect: '\/admin\/subscriptions\/pending' \}/)
  const pending = readSrc('../views/orders/subscription-revenue/SubscriptionPendingView.vue')
  assert.match(pending, /route\.query\.keyword/)
  assert.match(pending, /route\.query\.status/)
  assert.match(pending, /\['pending', 'expired_unpaid', 'paid', 'manually_verified', 'failed'\]\.includes\(queryStatus\)/)
  // Filters initialise before the first load.
  assert.ok(pending.indexOf('route.query.keyword') < pending.lastIndexOf('load()'))
})
