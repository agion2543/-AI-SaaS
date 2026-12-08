import test from 'node:test'; import assert from 'node:assert'; import fs from 'node:fs'
test('merchant AI and onboarding panels use 12px UI V1 radius', () => {
  for (const f of ['MerchantAIView.vue', 'MerchantQuickOnboardingView.vue']) {
    const s = fs.readFileSync(new URL('./' + f, import.meta.url), 'utf8')
    assert.ok(!/border-radius: ?(14|16)px/.test(s), f + ' oversized radius')
    assert.ok(!/box-shadow: ?0/.test(s), f + ' panel shadow')
  }
})
