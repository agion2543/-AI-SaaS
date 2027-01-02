import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { isMerchantStaffByToken, merchantMobileActionVisibility, merchantMobileRole, merchantStaffMobileRouteDecision, merchantStaffSubscriptionSummary } from './merchantStaff.js'
import {
  classifyMobileMerchantInfoError,
  mobileMerchantSubscriptionState,
  mobileSubscriptionActions,
  mobileSubscriptionState,
  setMobileMerchantSubscriptionError,
  setMobileMerchantSubscriptionMerchant
} from './mobileMerchantSubscription.js'

const tokenForRole = (role) => `x.${Buffer.from(JSON.stringify({ role })).toString('base64url')}.y`
const storageFor = (token, profileRole) => ({
  getItem: (key) => key === 'merchant_token' ? token : JSON.stringify({ role: profileRole })
})

test('M-B1 role comes from token, forged profile cannot change it', () => {
  assert.equal(merchantMobileRole(storageFor(tokenForRole('merchant_admin'), 'merchant_staff')), 'merchant_admin')
  assert.equal(isMerchantStaffByToken(storageFor(tokenForRole('merchant_admin'), 'merchant_staff')), false)
  assert.equal(merchantMobileRole(storageFor(tokenForRole('merchant_staff'), 'merchant_admin')), 'merchant_staff')
  assert.equal(isMerchantStaffByToken(storageFor(tokenForRole('merchant_staff'), 'merchant_admin')), true)
  for (const bad of ['', 'not-a-token', tokenForRole('admin'), tokenForRole('')]) {
    assert.equal(merchantMobileRole(storageFor(bad, 'merchant_admin')), '')
  }
})

test('M-B1 action matrix: staff legal actions only, admin unchanged, unknown fail-closed', () => {
  for (const state of ['active', 'free']) {
    const staff = merchantMobileActionVisibility('merchant_staff', state)
    assert.equal(staff.orders.confirmPayment, true, state)
    assert.equal(staff.orders.accept, true, state)
    assert.equal(staff.orders.complete, true, state)
    assert.equal(staff.orders.reject, false, state)
    assert.equal(staff.orders.refund, false, state)
    assert.equal(staff.orderDetail.manualRefundRecord, false, state)
    assert.equal(staff.tableBoard.actions, true, state)
    const admin = merchantMobileActionVisibility('merchant_admin', state)
    assert.equal(admin.orders.reject, true, state)
    assert.equal(admin.orders.refund, true, state)
    assert.equal(admin.orderDetail.manualRefundRecord, true, state)
  }
  // Coupons are growth-only: staff redeem in active, never void; free none.
  assert.deepEqual(merchantMobileActionVisibility('merchant_staff', 'active').coupons, { redeem: true, voidCoupon: false })
  assert.deepEqual(merchantMobileActionVisibility('merchant_admin', 'active').coupons, { redeem: true, voidCoupon: true })
  assert.deepEqual(merchantMobileActionVisibility('merchant_staff', 'free').coupons, { redeem: false, voidCoupon: false })
  for (const role of ['merchant_staff', 'merchant_admin', '']) {
    for (const state of ['paused', 'unknown', 'error']) {
      const a = merchantMobileActionVisibility(role, state)
      assert.equal(a.canWrite, false, `${role}/${state}`)
      assert.equal(a.orders.accept, false, `${role}/${state}`)
      assert.equal(a.coupons.redeem, false, `${role}/${state}`)
      assert.equal(a.tableBoard.actions, false, `${role}/${state}`)
    }
  }
  // Batch L: expired keeps in-flight order actions, nothing else.
  for (const role of ['merchant_staff', 'merchant_admin']) {
    const a = merchantMobileActionVisibility(role, 'expired')
    assert.equal(a.canWrite, false, role)
    assert.equal(a.orders.accept, true, role)
    assert.equal(a.orders.confirmPayment, true, role)
    assert.equal(a.orders.rejectPaymentMark, true, role)
    assert.equal(a.coupons.redeem, false, role)
    assert.equal(a.tableBoard.actions, false, role)
  }
  assert.equal(merchantMobileActionVisibility('', 'expired').orders.accept, false)
})

