import test from 'node:test'; import assert from 'node:assert'; import fs from 'node:fs'
test('mobile panels use 12px no-shadow UI V1', () => {
  const files = [
    'merchant/MerchantOrders.vue', 'customer/CustomerCouponPanel.vue',
    'merchant/MerchantQuickOnboarding.vue', 'merchant/MerchantSubscription.vue',
    'merchant/MerchantGroupBuy.vue', '../views/customer/CustomerOrderSuccessView.vue',
  ]
  for (const f of files) {
    const s = fs.readFileSync(new URL('./' + f, import.meta.url), 'utf8')
    assert.ok(!/border-radius: ?1[34]px/.test(s), f + ' oversized panel radius')
    assert.ok(!/#3b6266|#668088|#f0f6f7|#e4ecee/.test(s), f + ' teal residue')
  }
  const orders = fs.readFileSync(new URL('./merchant/MerchantOrders.vue', import.meta.url), 'utf8')
  assert.ok(!/\.order-card \{[^}]*box-shadow: 0/.test(orders), 'order card shadow')
})
