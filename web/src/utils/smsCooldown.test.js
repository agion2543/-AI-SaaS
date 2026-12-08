import assert from 'node:assert/strict'
import test from 'node:test'
import { SMS_COOLDOWN_SECONDS, smsCooldownFromError, smsRetryAfterSeconds } from './smsCooldown.js'

test('sms cooldown is unified at 60 seconds', () => {
  assert.equal(SMS_COOLDOWN_SECONDS, 60)
  assert.equal(smsRetryAfterSeconds({ data: { retry_after_seconds: 60 } }), 60)
  assert.equal(smsRetryAfterSeconds(null), 60)
})

test('rate-limited send still enters countdown', () => {
  assert.equal(smsCooldownFromError({ response: { data: { message: '验证码发送过于频繁，请稍后再试' } } }), 60)
  assert.equal(smsCooldownFromError(new Error('network')), 0)
})
