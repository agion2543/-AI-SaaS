import test from 'node:test'
import assert from 'node:assert/strict'
import { formatRedemptionRate, repurchaseIsEmpty, repurchaseTotals } from './repurchaseLoop.js'

test('repurchase totals sum backend segments only', () => {
  const loop = { segments: [
    { current_customers: 3, issued_count: 2, redeemed_count: 1, repeat_customers: 1, order_count: 1, order_amount_cents: 3500, discount_cents: 500 },
    { current_customers: 2, issued_count: 0, redeemed_count: 0, repeat_customers: 0, order_count: 0, order_amount_cents: 0, discount_cents: 0 }
  ] }
  assert.deepEqual(repurchaseTotals(loop), {
    currentCustomers: 5, issuedCount: 2, redeemedCount: 1, repeatCustomers: 1,
    orderCount: 1, orderAmountCents: 3500, discountCents: 500
  })
  assert.equal(repurchaseIsEmpty(loop), false)
})

test('repurchase empty state and null rate stay honest', () => {
  assert.equal(repurchaseIsEmpty(null), true)
  assert.equal(repurchaseIsEmpty({ segments: [{ current_customers: 0, issued_count: 0 }] }), true)
  assert.equal(formatRedemptionRate(null), '—')
  assert.equal(formatRedemptionRate(0.5), '50.0%')
})
