import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { canConfirmMerchantPayment, canRejectMerchantOrder, canCompleteMerchantOrder, merchantConfirmPaymentDialog, merchantPaymentStatusText } from './merchantConfirmPayment.js'
import { createKeyedSubmitGuard } from './submitGuard.js'
import { merchantMobileActionVisibility } from './merchantStaff.js'

const o = (status, extra={}) => ({ id: 7, order_no: 'SQ202612230007', table_no: 3, table_label: '3号桌', status, total_amount: 2800, paid_at: null, ...extra })
const STATUSES = ['pending','failed','submitted','received','payment_confirming','accepted','preparing','completed','closed']

test('button visibility matrix by status (unpaid, amount>0)', () => {
  const confirm = STATUSES.filter(s=>canConfirmMerchantPayment(o(s)))
  assert.deepEqual(confirm, ['submitted','payment_confirming','accepted','preparing'])
  assert.deepEqual(STATUSES.filter(s=>canRejectMerchantOrder(o(s))), ['submitted'])
  assert.deepEqual(STATUSES.filter(s=>canCompleteMerchantOrder(o(s))), [])
  // paid: complete opens, confirm closes, reject still only submitted
  assert.deepEqual(STATUSES.filter(s=>canCompleteMerchantOrder(o(s,{paid_at:'2026-12-23T01:00:00+08:00'}))), ['accepted','preparing'])
  assert.deepEqual(STATUSES.filter(s=>canConfirmMerchantPayment(o(s,{paid_at:'x'}))), [])
  // zero amount: complete opens, confirm closed
  assert.equal(canCompleteMerchantOrder(o('preparing',{total_amount:0})), true)
  assert.equal(canConfirmMerchantPayment(o('preparing',{total_amount:0})), false)
})

test('received/payment_confirming reject hidden; submitted/preparing confirm shown', () => {
  assert.equal(canRejectMerchantOrder(o('received')), false)
  assert.equal(canRejectMerchantOrder(o('payment_confirming')), false)
  assert.equal(canConfirmMerchantPayment(o('submitted')), true)
  assert.equal(canConfirmMerchantPayment(o('preparing')), true)
})

test('boss vs staff entry differences', () => {
  const boss = merchantMobileActionVisibility('merchant_admin','active')
  const staff = merchantMobileActionVisibility('merchant_staff','active')
  assert.equal(boss.orders.reject, true); assert.equal(staff.orders.reject, false)
  assert.equal(boss.orderDetail.reject, true); assert.equal(staff.orderDetail.reject, false)
  for (const a of [boss, staff]) {
    assert.equal(a.orders.confirmPayment, true); assert.equal(a.orders.accept, true); assert.equal(a.orders.complete, true)
  }
})

test('confirm dialog shows order/table, amount, payment status, mark!=receipt', () => {
  const d = merchantConfirmPaymentDialog(o('payment_confirming'), '¥28.00')
  assert.match(d.message, /SQ202612230007/); assert.match(d.message, /3号桌/)
  assert.match(d.message, /应确认金额：¥28\.00/)
  assert.match(d.message, /顾客已标记付款，商家尚未确认/)
  assert.match(d.message, /顾客标记付款不等于商家确认收到款项/)
  assert.match(d.message, /不代表渠道到账/)
  assert.equal(merchantPaymentStatusText(o('submitted')), '尚未确认收款')
  assert.equal(merchantPaymentStatusText(o('accepted',{paid_at:'x'})), '商家已确认收款')
})

test('cancel confirmation sends no request; confirm sends once despite double click', async () => {
  const guard = createKeyedSubmitGuard({ value: new Set() })
  let requests = 0
  const flow = (confirm) => guard.run(7, async () => {
    try { await confirm() } catch { return }
    requests += 1
  })
  await flow(async () => { throw new Error('cancel') })
  assert.equal(requests, 0)
  let release; const gate = new Promise(r=>release=r)
  const first = flow(async () => { await gate })
  assert.equal(await flow(async () => {}), false)
  release(); await first
  assert.equal(requests, 1)
})

test('same order mutually exclusive, different orders independent, failure releases', async () => {
  const state = { value: new Set() }; const guard = createKeyedSubmitGuard(state)
  let release; const gate = new Promise(r=>release=r)
  const a = guard.run(1, async () => { await gate })
  assert.equal(guard.busy(1), true)
  assert.equal(await guard.run(1, async () => {}), false)
  assert.equal(await guard.run(2, async () => {}), true)
  release(); await a; assert.equal(guard.busy(1), false)
  await assert.rejects(guard.run(1, async () => { throw new Error('x') }))
  assert.equal(guard.busy(1), false)
})

test('pages wire dialog-before-request, reject before-close, failure refresh', () => {
  const pages = ['MerchantHome.vue','MerchantOrders.vue','MerchantOrderDetail.vue'].map(f =>
    readFileSync(new URL(`../mobile/merchant/${f}`, import.meta.url),'utf8'))
  for (const src of pages) {
    assert.match(src, /showConfirmDialog\(merchantConfirmPaymentDialog/)
    assert.ok(src.indexOf('showConfirmDialog(merchantConfirmPaymentDialog') < src.indexOf('confirmMerchantOrderPayment('), 'dialog before API')
    assert.match(src, /:before-close="beforeRejectClose"/)
    assert.match(src, /canRejectMerchantOrder\(order(\.value)?\)/) // UI批4详情页数据驱动动作
    assert.match(src, /createKeyedSubmitGuard/)
    assert.doesNotMatch(src, /\['submitted', 'received', 'payment_confirming'\]\.includes\(order\.status\)"[^>]*>拒单/)
  }
  // empty reject reason blocks submit and keeps dialog (return false)
  for (const src of pages) assert.match(src, /if \(!rejectReason\.value\.trim\(\)\) \{\s+showToast\('请输入拒单原因'\)\s+return false/)
  // failure paths re-fetch
  assert.match(pages[0], /确认收款失败[\s\S]{0,200}await refreshHome\(/)
  assert.match(pages[1], /确认收款失败[\s\S]{0,200}await refreshOrders\(\)/)
  assert.match(pages[2], /catch \(e\) \{\s+showFailToast[\s\S]{0,200}await loadOrder\(\{ silent: true \}\)/)
})
