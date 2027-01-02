import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

// H5-1 顾客移动端视觉/流程批次的静态回归：触控、安全区、状态区分与 Z-1 保留。
// 业务逻辑（金额/优惠券/下单）由既有 customer* 测试覆盖，本文件只锁呈现层契约。
const read = (name) => readFile(new URL(`../mobile/customer/${name}`, import.meta.url), 'utf8')
const [store, cart, confirm, status] = await Promise.all([
  read('CustomerStore.vue'), read('CustomerCart.vue'),
  read('CustomerOrderConfirm.vue'), read('CustomerOrderStatus.vue')
])

test('H5-1 quantity steppers meet 44px touch target on store and cart', () => {
  assert.ok(store.includes('button-size="44px"'), 'store stepper 44px')
  assert.ok(cart.includes('button-size="44px"'), 'cart stepper 44px')
  assert.doesNotMatch(cart, /button-size="26px"/)
  assert.match(cart, /\.remove-item \{ min-width: 44px; min-height: 44px;/)
})

test('H5-1 bottom bars respect safe-area on all four pages', () => {
  for (const [name, page] of [['store', store], ['cart', cart], ['confirm', confirm], ['status', status]]) {
    assert.ok(page.includes('env(safe-area-inset-bottom)'), `${name} safe-area`)
  }
})

test('H5-1 confirm folds coupon panel without breaking auto query, keyboard lifts submit bar', () => {
  assert.ok(confirm.includes('coupon-collapse'))
  // lazy-render off keeps saved-phone auto coupon query behaviour from before the fold.
  assert.ok(confirm.includes(':lazy-render="false"'))
  assert.ok(confirm.includes('CustomerCouponPanel'))
  assert.ok(confirm.includes('visualViewport'))
  assert.ok(confirm.includes('bottom: var(--kb-offset, 0px)'))
  assert.ok(confirm.includes('scrollFieldIntoView'))
})

test('H5-1 loading/error/empty states are distinct on cart, confirm and status', () => {
  assert.ok(cart.includes('loadError') && cart.includes('购物车加载失败') && cart.includes('购物车是空的'))
  assert.ok(confirm.includes('loadError') && confirm.includes('订单信息加载失败') && confirm.includes('购物车是空的'))
  assert.ok(status.includes('loadError') && status.includes('订单加载失败') && status.includes('订单不存在或链接已失效'))
})

test('H5-1 status page separates customer mark, merchant confirmation and channel arrival', () => {
  assert.ok(status.includes('顾客标记付款'))
  assert.ok(status.includes('商家人工确认'))
  assert.ok(status.includes('渠道到账 · 平台不自动认定'))
  // Never claim channel arrival from a customer mark or merchant confirmation.
  assert.doesNotMatch(status, /已到账|到账成功|付款成功/)
})

test('after-sales is only a small bottom entry to contact the merchant, no refund form', () => {
  assert.ok(!status.includes('需要退款？'))
  assert.ok(!status.includes('class="refund-request"'))
  assert.ok(status.indexOf('after-sales-entry') > status.indexOf('detail-collapse'))
  assert.ok(status.indexOf('after-sales-entry') > status.indexOf('分享本次消费体验'))
  assert.match(status, /<button v-if="refundRequest\.can_request"[^>]*@click="openAfterSalesContact">申请售后<\/button>/)
  assert.match(status, /\.after-sales-entry\{[^}]*font-size:12px/)
  // No customer refund-request form/submission; contact merchant by phone/WeChat only.
  assert.ok(!status.includes('requestCustomerRefund'))
  assert.ok(!status.includes('title="申请退款"'))
  assert.ok(!status.includes('showRefundRequest'))
  assert.ok(status.includes('title="联系商家处理售后"'))
  assert.ok(status.includes('tel:${contactPhone}'))
  assert.ok(status.includes('fetchPublicExperienceShare'))
  assert.ok(status.includes('复制微信号'))
  assert.ok(status.includes('由商家确认后线下或按原付款方式处理'))
})

test('H5-1 keeps Z-1 partner feedback wiring unchanged', () => {
  assert.ok(status.includes('showPartnerFeedbackEntry'))
  assert.ok(status.includes('VITE_PARTNER_FEEDBACK_URL'))
  assert.ok(status.includes('分享本次消费体验'))
  assert.ok(status.includes('partnerFeedbackNavigating'))
  assert.ok(status.includes('window.location.href = url'))
})
