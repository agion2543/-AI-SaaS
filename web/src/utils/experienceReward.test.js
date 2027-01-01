import { test } from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { rewardStatusLabel, loadPendingClaim, savePendingClaim, clearPendingClaim, isDeterministicFailure } from './experienceReward.js'

const mem = () => { const m = new Map(); return { getItem: k => m.get(k) ?? null, setItem: (k, v) => m.set(k, v), removeItem: k => m.delete(k) } }

test('status labels distinguish manual confirm from auto redeem', () => {
  assert.equal(rewardStatusLabel('pending'), '待商家交付')
  assert.equal(rewardStatusLabel('completed'), '商家已确认交付')
  assert.equal(rewardStatusLabel('expired'), '已过期')
})
test('pending claim survives reload and clears on definite result', () => {
  const s = mem()
  savePendingClaim(3, { reward_id: 1, idempotency_key: 'k1', phone: '13800000000' }, s)
  assert.equal(loadPendingClaim(3, s).idempotency_key, 'k1')
  assert.equal(loadPendingClaim(4, s), null)
  clearPendingClaim(3, s)
  assert.equal(loadPendingClaim(3, s), null)
})
test('only deterministic 4xx clears pending; timeout/5xx keeps original key', () => {
  assert.equal(isDeterministicFailure({ response: { status: 409 } }), true)
  assert.equal(isDeterministicFailure({ response: { status: 503 } }), false)
  assert.equal(isDeterministicFailure({ code: 'ECONNABORTED' }), false)
  assert.equal(isDeterministicFailure({ response: { status: 429 } }), false)
})
test('customer component reuses original key and never logs token/phone', () => {
  const src = readFileSync(new URL('../components/ExperienceRewardCustomer.vue', import.meta.url), 'utf8')
  assert.match(src, /loadPendingClaim/)
  assert.doesNotMatch(src, /console\.(log|info|warn|error)/)
  assert.doesNotMatch(src, /好评|五星|关注.*奖励/)
})
test('merchant component confirms before confirm/reject and labels manual delivery', () => {
  const src = readFileSync(new URL('../components/ExperienceRewardMerchant.vue', import.meta.url), 'utf8')
  assert.match(src, /手动确认/)
  assert.match(src, /window\.confirm/)
  assert.doesNotMatch(src, /自动核销成功|已自动核销/)
})
