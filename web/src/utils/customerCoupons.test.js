import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { bestUsableCoupon, couponAvailability, decorateCoupons } from './customerCoupons.js'

const now = Date.parse('2026-12-04T12:00:00Z')

test('coupon availability explains threshold, validity and status', () => {
  assert.deepEqual(couponAvailability({ status: 'unused', threshold: 3000 }, 2500, now), {
    usable: false, reason: '还差 ¥5.00 达到使用门槛'
  })
  assert.equal(couponAvailability({ status: 'used' }, 5000, now).reason, '已使用')
  assert.deepEqual(couponAvailability({ status: 'locked' }, 5000, now), { usable: false, reason: '已被未付款订单占用' })
  assert.equal(couponAvailability({ status: 'unused', valid_from: '2026-12-05T00:00:00Z' }, 5000, now).reason, '尚未生效')
  assert.equal(couponAvailability({ status: 'unused', valid_to: '2026-12-03T00:00:00Z' }, 5000, now).reason, '已过期')
  const decorated = decorateCoupons([
    { coupon_no: 'A', status: 'unused', amount: 300, threshold: 0 },
    { coupon_no: 'B', status: 'unused', amount: 500, threshold: 3000 }
  ], 3500, now)
  assert.equal(bestUsableCoupon(decorated).coupon_no, 'B')
})

test('coupon panel auto-queries at 11 digits and keeps phone optional', async () => {
  const [panel, store, cart, confirm] = await Promise.all([
    readFile(new URL('../mobile/customer/CustomerCouponPanel.vue', import.meta.url), 'utf8'),
    readFile(new URL('../mobile/customer/CustomerStore.vue', import.meta.url), 'utf8'),
    readFile(new URL('../mobile/customer/CustomerCart.vue', import.meta.url), 'utf8'),
    readFile(new URL('../mobile/customer/CustomerOrderConfirm.vue', import.meta.url), 'utf8')
  ])
  assert.match(panel, /isValidCustomerPhone\(phone\)/)
  assert.match(panel, /setTimeout\(\(\) => queryCoupons\(false\), 350\)/)
  assert.match(panel, /不填也能下单/)
  assert.match(panel, /仅查券不会新建顾客档案/)
  assert.match(store, /本店优惠券/)
  assert.match(cart, /CustomerCouponPanel/)
  assert.match(confirm, /CustomerCouponPanel/)
})

test('merchant mobile orders are compact and detail amounts are ordered', async () => {
  const [list, detail] = await Promise.all([
    readFile(new URL('../mobile/merchant/MerchantOrders.vue', import.meta.url), 'utf8'),
    readFile(new URL('../mobile/merchant/MerchantOrderDetail.vue', import.meta.url), 'utf8')
  ])
  assert.match(list, /class="order-card"/)
  assert.match(list, /核对码/)
  assert.match(list, /orders-tabs/)
  assert.doesNotMatch(list, /订单号: \{\{ order\.order_no/)
  const labels = ['商品小计', 'title="优惠"', '应付金额', 'receiptAmountLabel']
  const positions = labels.map((label) => detail.indexOf(label))
  assert.ok(positions.every((position, index) => position >= 0 && (index === 0 || position > positions[index - 1])))
  assert.match(detail, /maskedCustomerPhone/)
})
