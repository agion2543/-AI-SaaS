import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import {
  isMerchantQrPayableOrder,
  merchantQrPaymentState,
  shouldPromptMerchantQrPaymentReturn,
  truncatedOrderNo
} from './customerOrderPayment.js'

const tablePending = {
  status: 'pending',
  table_no: 1,
  payment_channel: 'merchant_qr',
  total_amount: 3500,
  paid_at: null
}

test('merchant QR is payable only for table checkout or submitted/preparing unpaid orders', () => {
  assert.equal(isMerchantQrPayableOrder(tablePending, 1), true)
  assert.equal(isMerchantQrPayableOrder({ ...tablePending, table_no: 0 }, 1), false)
  assert.equal(isMerchantQrPayableOrder({ status: 'submitted', total_amount: 3500 }, 1), true)
  assert.equal(isMerchantQrPayableOrder({ status: 'preparing', total_amount: 3500 }, 2), true)
  assert.equal(isMerchantQrPayableOrder({ status: 'payment_confirming', total_amount: 3500 }, 1), false)
  assert.equal(isMerchantQrPayableOrder(tablePending, 0), false)
})

test('return prompt requires a prior QR view and a still-payable refreshed order', () => {
  assert.equal(shouldPromptMerchantQrPaymentReturn({ armed: true, order: tablePending, merchantQrCount: 1 }), true)
  assert.equal(shouldPromptMerchantQrPaymentReturn({ armed: false, order: tablePending, merchantQrCount: 1 }), false)
  assert.equal(shouldPromptMerchantQrPaymentReturn({ armed: true, order: { ...tablePending, status: 'payment_confirming' }, merchantQrCount: 1 }), false)
  assert.equal(shouldPromptMerchantQrPaymentReturn({ armed: true, order: tablePending, merchantQrCount: 1, deadlineReached: true }), false)
  assert.equal(shouldPromptMerchantQrPaymentReturn({ armed: true, order: tablePending, merchantQrCount: 1, prompting: true }), false)
})

test('compact order labels truncate long order numbers and distinguish payment states', () => {
  assert.equal(truncatedOrderNo('SORD1162e198c0349e141eff608cba2377c7'), 'SORD1162e1…2377c7')
  assert.equal(merchantQrPaymentState(tablePending), '待付款')
  assert.equal(merchantQrPaymentState({ status: 'submitted', total_amount: 3500 }), '已提交 · 待付款/核对')
  assert.equal(merchantQrPaymentState({ status: 'payment_confirming', total_amount: 3500 }), '待商家核对收款')
  assert.equal(merchantQrPaymentState({ status: 'preparing', total_amount: 3500, paid_at: '2026-12-04T10:00:00Z' }), '商家已确认收款')
})

test('customer order pages stay compact and honest about manual receipt confirmation', async () => {
  const [mobile, pc] = await Promise.all([
    readFile(new URL('../mobile/customer/CustomerOrderStatus.vue', import.meta.url), 'utf8'),
    readFile(new URL('../views/customer/CustomerOrderSuccessView.vue', import.meta.url), 'utf8')
  ])
  for (const source of [mobile, pc]) {
    assert.match(source, /compact-status-bar/)
    assert.match(source, /长按识别/)
    assert.match(source, /我已付款，通知商家核对/)
    assert.match(source, /已完成付款？/)
    assert.match(source, /还没付款/)
    assert.match(source, /visibilitychange/)
    assert.match(source, /pageshow/)
    assert.doesNotMatch(source, /平台已识别到账|自动识别到账|已自动确认收款/)
    assert.doesNotMatch(source, /next-action|action-focus|pay-rescue|status-hero|order-status-card/)
  }
  assert.equal((mobile.match(/我已付款，通知商家核对/g) || []).length, 1)
  assert.equal((pc.match(/我已付款，通知商家核对/g) || []).length, 1)
})
