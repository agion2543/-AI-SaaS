import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { canConfirmMerchantPayment, merchantConfirmPaymentHint } from './merchantConfirmPayment.js'
import { merchantMobileActionVisibility } from './merchantStaff.js'

const unpaid = (status, extra = {}) => ({ id: 1, status, total_amount: 2800, paid_at: null, ...extra })

test('accepted unpaid order exposes confirm-payment entry', () => {
  assert.equal(canConfirmMerchantPayment(unpaid('accepted')), true)
  assert.equal(canConfirmMerchantPayment(unpaid('accepted', { table_no: 3, table_label: '3号桌' })), true)
})

test('payment_confirming keeps existing entry', () => {
  assert.equal(canConfirmMerchantPayment(unpaid('payment_confirming')), true)
})

test('submitted and preparing gain confirm entry in H5-2A', () => {
  assert.equal(canConfirmMerchantPayment(unpaid('submitted')), true)
  assert.equal(canConfirmMerchantPayment(unpaid('preparing')), true)
})

test('other statuses never expose the entry', () => {
  for (const status of ['pending', 'received', 'completed', 'closed', 'failed', '', undefined]) {
    assert.equal(canConfirmMerchantPayment(unpaid(status)), false, String(status))
  }
  assert.equal(canConfirmMerchantPayment(null), false)
  assert.equal(canConfirmMerchantPayment(undefined), false)
})

test('already-paid or non-positive amount orders expose no entry', () => {
  assert.equal(canConfirmMerchantPayment(unpaid('accepted', { paid_at: '2026-12-16T10:00:00+08:00' })), false)
  assert.equal(canConfirmMerchantPayment(unpaid('payment_confirming', { paid_at: '2026-12-16T10:00:00+08:00' })), false)
  assert.equal(canConfirmMerchantPayment(unpaid('accepted', { total_amount: 0 })), false)
  assert.equal(canConfirmMerchantPayment(unpaid('accepted', { total_amount: -100 })), false)
  assert.equal(canConfirmMerchantPayment({ status: 'accepted', amount: 1500 }), true)
})

test('hint wording distinguishes accepted from payment_confirming', () => {
  assert.match(merchantConfirmPaymentHint(unpaid('accepted')), /待收款/)
  assert.match(merchantConfirmPaymentHint(unpaid('accepted')), /核实实际到账/)
  assert.match(merchantConfirmPaymentHint(unpaid('payment_confirming')), /顾客已标记付款/)
  assert.match(merchantConfirmPaymentHint(unpaid('payment_confirming')), /不等于实际到账/)
  assert.match(merchantConfirmPaymentHint(unpaid('submitted')), /待收款/)
})

test('staff and admin share confirm-payment permission, unknown states expose none', () => {
  for (const role of ['merchant_admin', 'merchant_staff']) {
    for (const state of ['active', 'free']) {
      const actions = merchantMobileActionVisibility(role, state)
      assert.equal(actions.orders.confirmPayment, true, `${role}/${state}`)
      assert.equal(actions.orderDetail.confirmPayment, true, `${role}/${state}`)
      assert.equal(actions.canWrite, true, `${role}/${state}`)
    }
    // Batch L: expired keeps in-flight confirm; other locked states none.
    const expired = merchantMobileActionVisibility(role, 'expired')
    assert.equal(expired.orders.confirmPayment, true, `${role}/expired`)
    assert.equal(expired.canWrite, false, `${role}/expired`)
    for (const state of ['paused', 'pending', 'unknown', 'error']) {
      const actions = merchantMobileActionVisibility(role, state)
      assert.equal(actions.orders.confirmPayment, false, `${role}/${state}`)
      assert.equal(actions.canWrite, false, `${role}/${state}`)
    }
  }
})

test('all three mobile pages use the shared judgement and original API', () => {
  const pages = {
    list: readFileSync(new URL('../mobile/merchant/MerchantOrders.vue', import.meta.url), 'utf8'),
    detail: readFileSync(new URL('../mobile/merchant/MerchantOrderDetail.vue', import.meta.url), 'utf8'),
    home: readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
  }
  for (const [name, source] of Object.entries(pages)) {
    assert.match(source, /canConfirmMerchantPayment\(order(\.value)?\)/, name) // UI批4详情页数据驱动动作
    assert.match(source, /confirmMerchantOrderPayment/, name)
    assert.doesNotMatch(source, /status === 'payment_confirming'"[^>]*>确认收款/, name)
  }
  const api = readFileSync(new URL('../api/modules.js', import.meta.url), 'utf8')
  assert.match(api, /confirmMerchantOrderPayment = \(id\) => http\.put\(`\/merchant\/orders\/\$\{id\}\/confirm-payment`\)/)
})
