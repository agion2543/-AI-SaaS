import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { isMerchantStaffByToken, merchantMobileActionVisibility, merchantMobileRole } from './merchantStaff.js'
import {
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
    for (const state of ['expired', 'paused', 'unknown', 'error']) {
      const a = merchantMobileActionVisibility(role, state)
      assert.equal(a.canWrite, false, `${role}/${state}`)
      assert.equal(a.orders.accept, false, `${role}/${state}`)
      assert.equal(a.coupons.redeem, false, `${role}/${state}`)
      assert.equal(a.tableBoard.actions, false, `${role}/${state}`)
    }
  }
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
