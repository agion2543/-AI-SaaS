import test from 'node:test'; import assert from 'node:assert'; import fs from 'node:fs'
test('mobile auth and subscription use brand blue, no off-brand purple/teal gradients', () => {
  for (const f of ['MerchantLogin.vue','MerchantRegister.vue','MerchantSubscription.vue']) {
    const s = fs.readFileSync(new URL('./'+f, import.meta.url), 'utf8')
    assert.ok(!/#667eea|#764ba2|#168c88/i.test(s), f)
  }
})
test('mobile group-buy and subscription accents use brand blue, 12px no-shadow panels', () => {
  const gb = fs.readFileSync(new URL('./MerchantGroupBuy.vue', import.meta.url), 'utf8')
  assert.ok(!/#145966|#168f86|#168f8c|#a9e7dd/i.test(gb), 'group-buy teal remnant')
  assert.ok(!/border-radius: (16|20)px/.test(gb), 'group-buy oversized radius')
  assert.ok(!/box-shadow: 0/.test(gb), 'group-buy panel shadow')
  const sub = fs.readFileSync(new URL('./MerchantSubscription.vue', import.meta.url), 'utf8')
  assert.ok(!/#32716b|#32716b|#15776f|#bbded7/i.test(sub), 'subscription teal remnant')
})
test('mobile finance coupons use 12px no-shadow panels (mine moved to 2.0 reference layout in batch J)', () => {
  for (const f of ['MerchantFinance.vue','MerchantCoupons.vue']) {
    const s = fs.readFileSync(new URL('./'+f, import.meta.url), 'utf8')
    assert.ok(!/border-radius: (13|16)px/.test(s), f+' oversized radius')
    assert.ok(!/box-shadow: 0/.test(s), f+' panel shadow')
  }
})
