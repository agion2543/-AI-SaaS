import test from 'node:test'; import assert from 'node:assert'; import fs from 'node:fs'
test('mobile auth and subscription use brand blue, no off-brand purple/teal gradients', () => {
  for (const f of ['MerchantLogin.vue','MerchantRegister.vue','MerchantSubscription.vue']) {
    const s = fs.readFileSync(new URL('./'+f, import.meta.url), 'utf8')
    assert.ok(!/#667eea|#764ba2|#168c88/i.test(s), f)
  }
})
