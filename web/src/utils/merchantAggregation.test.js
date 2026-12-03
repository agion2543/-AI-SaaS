import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { normalizeMerchantFinanceSummary, promotionEffectMap } from './merchantAggregation.js'

test('finance summary normalization keeps backend totals and fills missing fields', () => {
  const summary = normalizeMerchantFinanceSummary({ paid_amount: 10000, refund_amount: 2000, net_amount: 8000 })
  assert.equal(summary.paid_amount, 10000)
  assert.equal(summary.net_amount, 8000)
  assert.equal(summary.exception_count, 0)
})

test('promotion effect map uses backend grouped rows', () => {
  const map = promotionEffectMap([{ promotion_id: 7, order_count: 2, paid_count: 1, discount_amount: 1500, revenue_amount: 10000 }])
  assert.deepEqual(map[7], { order_count: 2, paid_count: 1, discount_amount: 1500, revenue_amount: 10000 })
})

test('finance and promotion pages no longer aggregate all orders in the browser', () => {
  for (const path of [
    '../views/merchants/MerchantFinanceView.vue',
    '../views/merchants/MerchantPromotionsView.vue',
    '../mobile/merchant/MerchantFinance.vue'
  ]) {
    const source = readFileSync(new URL(path, import.meta.url), 'utf8')
    assert.doesNotMatch(source, /fetchAllMerchantOrders/)
  }
})
