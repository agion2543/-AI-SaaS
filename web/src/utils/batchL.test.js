import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { canRejectPaymentMark, paymentMarkRejectReasonLabel, PAYMENT_MARK_REJECT_REASONS } from './merchantConfirmPayment.js'
import { merchantMobileActionVisibility } from './merchantStaff.js'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')

test('batch L: reject payment mark only for payment_confirming unpaid positive orders', () => {
  assert.equal(canRejectPaymentMark({ status: 'payment_confirming', total_amount: 2800 }), true)
  assert.equal(canRejectPaymentMark({ status: 'payment_confirming', total_amount: 2800, paid_at: '2026-12-27T10:00:00+08:00' }), false)
  assert.equal(canRejectPaymentMark({ status: 'pending', total_amount: 2800 }), false)
  assert.equal(canRejectPaymentMark({ status: 'payment_confirming', total_amount: 0 }), false)
  assert.equal(canRejectPaymentMark(null), false)
  assert.deepEqual(PAYMENT_MARK_REJECT_REASONS.map((item) => item.code),
    ['not_received', 'amount_mismatch', 'wrong_account', 'other'])
  assert.match(paymentMarkRejectReasonLabel('not_received'), /未查到/)
})

test('batch L: expired merchant keeps in-flight order actions only', () => {
  for (const role of ['merchant_admin', 'merchant_staff']) {
    const actions = merchantMobileActionVisibility(role, 'expired')
    assert.equal(actions.canWrite, false, role)
    assert.equal(actions.canHandleInFlight, true, role)
    assert.equal(actions.orders.confirmPayment, true, role)
    assert.equal(actions.orders.rejectPaymentMark, true, role)
    assert.equal(actions.orders.accept, true, role)
    assert.equal(actions.orders.complete, true, role)
    assert.equal(actions.orders.reject, false, role)
  }
  assert.equal(merchantMobileActionVisibility('merchant_admin', 'expired').orders.refund, true)
  assert.equal(merchantMobileActionVisibility('merchant_staff', 'expired').orders.refund, false)
  for (const state of ['paused', 'pending', 'unknown', 'error']) {
    assert.equal(merchantMobileActionVisibility('merchant_admin', state).orders.confirmPayment, false, state)
  }
})

test('batch L: mobile subscription order uses the create response and guards double taps', () => {
  const page = read('../mobile/merchant/MerchantSubscription.vue')
  assert.match(page, /const response = await createMerchantSubscriptionOrder/)
  assert.doesNotMatch(page, /const response = recordMerchantAnalyticsEvent/)
  assert.match(page, /payingPlanId\.value !== null/)
  assert.match(page, /fetchMerchantSubscriptionOrders/)
  assert.match(page, /订阅订单与凭证/)
})

test('batch L: reject dialog and customer rejection copy never claim a refund', () => {
  const dialog = read('../mobile/merchant/PaymentMarkRejectDialog.vue')
  assert.match(dialog, /未核实到账，退回核对/)
  assert.match(dialog, /不是退款/)
  assert.match(dialog, /rejectMerchantOrderPaymentMark/)
  const customer = read('../mobile/customer/CustomerOrderStatus.vue')
  assert.match(customer, /payment_mark_rejection/)
  assert.match(customer, /这不是退款/)
  assert.match(customer, /account_type === 'personal'/)
  assert.match(customer, /付款前请核对收款人/)
})

test('batch L: payment config pages declare account type with personal-code risk copy', () => {
  for (const path of ['../mobile/merchant/MerchantQuickOnboarding.vue', '../views/merchants/MerchantPaymentSettingsView.vue']) {
    const page = read(path)
    assert.match(page, /account_type/, path)
    assert.match(page, /个人收款码/, path)
    assert.match(page, /商户收款码/, path)
    assert.match(page, /非面对面经营收款/, path)
  }
})

test('batch L: admin confirm requires evidence fields', () => {
  const composable = read('../views/orders/subscription-revenue/useSubscriptionRevenue.js')
  assert.match(composable, /evidence_note: form\.evidence_note\.trim\(\)/)
  assert.match(composable, /actual_amount_cents: actualAmountCents/)
  assert.match(composable, /paid_at: new Date\(form\.paid_at\)\.toISOString\(\)/)
  assert.doesNotMatch(composable, /remark: '订阅营收页确认到账' \}\)/)
})
