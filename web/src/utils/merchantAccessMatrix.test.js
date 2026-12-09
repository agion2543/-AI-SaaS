import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { merchantAccessState, merchantRoleFromToken } from './merchantSubscriptionState.js'
import { merchantPcNavEntries, merchantPcNavEntryForPath } from './navigation.js'

const now = Date.parse('2030-01-01T00:00:00.000Z')
const merchants = {
  free: { status: 'active', subscription_status: 'free' },
  active: { status: 'active', subscription_status: 'active', subscription_expire_at: '2030-02-01T00:00:00.000Z' },
  expired: { status: 'active', subscription_status: 'active', subscription_expire_at: '2029-12-01T00:00:00.000Z' },
  paused: { status: 'active', subscription_status: 'paused', subscription_expire_at: '2030-02-01T00:00:00.000Z' },
  unavailable: { status: 'active', subscription_status: 'inactive' },
  pending: { status: 'pending', subscription_status: 'free' }
}
const visibleIds = (role, merchant) => {
  const access = merchantAccessState({ role, merchant, entries: merchantPcNavEntries, now })
  return merchantPcNavEntries.filter((e) => access.entries[e.id].visible).map((e) => e.id)
}

test('A-1 matrix: admin basic free hides every growth entry', () => {
  assert.deepEqual(visibleIds('merchant_admin', merchants.free), [
    'dashboard', 'tableBoard', 'orders', 'orderDetail', 'stores', 'storeProducts', 'quickOnboarding',
    'announcements', 'tickets', 'notifications', 'paymentSettings', 'profile', 'staff', 'subscription'
  ])
})

test('A-1 matrix: admin growth sees all, expired is read-only without growth-only', () => {
  assert.equal(visibleIds('merchant_admin', merchants.active).length, merchantPcNavEntries.length)
  const expired = merchantAccessState({ role: 'merchant_admin', merchant: merchants.expired, entries: merchantPcNavEntries, now })
  for (const id of ['ai', 'opsDashboard', 'monthlyReview', 'share', 'shareOverview']) {
    assert.equal(expired.entries[id].visible, false, id)
  }
  for (const id of ['dashboard', 'orders', 'finance', 'customers', 'coupons', 'profile']) {
    assert.deepEqual(expired.entries[id], { visible: true, readOnly: true, canWrite: false }, id)
  }
})

test('A-1 matrix: paused/unavailable admin only service + subscription', () => {
  for (const state of ['paused', 'unavailable']) {
    assert.deepEqual(visibleIds('merchant_admin', merchants[state]),
      ['announcements', 'tickets', 'notifications', 'subscription'], state)
  }
})

test('A-1 matrix: pending admin only profile/subscription/service', () => {
  assert.deepEqual(visibleIds('merchant_admin', merchants.pending),
    ['announcements', 'tickets', 'notifications', 'profile', 'subscription'])
})

test('A-1 matrix: staff limited, coupons only with growth (basic short-circuit fixed)', () => {
  assert.deepEqual(visibleIds('merchant_staff', merchants.free),
    ['tableBoard', 'orders', 'orderDetail', 'notifications'])
  assert.deepEqual(visibleIds('merchant_staff', merchants.active),
    ['tableBoard', 'orders', 'orderDetail', 'coupons', 'notifications'])
  assert.deepEqual(visibleIds('merchant_staff', merchants.paused), ['notifications'])
  assert.deepEqual(visibleIds('merchant_staff', merchants.pending), ['notifications'])
  const expiredStaff = merchantAccessState({ role: 'merchant_staff', merchant: merchants.expired, entries: merchantPcNavEntries, now })
  assert.deepEqual(expiredStaff.entries.orders, { visible: true, readOnly: true, canWrite: false })
  assert.equal(expiredStaff.entries.subscription.visible, false)
  assert.equal(expiredStaff.landingPath, '/merchant/orders')
})

test('A-1 role comes from signed token claims, not localStorage profile', () => {
  const tokenFor = (role) => `x.${Buffer.from(JSON.stringify({ role })).toString('base64url')}.y`
  assert.equal(merchantRoleFromToken(tokenFor('merchant_staff')), 'merchant_staff')
  assert.equal(merchantRoleFromToken(tokenFor('merchant_admin')), 'merchant_admin')
  assert.equal(merchantRoleFromToken(tokenFor('super_admin')), '')
  assert.equal(merchantRoleFromToken('garbage'), '')
  assert.equal(merchantRoleFromToken(''), '')
})

test('A-1 registry covers detail routes and old deep links', () => {
  assert.equal(merchantPcNavEntryForPath('/merchant/orders/42').id, 'orderDetail')
  assert.equal(merchantPcNavEntryForPath('/merchant/stores/3/products').id, 'storeProducts')
  assert.equal(merchantPcNavEntryForPath('/merchant/monthly-review').id, 'monthlyReview')
  assert.equal(merchantPcNavEntryForPath('/merchant/profile').id, 'profile')
  assert.equal(merchantPcNavEntryForPath('/merchant/payment-settings').id, 'paymentSettings')
  assert.equal(merchantPcNavEntryForPath('/merchant/subscription').id, 'subscription')
  assert.equal(merchantPcNavEntryForPath('/merchant/nope'), null)
})

test('A-1 guard uses unified判定 and keeps legacy redirects', async () => {
  const router = await readFile(new URL('../router/index.js', import.meta.url), 'utf8')
  assert.ok(router.includes('merchantAccessState({ role, merchant, entries: merchantPcNavEntries })'))
  assert.ok(router.includes('merchantRoleFromToken(merchantStore.token)'))
  assert.doesNotMatch(router, /isMerchantStaff\(localStorage\)|merchantStaffPCAllowed/)
  assert.ok(router.includes("path: 'monthly-review', redirect:"))
  assert.ok(router.includes("path: 'share', redirect: '/merchant/share/overview'"))
  assert.ok(router.includes("merchantNotFound: true"))
  assert.ok(router.includes("to.path === '/merchant'"))
})

test('A-3 matrix: staff page only free/active admin, hidden, no staff flag', () => {
  const entry = merchantPcNavEntries.find((e) => e.id === 'staff')
  assert.equal(entry.path, '/merchant/staff')
  assert.equal(entry.hidden, true)
  assert.equal(entry.staff, undefined)
  assert.equal(merchantPcNavEntryForPath('/merchant/staff').id, 'staff')
  for (const state of ['free', 'active']) {
    const access = merchantAccessState({ role: 'merchant_admin', merchant: merchants[state], entries: merchantPcNavEntries, now })
    assert.deepEqual(access.entries.staff, { visible: true, readOnly: false, canWrite: true }, state)
  }
  // Expired admin denied (backend whitelist has no /staff), never read-only.
  for (const state of ['expired', 'paused', 'unavailable', 'pending']) {
    const access = merchantAccessState({ role: 'merchant_admin', merchant: merchants[state], entries: merchantPcNavEntries, now })
    assert.deepEqual(access.entries.staff, { visible: false, readOnly: false, canWrite: false }, state)
  }
  for (const state of Object.keys(merchants)) {
    const access = merchantAccessState({ role: 'merchant_staff', merchant: merchants[state], entries: merchantPcNavEntries, now })
    assert.equal(access.entries.staff.visible, false, `staff/${state}`)
  }
})
