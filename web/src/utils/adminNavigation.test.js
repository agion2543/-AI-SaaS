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
    if (child === '/admin') continue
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
