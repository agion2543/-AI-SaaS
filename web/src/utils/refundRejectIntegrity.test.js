import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const read = (p) => readFileSync(new URL(p, import.meta.url), 'utf8')
const orders = read('../mobile/merchant/MerchantOrders.vue')
const detail = read('../mobile/merchant/MerchantOrderDetail.vue')
const home = read('../mobile/merchant/MerchantHome.vue')
const modules = read('../api/modules.js')

test('reject-refund no longer maps onto close order', () => {
  for (const src of [orders, detail]) {
    assert.doesNotMatch(src, /已拒绝退款/)
    assert.doesNotMatch(src, /name="reject">拒绝退款/)
    assert.match(src, /拒绝退款暂不可用/)
  }
})

test('reject order sends action and reason for audit', () => {
  for (const src of [orders, detail, home]) {
    assert.match(src, /action: 'reject', reason: rejectReason\.value\.trim\(\)/)
  }
  assert.match(modules, /closeMerchantOrder = \(id, payload\)/)
})
