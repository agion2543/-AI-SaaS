import test from 'node:test'; import assert from 'node:assert'; import fs from 'node:fs'
test('admin refund pages use Chinese eyebrow and 12px no-shadow panels', () => {
  for (const f of ['RefundReviewView.vue', 'RefundReconciliationView.vue']) {
    const s = fs.readFileSync(new URL('./' + f, import.meta.url), 'utf8')
    assert.ok(!/PLATFORM FINANCE/.test(s), f + ' English eyebrow')
    assert.ok(!/border-radius: ?(13|15)px/.test(s), f + ' oversized radius')
    assert.ok(!/box-shadow: ?0/.test(s), f + ' panel shadow')
  }
  const r = fs.readFileSync(new URL('../system/AdminAccessRestrictedView.vue', import.meta.url), 'utf8')
  assert.ok(!/border-radius: ?20px/.test(r), 'restricted oversized radius')
  assert.ok(!/box-shadow: ?0/.test(r), 'restricted panel shadow')
})
