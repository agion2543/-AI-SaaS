import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  buildMerchantCouponParams,
  canActOnMerchantCoupon,
  merchantCouponOwnerTypeLabel,
  merchantCouponStatusLabel,
  merchantCouponStatusTabs,
  merchantCouponStatusType,
  normalizeMerchantCouponPage
} from './mobileMerchantCoupons.js'

const couponsPage = readFileSync(new URL('../mobile/merchant/MerchantCoupons.vue', import.meta.url), 'utf8')

test('coupon page payload normalizes backend { stats, list, total }', () => {
  const page = normalizeMerchantCouponPage({
    stats: { total: 10, unused: 4, locked: 1, used: 3, expired: 1, voided: 1 },
    list: [{ id: 1, status: 'unused' }],
    total: 4
  })
  assert.deepEqual(page.stats, { total: 10, unused: 4, locked: 1, used: 3, expired: 1, voided: 1 })
  assert.equal(page.list.length, 1)
  assert.equal(page.total, 4)
})

test('coupon page payload tolerates missing stats/list/total', () => {
  for (const payload of [undefined, null, {}, { stats: null, list: null }]) {
    assert.deepEqual(normalizeMerchantCouponPage(payload), {
      stats: { total: 0, unused: 0, locked: 0, used: 0, expired: 0, voided: 0 },
      list: [],
      total: 0
    })
  }
})

test('coupon status tabs and labels use backend reward-coupon statuses only', () => {
  assert.deepEqual(
    merchantCouponStatusTabs.map((tab) => tab.value),
    ['', 'unused', 'locked', 'used', 'expired', 'voided']
  )
  assert.equal(merchantCouponStatusLabel('unused'), '未使用')
  assert.equal(merchantCouponStatusLabel('locked'), '订单占用')
  assert.equal(merchantCouponStatusLabel('used'), '已核销')
  assert.equal(merchantCouponStatusLabel('expired'), '已过期')
  assert.equal(merchantCouponStatusLabel('voided'), '已作废')
  assert.equal(merchantCouponStatusType('unused'), 'success')
  assert.equal(merchantCouponStatusType('voided'), 'danger')
  assert.equal(merchantCouponOwnerTypeLabel('new_customer'), '好友新客券')
  assert.equal(merchantCouponOwnerTypeLabel('referrer'), '分享人奖励券')
})

test('coupon query params carry phone, status and pagination to the backend', () => {
  assert.deepEqual(
    buildMerchantCouponParams({ phone: ' 13800000000 ', status: 'unused', page: 2, pageSize: 20 }),
    { page: 2, page_size: 20, phone: '13800000000', status: 'unused' }
  )
  assert.deepEqual(buildMerchantCouponParams(), { page: 1, page_size: 20 })
})

test('manual redeem/void requires an unused coupon and a writable subscription', () => {
  assert.equal(canActOnMerchantCoupon({ status: 'unused' }, true), true)
  // Expired subscription is read-only even for an unused coupon.
  assert.equal(canActOnMerchantCoupon({ status: 'unused' }, false), false)
  for (const status of ['locked', 'used', 'expired', 'voided']) {
    assert.equal(canActOnMerchantCoupon({ status }, true), false)
  }
  assert.equal(canActOnMerchantCoupon(null, true), false)
})

test('mobile coupons page reads stats/list/total and searches by phone', () => {
  assert.match(couponsPage, /normalizeMerchantCouponPage\(res\.data\)/)
  assert.match(couponsPage, /buildMerchantCouponParams\(/)
  assert.match(couponsPage, /phone: phone\.value/)
  assert.match(couponsPage, /输入顾客手机号查询奖励券/)
  assert.match(couponsPage, /stats\.value\.unused/)
  assert.match(couponsPage, /stats\.value\.voided/)
  assert.match(couponsPage, /共 \{\{ total \}\} 张奖励券/)
})

test('mobile coupons page shows backend reward-coupon fields', () => {
  for (const field of [
    'coupon.title',
    'coupon.owner_phone',
    'coupon.coupon_no',
    'coupon.store?.name',
    'coupon.owner_type',
    'coupon.source_order?.order_no',
    'coupon.valid_from',
    'coupon.valid_to',
    'coupon.used_at',
    'coupon.remark'
  ]) {
    assert.ok(couponsPage.includes(field), `missing ${field}`)
  }
})

test('mobile coupons page redeems/voids manually and is read-only after expiry', () => {
  assert.match(couponsPage, /redeemMerchantCoupon\(coupon\.id, \{ remark: '商家手动核销' \}\)/)
  assert.match(couponsPage, /voidMerchantCoupon\(coupon\.id, \{ remark: '商家手动作废' \}\)/)
  assert.match(couponsPage, /canActOnMerchantCoupon\(coupon, actions\.coupons\.redeem \|\| actions\.coupons\.voidCoupon\)/)
  assert.match(couponsPage, /merchantMobileActionVisibility\(merchantMobileRole\(window\.localStorage\), subscriptionState\.value\)/)
  assert.match(couponsPage, /subscriptionState === 'expired'/)
  assert.match(couponsPage, /订阅已到期，当前只读查看奖励券/)
})

test('mobile coupons page has no fake create/edit or legacy coupon-template fields', () => {
  assert.doesNotMatch(
    couponsPage,
    /创建优惠券|编辑优惠券|showAddCoupon|editCoupon|saveCoupon|couponForm|start_time|end_time|used_count|is_void|coupon\.stock|coupon\.name|status === 'active'|status === 'disabled'|'pending'/
  )
})
