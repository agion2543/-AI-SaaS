import assert from 'node:assert/strict'
import test from 'node:test'
import { growthHookFromDiagnostics, hookDismissedRecently, paymentConfigStatus, renewalHookFromMerchant } from './growthHook.js'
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
test('hook thresholds use only real aggregate counts', () => {
  assert.equal(growthHookFromDiagnostics({ dormant_customer_count: 0, accumulated_customer_count: 0, recent_30d_order_count: 9 }), null)
  assert.equal(growthHookFromDiagnostics({ accumulated_customer_count: 4 }), null)
  assert.equal(growthHookFromDiagnostics({ accumulated_customer_count: 5 }).source, 'accumulated_customers')
  assert.equal(growthHookFromDiagnostics({ product_issue_count: 2 }).source, 'product_issue')
  assert.equal(growthHookFromDiagnostics({ history_order_count: 3 }).source, 'history')
  assert.equal(growthHookFromDiagnostics({ recent_30d_order_count: 10 }).source, 'recent_orders')
  assert.doesNotMatch(growthHookFromDiagnostics({ dormant_customer_count: 2 }).text, /损失|流失金额|预计/)
})

test('renewal hook stages and expired readonly', () => {
  const now = Date.parse('2026-12-08T00:00:00+08:00')
  const at = (days) => ({ subscription_status: 'active', subscription_expire_at: new Date(now + days * 864e5).toISOString() })
  assert.equal(renewalHookFromMerchant(at(15), now), null)
  assert.equal(renewalHookFromMerchant(at(14), now).source, 'renewal_14d')
  assert.equal(renewalHookFromMerchant(at(7), now).source, 'renewal_7d')
  assert.equal(renewalHookFromMerchant(at(3), now).source, 'renewal_3d')
  assert.equal(renewalHookFromMerchant(at(1), now).source, 'renewal_1d')
  assert.match(renewalHookFromMerchant(at(-1), now).text, /只读|查看/)
  assert.equal(renewalHookFromMerchant({ subscription_status: 'free' }, now), null)
})
