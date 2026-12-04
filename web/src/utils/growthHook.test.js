import assert from 'node:assert/strict'
import test from 'node:test'
import { growthHookFromDiagnostics, hookDismissedRecently, paymentConfigStatus } from './growthHook.js'
test('hook prioritizes dormant count without identities', () => {
  const hook = growthHookFromDiagnostics({ dormant_customer_count: 3, accumulated_customer_count: 9 })
  assert.equal(hook.source, 'dormant_customers'); assert.match(hook.title, /3 位/)
})
test('dismissal lasts seven days', () => {
  const storage = { getItem: () => '1000' }
  assert.equal(hookDismissedRecently(storage, 'x', 1000 + 6 * 864e5), true)
  assert.equal(hookDismissedRecently(storage, 'x', 1000 + 8 * 864e5), false)
})
test('payment states are explicit', () => {
  assert.equal(paymentConfigStatus({}).key, 'missing')
  assert.equal(paymentConfigStatus({ id: 1, wechat_qr_code: 'x', audit_status: 'pending' }).key, 'pending')
  assert.equal(paymentConfigStatus({ id: 1, wechat_qr_code: 'x', audit_status: 'approved', status: 'enabled' }).key, 'enabled')
  assert.equal(paymentConfigStatus({ id: 1, wechat_qr_code: 'x', audit_status: 'rejected' }).key, 'rejected')
})