test('M-B1 reactive subscription state: refresh, error clears stale, renewal recovers', () => {
  const store = new Map()
  globalThis.localStorage = {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, v),
    removeItem: (k) => store.delete(k)
  }
  const future = new Date(Date.now() + 86400000).toISOString()
  assert.equal(setMobileMerchantSubscriptionMerchant({ id: 1, status: 'active', subscription_status: 'active', subscription_expire_at: future }), 'active')
  assert.equal(mobileSubscriptionState.value, 'active')
  assert.equal(merchantMobileActionVisibility('merchant_staff', mobileSubscriptionState.value).canWrite, true)
  // Refresh failure: error, cache dropped, no writable actions from stale data.
  assert.equal(setMobileMerchantSubscriptionError(), 'error')
  assert.equal(store.has('merchant_current'), false)
  assert.equal(merchantMobileActionVisibility('merchant_staff', mobileSubscriptionState.value).canWrite, false)
  // Expired then renewed: state follows server merchant each refresh.
  const past = new Date(Date.now() - 86400000).toISOString()
  assert.equal(setMobileMerchantSubscriptionMerchant({ id: 1, status: 'active', subscription_status: 'active', subscription_expire_at: past }), 'expired')
  assert.equal(setMobileMerchantSubscriptionMerchant({ id: 1, status: 'active', subscription_status: 'active', subscription_expire_at: future }), 'active')
  assert.equal(setMobileMerchantSubscriptionMerchant({ id: 1, status: 'active', subscription_status: 'free' }), 'free')
  assert.equal(setMobileMerchantSubscriptionMerchant({ id: 1, status: 'active', subscription_status: 'paused' }), 'paused')
  assert.equal(setMobileMerchantSubscriptionMerchant(null), 'unknown')
  delete globalThis.localStorage
})

