import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  normalizeMerchantFinanceMonthly,
  normalizeMerchantFinanceSummary,
  promotionEffectMap
} from './merchantAggregation.js'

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

test('monthly finance normalization uses MerchantFinanceMonthly backend fields', () => {
  const monthly = normalizeMerchantFinanceMonthly({
    month: '2026-12',
    month_orders: 12,
    paid_count: 10,
    paid_amount: 123450,
    avg_paid_order_amount: 12345,
    refund_amount: 2000,
    merchant_confirmed_amount: 0,
    channel_verified_amount: null,
    unverified_amount: 0,
    manual_refund_amount: 0,
    channel_refund_amount: null,
    unverified_refund_amount: 0,
    net_amount: 0,
    completed_count: 8,
    refunded_order_count: 1,
    refund_rate_percent: 8.333333333333334,
    daily: [
      { day: '18', orders: 2, revenue: 30000 },
      { day: '19', orders: 0, revenue: 0 }
    ]
  })
  assert.deepEqual(monthly, {
    month: '2026-12',
    month_orders: 12,
    paid_count: 10,
    paid_amount: 123450,
    avg_paid_order_amount: 12345,
    refund_amount: 2000,
    merchant_confirmed_amount: 0,
    channel_verified_amount: null,
    unverified_amount: 0,
    manual_refund_amount: 0,
    channel_refund_amount: null,
    unverified_refund_amount: 0,
    net_amount: 0,
    completed_count: 8,
    refunded_order_count: 1,
    refund_rate_percent: 8.333333333333334,
    daily: [
      { day: '18', orders: 2, revenue: 30000 },
      { day: '19', orders: 0, revenue: 0 }
    ]
  })
})

test('monthly finance normalization fills missing backend fields with zeros', () => {
  assert.deepEqual(normalizeMerchantFinanceMonthly(undefined), {
    month: '',
    month_orders: 0,
    paid_count: 0,
    paid_amount: 0,
    avg_paid_order_amount: 0,
    refund_amount: 0,
    merchant_confirmed_amount: 0,
    channel_verified_amount: null,
    unverified_amount: 0,
    manual_refund_amount: 0,
    channel_refund_amount: null,
    unverified_refund_amount: 0,
    net_amount: 0,
    completed_count: 0,
    refunded_order_count: 0,
    refund_rate_percent: 0,
    daily: []
  })
})

test('mobile finance page binds backend monthly fields, not legacy aliases', () => {
  const source = readFileSync(new URL('../mobile/merchant/MerchantFinance.vue', import.meta.url), 'utf8')
  assert.match(source, /normalizeMerchantFinanceMonthly\(res\.data\?\.summary\)/)
  for (const field of [
    'month_orders',
    'paid_count',
    'paid_amount',
    'avg_paid_order_amount',
    'refund_amount',
    'completed_count',
    'refunded_order_count',
    'refund_rate_percent'
  ]) {
    assert.ok(source.includes(`monthly.value.${field}`), `missing monthly.value.${field}`)
  }
  assert.match(source, /day\.orders/)
  assert.match(source, /day\.day/)
  assert.doesNotMatch(source, /avg_paid_amount|refund_order_rate_percent|item\.date|item\.paid_count|item\.paid_amount/)
})
