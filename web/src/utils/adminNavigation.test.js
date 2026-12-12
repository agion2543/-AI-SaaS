import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  adminFirstAllowedPath,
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

test('1-2A role menus keep the pre-existing sections and items', () => {
  assert.deepEqual(sectionTitles(roles.super_admin),
    ['平台总览', '商家管理', '财务', '成本与经营', '审核与服务', '系统管理'])
  assert.deepEqual(sectionTitles(roles.operations), ['平台总览', '商家管理'])
  assert.deepEqual(menuLeafPaths(roles.operations),
    ['/admin/todos', '/admin/merchants', '/admin/group-buy-links', '/admin/users'])
  assert.deepEqual(menuLeafPaths(roles.operations_read),
    ['/admin/dashboard', '/admin/todos', '/admin/merchants', '/admin/group-buy-links', '/admin/users'])
  assert.deepEqual(sectionTitles(roles.read_only), ['只读查询'])
  const readOnlyItems = adminVisibleSections(roles.read_only)[0].items
  assert.deepEqual(readOnlyItems.map(item => item.title), ['运营总览', '商家资料', '团购入口', '顾客数据'])
  assert.deepEqual(sectionTitles(roles.finance), ['财务'])
  assert.equal(menuLeafPaths(roles.finance).includes('/admin/refund-reviews'), false)
  assert.equal(menuLeafPaths(roles.finance).includes('/admin/subscriptions/pending'), true)
  assert.deepEqual(sectionTitles(roles.system_admin), ['系统管理'])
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