test('M-B1 guard refreshes staff via /info and pages never read profile role', () => {
  const guard = readFileSync(new URL('../router/mobile.js', import.meta.url), 'utf8')
  assert.match(guard, /merchantMobileRole\(localStorage\)/)
  assert.match(guard, /fetchMerchantInfo\(\)/)
  assert.doesNotMatch(guard, /isMerchantStaff\(/)
  for (const page of ['MerchantHome', 'MerchantOrders', 'MerchantOrderDetail', 'MerchantCoupons', 'MerchantTableBoard', 'MerchantLayout', 'MerchantMine', 'MerchantSettings']) {
    const src = readFileSync(new URL(`../mobile/merchant/${page}.vue`, import.meta.url), 'utf8')
    assert.doesNotMatch(src, /isMerchantStaff\(/, page)
    assert.doesNotMatch(src, /cachedMobileMerchantSubscriptionState/, page)
  }
  const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
  assert.doesNotMatch(home, /canWrite = computed\(\(\) => isStaff/)
})

test('M-B1 follow-up account status wins: pending/suspended never active or free', () => {
  const now = Date.parse('2026-12-14T00:00:00+08:00')
  const future = '2027-01-15T00:00:00+08:00'
  const cases = [
    [{ status: 'active', subscription_status: 'active', subscription_expire_at: future }, 'active'],
    [{ status: 'active', subscription_status: 'free' }, 'free'],
    [{ status: 'active', subscription_status: 'active', subscription_expire_at: '2026-12-01T00:00:00+08:00' }, 'expired'],
    [{ status: 'pending', subscription_status: 'inactive' }, 'pending'],
    [{ status: 'pending', subscription_status: 'active', subscription_expire_at: future }, 'pending'],
    [{ status: 'pending', subscription_status: 'free' }, 'pending'],
    [{ status: 'active', subscription_status: 'paused', subscription_expire_at: future }, 'paused'],
    [{ status: 'suspended', subscription_status: 'active', subscription_expire_at: future }, 'paused'],
    [{ status: 'suspended', subscription_status: 'free' }, 'paused'],
    [{ subscription_status: 'active', subscription_expire_at: future }, 'unknown'],
    [{ status: 'whatever', subscription_status: 'free' }, 'unknown'],
    [{ status: 'active', subscription_status: 'active', subscription_expire_at: 'not-a-date' }, 'unknown'],
    [{ status: 'active', subscription_status: 'active' }, 'unknown']
  ]
  for (const [merchant, expected] of cases) {
    assert.equal(mobileMerchantSubscriptionState({ merchant }, now), expected, JSON.stringify(merchant))
  }
  for (const state of ['pending', 'paused', 'error', 'unknown']) {
    const a = merchantMobileActionVisibility('merchant_staff', state)
    assert.equal(a.canWrite, false, state)
    assert.equal(a.orders.accept, false, state)
    assert.equal(a.orders.confirmPayment, false, state)
    assert.equal(a.orders.complete, false, state)
    assert.equal(a.coupons.redeem, false, state)
    assert.equal(mobileSubscriptionActions(state).canWriteBusiness, false, state)
  }
})

test('M-B1 follow-up staff route decision: pending/paused to Mine, expired/error read-only', () => {
  for (const state of ['active', 'free', 'expired', 'error', 'unknown']) {
    assert.equal(merchantStaffMobileRouteDecision('/m/merchant/orders', state).allowed, true, state)
    assert.equal(merchantStaffMobileRouteDecision('/m/merchant/orders/9', state).allowed, true, state)
    assert.equal(merchantStaffMobileRouteDecision('/m/merchant/table-board', state).allowed, true, state)
    assert.equal(merchantStaffMobileRouteDecision('/m/merchant/coupons', state).allowed, true, state)
  }
  for (const state of ['pending', 'paused']) {
    for (const path of ['/m/merchant/home', '/m/merchant/orders', '/m/merchant/orders/9', '/m/merchant/table-board', '/m/merchant/coupons']) {
      assert.deepEqual(merchantStaffMobileRouteDecision(path, state), { allowed: false, redirect: '/m/merchant/mine' }, `${state} ${path}`)
    }
    for (const path of ['/m/merchant/mine', '/m/merchant/settings', '/m/merchant/notifications']) {
      assert.equal(merchantStaffMobileRouteDecision(path, state).allowed, true, `${state} ${path}`)
    }
  }
  assert.deepEqual(merchantStaffMobileRouteDecision('/m/merchant/finance', 'active'), { allowed: false, redirect: '/m/merchant/home' })
})

test('M-B1 follow-up /info error classification by Axios shape', () => {
  assert.equal(classifyMobileMerchantInfoError({ response: { status: 401 } }), 'auth')
  assert.equal(classifyMobileMerchantInfoError({ response: { status: 403 } }), 'auth')
  assert.equal(classifyMobileMerchantInfoError({ response: { status: 500 } }), 'error')
  assert.equal(classifyMobileMerchantInfoError({ response: { status: 400 } }), 'error')
  assert.equal(classifyMobileMerchantInfoError({ code: 'ECONNABORTED', message: 'timeout' }), 'error')
  assert.equal(classifyMobileMerchantInfoError(new Error('Network Error')), 'error')
  assert.equal(classifyMobileMerchantInfoError(null), 'error')
})

test('M-B1 follow-up staff summary copy: pending/error never 未开通套餐 or 服务中', () => {
  const now = Date.parse('2026-12-14T00:00:00+08:00')
  const future = '2027-01-15T00:00:00+08:00'
  assert.match(merchantStaffSubscriptionSummary({ status: 'pending', subscription_status: 'inactive' }, now).summaryText, /账号待审核/)
  const pendingActive = merchantStaffSubscriptionSummary({ status: 'pending', subscription_status: 'active', subscription_plan: 'month', subscription_expire_at: future }, now).summaryText
  assert.match(pendingActive, /账号待审核/)
  assert.doesNotMatch(pendingActive, /服务中|未开通/)
  assert.match(merchantStaffSubscriptionSummary({ status: 'suspended', subscription_status: 'active', subscription_plan: 'month', subscription_expire_at: future }, now).summaryText, /账号不可用/)
  assert.match(merchantStaffSubscriptionSummary(null, now).summaryText, /暂时无法确认/)
  assert.doesNotMatch(merchantStaffSubscriptionSummary({}, now).summaryText, /未开通/)
  assert.match(merchantStaffSubscriptionSummary({ status: 'active', subscription_status: 'active', subscription_plan: 'month', subscription_expire_at: future }, now).summaryText, /服务中/)
  assert.match(merchantStaffSubscriptionSummary({ status: 'active', subscription_status: 'free' }, now).summaryText, /基础免费版/)
  const standaloneStaff = merchantStaffSubscriptionSummary(
    { status: 'active', subscription_status: 'free', subscription_plan: '种草卡独立版' }, now)
  assert.equal(standaloneStaff.planText, '种草卡独立版')
  assert.doesNotMatch(standaloneStaff.summaryText, /基础免费版/)
})

test('M-B1 follow-up guard splits auth failure from network error and layout retries /info', () => {
  const guard = readFileSync(new URL('../router/mobile.js', import.meta.url), 'utf8')
  assert.match(guard, /classifyMobileMerchantInfoError\(error\) === 'auth'/)
  assert.match(guard, /removeItem\('merchant_token'\)/)
  assert.match(guard, /merchantStaffMobileRouteDecision\(to\.path, state\)/)
  const layout = readFileSync(new URL('../mobile/merchant/MerchantLayout.vue', import.meta.url), 'utf8')
  assert.match(layout, /staff-status-notice/)
  assert.match(layout, /fetchMerchantInfo\(\)/)
  assert.match(layout, /订阅状态暂时无法确认/)
  assert.match(layout, /账号待审核/)
})
