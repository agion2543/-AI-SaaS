import test from 'node:test'
import assert from 'node:assert/strict'
import { isMerchantStaff, merchantStaffMobileAllowed, merchantStaffPCAllowed, merchantStaffSubscriptionSummary } from './merchantStaff.js'

test('merchant staff role and route allowlists are least privilege', () => {
  const storage = { getItem: () => JSON.stringify({ role: 'merchant_staff' }) }
  assert.equal(isMerchantStaff(storage), true)
  assert.equal(merchantStaffMobileAllowed('/m/merchant/orders/12'), true)
  assert.equal(merchantStaffMobileAllowed('/m/merchant/finance'), false)
  assert.equal(merchantStaffMobileAllowed('/m/merchant/customers'), false)
  assert.equal(merchantStaffMobileAllowed('/m/merchant/ai'), false)
  assert.equal(merchantStaffPCAllowed('/merchant/table-board'), true)
  assert.equal(merchantStaffPCAllowed('/merchant/payment-settings'), false)
  assert.equal(merchantStaffPCAllowed('/merchant/subscription'), false)
})

import { readFileSync } from 'node:fs'
test('mobile login stores user role and PC settings exposes staff management to owner only', () => {
  const login = readFileSync(new URL('../mobile/merchant/MerchantLogin.vue', import.meta.url), 'utf8')
  assert.match(login, /merchant_profile', JSON\.stringify\(res\.data\.user\)/)
  assert.doesNotMatch(login, /merchant_profile', JSON\.stringify\(res\.data\.merchant\)/)
  const layout = readFileSync(new URL('../layout/MerchantLayout.vue', import.meta.url), 'utf8')
  assert.match(layout, /v-if="staffDrawerAccess\.visible" class="settings-group">\s*<h3>店员账号<\/h3>/)
  assert.match(layout, /createMerchantStaff\(staffForm\.value\)/)
})

test('staff subscription summary is read-only plan status and expiry', () => {
  const now = Date.parse('2026-12-06T00:00:00+08:00')
  assert.deepEqual(
    merchantStaffSubscriptionSummary({ status: 'active', subscription_status: 'active', subscription_plan: 'month', subscription_expire_at: '2027-01-15T00:00:00+08:00' }, now),
    { planText: '月付增长版', statusText: '服务中', expiryText: '到期 2027-01-15', summaryText: '店员账号 · 月付增长版 · 服务中 · 到期 2027-01-15' }
  )
  assert.equal(
    merchantStaffSubscriptionSummary({ status: 'active', subscription_status: 'free', subscription_plan: '基础免费版' }, now).summaryText,
    '店员账号 · 基础免费版 · 无到期时间'
  )
  assert.equal(
    merchantStaffSubscriptionSummary({ status: 'active', subscription_status: 'active', subscription_plan: 'year', subscription_expire_at: '2026-12-01T00:00:00+08:00' }, now).summaryText,
    '店员账号 · 年付增长版 · 已到期 · 到期 2026-12-01'
  )
  const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
  const mine = readFileSync(new URL('../mobile/merchant/MerchantMine.vue', import.meta.url), 'utf8')
  assert.match(home, /staffSubscription\.value\.planText/)
  assert.match(home, /v-if="!isStaff" size="small" plain type="primary" @click="router\.push\('\/m\/merchant\/subscription'\)"/)
  assert.match(mine, /merchantStaffSubscriptionSummary\(merchant\.value\)\.summaryText/)
  assert.match(mine, /v-if="!isStaff" size="small" plain type="primary" @click="router\.push\('\/m\/merchant\/subscription'\)"/)
})

// A-2: four-page action visibility matrix (c9886ad). canWrite mirrors the
// page subscription gate: free/active writable, expired read-only.
import { merchantPcActionVisibility } from './merchantStaff.js'
import { merchantRoleFromToken } from './merchantSubscriptionState.js'

const tokenForRole = (role) => `x.${Buffer.from(JSON.stringify({ role })).toString('base64url')}.y`

test('A-2 action matrix: staff hides admin-only, keeps legal actions, admin unchanged', () => {
  for (const canWrite of [true, false]) {
    const admin = merchantPcActionVisibility(merchantRoleFromToken(tokenForRole('merchant_admin')), canWrite)
    const staff = merchantPcActionVisibility(merchantRoleFromToken(tokenForRole('merchant_staff')), canWrite)
    // Admin: finance/configure entries always visible (no scope expansion);
    // write actions follow subscription exactly as before A-2.
    assert.equal(admin.orders.financeEntry, true)
    assert.equal(admin.orders.afterSalesEntry, true)
    assert.equal(admin.orders.closeOrder, canWrite)
    assert.equal(admin.orders.noteEdit, canWrite)
    assert.equal(admin.orderDetail.refundEntry, canWrite)
    assert.equal(admin.orderDetail.manualRefundRecord, canWrite)
    assert.equal(admin.coupons.voidCoupon, canWrite)
    assert.equal(admin.tableBoard.configureTables, true)
    assert.equal(admin.tableBoard.createStore, canWrite)
    // Staff: admin-only hidden in every subscription state.
    for (const key of ['financeEntry', 'afterSalesEntry', 'closeOrder', 'noteEdit']) assert.equal(staff.orders[key], false, key)
    for (const key of ['refundEntry', 'refundAdvice', 'manualRefundRecord', 'closeOrder', 'noteEdit']) assert.equal(staff.orderDetail[key], false, key)
    assert.equal(staff.coupons.voidCoupon, false)
    assert.equal(staff.tableBoard.configureTables, false)
    assert.equal(staff.tableBoard.createStore, false)
    // Staff legal actions retained; subscription gate unchanged.
    assert.equal(staff.orders.confirmPayment, canWrite)
    assert.equal(staff.orders.batchAccept, canWrite)
    assert.equal(staff.orders.batchComplete, canWrite)
    assert.equal(staff.orders.print, true)
    assert.equal(staff.orderDetail.contactCustomer, true)
    assert.equal(staff.orderDetail.print, true)
    assert.equal(staff.orderDetail.refundRecordsView, true)
    assert.equal(staff.coupons.redeem, canWrite)
    assert.equal(staff.tableBoard.tableStatusActions, true)
    assert.equal(staff.tableBoard.print, true)
  }
  // Unknown role: no admin-only actions.
  const unknown = merchantPcActionVisibility('', true)
  assert.equal(unknown.orders.financeEntry, false)
  assert.equal(unknown.coupons.voidCoupon, false)
})

test('A-2 templates gate admin-only actions and keep staff legal actions ungated', () => {
  const read = (name) => readFileSync(new URL(`../views/merchants/${name}`, import.meta.url), 'utf8')
  const orders = read('MerchantOrdersView.vue')
  const detail = read('MerchantOrderDetailView.vue')
  const coupons = read('MerchantCouponsView.vue')
  const board = read('MerchantTableBoardView.vue')
  for (const src of [orders, detail, coupons, board]) {
    assert.match(src, /merchantPcActionVisibility\(merchantRoleFromToken\(authStore\.token\), canWrite\.value\)/)
    assert.doesNotMatch(src, /isMerchantStaff\(localStorage\)/)
  }
  // Admin-only gated
  assert.match(orders, /v-if="pageActions\.orders\.financeEntry"[^>]*>财务对账/)
  assert.match(orders, /v-if="pageActions\.orders\.financeEntry"[^>]*>去财务对账/)
  assert.match(orders, /pageActions\.orders\.afterSalesEntry && hasRefundRisk/)
  assert.match(orders, /pageActions\.orders\.closeOrder && canClose/)
  assert.match(orders, /v-if="pageActions\.orders\.noteEdit"[^>]*@click="openNote\(row\)"/)
  assert.match(detail, /v-if="pageActions\.orderDetail\.refundEntry"[^>]*@click="openRefund">售后退款/)
  assert.match(detail, /v-if="pageActions\.orderDetail\.refundAdvice"/)
  assert.match(detail, /v-if="pageActions\.orderDetail\.manualRefundRecord"/)
  assert.match(detail, /pageActions\.orderDetail\.closeOrder && canClose/)
  assert.match(detail, /v-if="pageActions\.orderDetail\.noteEdit"[^>]*@click="openNote"/)
  assert.match(coupons, /pageActions\.coupons\.voidCoupon && row\.status === 'unused'/)
  assert.match(board, /v-if="pageActions\.tableBoard\.configureTables"[^>]*>配置桌台/)
  assert.match(board, /v-if="pageActions\.tableBoard\.createStore"[^>]*>去创建门店/)
  assert.match(board, /v-if="pageActions\.tableBoard\.configureTables"[^>]*>去配置桌台/)
  // Staff legal actions keep their original conditions (no staff gate added)
  assert.match(orders, /v-if="canWrite && row\.status === 'payment_confirming'"[^>]*@click="confirmPayment\(row\)">确认收款/)
  assert.match(orders, /批量接单/)
  assert.match(orders, /批量完成/)
  assert.match(detail, /@click="callCustomer">联系顾客/)
  assert.match(coupons, /v-if="canWrite && row\.status === 'unused'"[\s\S]{0,120}@click="redeem\(row\)"/)
  assert.match(board, /mark_left|顾客已离店/)
  assert.match(board, /finish_cleaning|清台完成/)
  // Copy narrowing for staff: identity-first description helper
  assert.match(coupons, /merchantCouponDescription\(pageActions\.value\.isStaff, canWrite\.value\)/)
  assert.doesNotMatch(coupons, /isStaff && canWrite/)
  assert.match(detail, /pageActions\.value\.isStaff/)
})

test('A-2 leaves shared merchantStaff exports and mobile callers unchanged', () => {
  const util = readFileSync(new URL('./merchantStaff.js', import.meta.url), 'utf8')
  assert.match(util, /export const isMerchantStaff = \(storage\) => merchantProfileRole\(storage\) === 'merchant_staff'/)
  assert.match(util, /export const merchantStaffMobileAllowed/)
  assert.match(util, /export const merchantStaffSubscriptionSummary/)
  const mobileRouter = readFileSync(new URL('../router/mobile.js', import.meta.url), 'utf8')
  assert.match(mobileRouter, /merchantStaffMobileAllowed\(to\.path\)/)
})

// A-2 fix: coupon copy identity-first + staff read-only refund records entry.
// canWrite=true covers free/growth writable states, false is expired.
import { merchantCouponDescription } from './merchantStaff.js'

test('A-2 fix coupon description: staff never implies void in any subscription state', () => {
  for (const canWrite of [true, false]) {
    const staffCopy = merchantCouponDescription(true, canWrite)
    assert.doesNotMatch(staffCopy, /作废/)
    assert.match(staffCopy, /查询/)
    assert.match(staffCopy, /追溯/)
  }
  assert.match(merchantCouponDescription(true, true), /手动核销/)
  assert.match(merchantCouponDescription(true, false), /订阅到期后仅可查询券包和追溯来源订单，核销需续费后恢复/)
  // Admin copy unchanged.
  assert.match(merchantCouponDescription(false, true), /手动核销、作废和追溯/)
  assert.match(merchantCouponDescription(false, false), /核销与作废需续费后恢复/)
})

test('A-2 fix refund records: staff read-only entry, admin entry unchanged', () => {
  for (const canWrite of [true, false]) {
    const admin = merchantPcActionVisibility('merchant_admin', canWrite).orderDetail
    const staff = merchantPcActionVisibility('merchant_staff', canWrite).orderDetail
    // Staff can always view records, never initiate/register/advice.
    assert.equal(staff.refundRecordsEntry, true)
    assert.equal(staff.refundRecordsView, true)
    assert.equal(staff.refundEntry, false)
    assert.equal(staff.refundAdvice, false)
    assert.equal(staff.manualRefundRecord, false)
    // Writable admin keeps original entry only; expired admin gets read-only.
    assert.equal(admin.refundEntry, canWrite)
    assert.equal(admin.refundRecordsEntry, !canWrite)
    assert.equal(admin.refundAdvice, canWrite)
    assert.equal(admin.manualRefundRecord, canWrite)
  }
  const detail = readFileSync(new URL('../views/merchants/MerchantOrderDetailView.vue', import.meta.url), 'utf8')
  assert.match(detail, /v-if="pageActions\.orderDetail\.refundRecordsEntry" plain @click="openRefund">退款记录/)
  assert.match(detail, /v-if="pageActions\.orderDetail\.refundEntry"[^>]*@click="openRefund">售后退款/)
  // Every admin operation inside the drawer stays gated.
  const drawer = detail.slice(detail.indexOf('<el-drawer'), detail.indexOf('</el-drawer>'))
  assert.match(drawer, /v-if="pageActions\.orderDetail\.refundAdvice"/)
  assert.match(drawer, /v-if="pageActions\.orderDetail\.manualRefundRecord"/)
  assert.match(drawer, /v-if="pageActions\.orderDetail\.refundEntry"[^>]*@click="openRefundForm">记录退款/)
  assert.match(drawer, /refund-records/)
  assert.match(drawer, /只读查看退款状态/)
})

// A-3: staff page + dual-entry disable confirmation.
import { toggleMerchantStaffStatusWithConfirmation } from './merchantStaff.js'

test('A-3 disable confirmation: cancel never calls API, confirm calls original API', async () => {
  const active = { id: 7, display_name: '小王', status: 'active' }
  let calls = []
  const cancelled = await toggleMerchantStaffStatusWithConfirmation({
    staff: active,
    confirmDisable: async () => { throw 'cancel' },
    updateStatus: async (id, status) => { calls.push([id, status]) }
  })
  assert.deepEqual(cancelled, { changed: false, cancelled: true })
  assert.deepEqual(calls, [])
  const confirmed = await toggleMerchantStaffStatusWithConfirmation({
    staff: active,
    confirmDisable: async () => 'confirm',
    updateStatus: async (id, status) => { calls.push([id, status]) }
  })
  assert.deepEqual(confirmed, { changed: true, cancelled: false, status: 'disabled' })
  assert.deepEqual(calls, [[7, 'disabled']])
  calls = []
  const enabled = await toggleMerchantStaffStatusWithConfirmation({
    staff: { ...active, status: 'disabled' },
    confirmDisable: async () => { throw new Error('must not confirm on enable') },
    updateStatus: async (id, status) => { calls.push([id, status]) }
  })
  assert.deepEqual(enabled, { changed: true, cancelled: false, status: 'active' })
  assert.deepEqual(calls, [[7, 'active']])
})

test('A-3 both entries use confirmation helper; page wires list/create/reset', () => {
  const view = readFileSync(new URL('../views/merchants/MerchantStaffView.vue', import.meta.url), 'utf8')
  const layout = readFileSync(new URL('../layout/MerchantLayout.vue', import.meta.url), 'utf8')
  for (const src of [view, layout]) {
    assert.match(src, /toggleMerchantStaffStatusWithConfirmation\(\{/)
    assert.match(src, /ElMessageBox\.confirm\(`停用后，\$\{row\.display_name\} 将无法登录商家端。确定停用该店员账号吗？`, '停用店员账号'/)
    assert.match(src, /updateStatus: updateMerchantStaffStatus/)
    assert.match(src, /if \(!result\.changed\) return/)
  }
  assert.match(view, /fetchMerchantStaff\(\)/)
  assert.match(view, /createMerchantStaff\(staffForm\.value\)/)
  assert.match(view, /resetMerchantStaffPassword\(staff\.id, value\)/)
  assert.match(view, /onMounted\(loadStaff\)/)
  assert.match(view, /暂无店员/)
  assert.match(layout, /createMerchantStaff\(staffForm\.value\)/)
  assert.match(layout, /if \(!staffDrawerAccess\.value\.canLoad\) return/)
  assert.doesNotMatch(layout, /index="\/merchant\/staff"/)
})

// A-3 fix: expired-admin drawer async race. Opening the drawer before the
// subscription state is confirmed must not request GET /staff, and once
// expiry is confirmed it still must not; free/active admins load as before.
import { loadMerchantStaffIfAllowed, merchantStaffDrawerAccess } from './merchantStaff.js'

test('A-3 fix drawer race: no staff request before confirmation or when expired', async () => {
  const now = Date.parse('2026-12-09T00:00:00+08:00')
  const expired = { status: 'active', subscription_status: 'active', subscription_expire_at: '2026-12-01T00:00:00+08:00' }
  const free = { status: 'active', subscription_status: 'free' }
  const active = { status: 'active', subscription_status: 'active', subscription_expire_at: '2027-01-01T00:00:00+08:00' }
  let calls = 0
  const fetchStaff = async () => { calls += 1; return { data: { staff: [{ id: 1 }] } } }
  const attempt = (merchant, subscriptionConfirmed, isStaff = false) =>
    loadMerchantStaffIfAllowed({ access: merchantStaffDrawerAccess({ isStaff, merchant, subscriptionConfirmed, now }), fetchStaff })
  // Drawer opened while merchant info still loading (empty/unconfirmed),
  // even if the eventual state turns out expired: zero requests.
  assert.deepEqual(await attempt(null, false), { loaded: false, staff: null })
  assert.deepEqual(await attempt({}, false), { loaded: false, staff: null })
  assert.deepEqual(await attempt(expired, false), { loaded: false, staff: null })
  assert.equal(calls, 0)
  // Expiry confirmed: section hidden and still zero requests.
  assert.deepEqual(merchantStaffDrawerAccess({ merchant: expired, subscriptionConfirmed: true, now }), { visible: false, canLoad: false })
  assert.deepEqual(await attempt(expired, true), { loaded: false, staff: null })
  assert.equal(calls, 0)
  // Staff role never loads through the drawer gate.
  assert.deepEqual(await attempt(active, true, true), { loaded: false, staff: null })
  assert.equal(calls, 0)
  // Free and active admins keep original drawer loading.
  for (const merchant of [free, active]) {
    assert.deepEqual(merchantStaffDrawerAccess({ merchant, subscriptionConfirmed: true, now }), { visible: true, canLoad: true })
    assert.deepEqual(await attempt(merchant, true), { loaded: true, staff: [{ id: 1 }] })
  }
  assert.equal(calls, 2)
  // Layout wiring: initialise from guard-written authStore.merchant, gate
  // section + load on the access helper, unconfirm on refresh failure.
  const layout = readFileSync(new URL('../layout/MerchantLayout.vue', import.meta.url), 'utf8')
  assert.match(layout, /const merchant = ref\(authStore\.merchant \|\| \{\}\)/)
  assert.match(layout, /const subscriptionConfirmed = ref\(Boolean\(authStore\.merchant/)
  assert.doesNotMatch(layout, /const merchant = ref\(\{\}\)/)
  assert.match(layout, /v-if="staffDrawerAccess\.visible" class="settings-group">\s*<h3>店员账号<\/h3>/)
  assert.match(layout, /loadMerchantStaffIfAllowed\(\{ access: staffDrawerAccess\.value, fetchStaff: fetchMerchantStaff \}\)/)
  assert.match(layout, /watch\(\(\) => authStore\.merchant/)
  assert.equal((layout.match(/subscriptionConfirmed\.value = false/g) || []).length, 2)
})

// A-3 fix: drawer staff section visibility is free/active admins only.
// Expired/paused/unavailable/pending, staff role and unconfirmed state
// must neither see management actions nor load the staff list.
test('A-3 fix drawer visibility: only free/active admins see staff section', async () => {
  const now = Date.parse('2026-12-09T00:00:00+08:00')
  const cases = [
    ['free', { status: 'active', subscription_status: 'free' }, true, false, { visible: true, canLoad: true }],
    ['active', { status: 'active', subscription_status: 'active', subscription_expire_at: '2027-01-01T00:00:00+08:00' }, true, false, { visible: true, canLoad: true }],
    ['expired', { status: 'active', subscription_status: 'active', subscription_expire_at: '2026-12-01T00:00:00+08:00' }, true, false, { visible: false, canLoad: false }],
    ['paused', { status: 'active', subscription_status: 'paused', subscription_expire_at: '2027-01-01T00:00:00+08:00' }, true, false, { visible: false, canLoad: false }],
    ['unavailable', { status: 'inactive', subscription_status: 'inactive' }, true, false, { visible: false, canLoad: false }],
    ['pending', { status: 'pending', subscription_status: 'free' }, true, false, { visible: false, canLoad: false }],
    ['staff', { status: 'active', subscription_status: 'active', subscription_expire_at: '2027-01-01T00:00:00+08:00' }, true, true, { visible: false, canLoad: false }],
    ['unconfirmed', { status: 'active', subscription_status: 'active', subscription_expire_at: '2027-01-01T00:00:00+08:00' }, false, false, { visible: false, canLoad: false }]
  ]
  let calls = 0
  const fetchStaff = async () => { calls += 1; return { data: { staff: [] } } }
  for (const [name, merchant, subscriptionConfirmed, isStaff, expected] of cases) {
    const access = merchantStaffDrawerAccess({ isStaff, merchant, subscriptionConfirmed, now })
    assert.deepEqual(access, expected, name)
    const before = calls
    await loadMerchantStaffIfAllowed({ access, fetchStaff })
    assert.equal(calls, expected.canLoad ? before + 1 : before, name)
  }
  assert.equal(calls, 2)
})
