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

import { smsCountdownDeadline, smsCountdownRemaining } from './smsCooldown.js'
import { readFileSync } from 'node:fs'

test('countdown follows wall clock after background suspension', () => {
  const start = 1_000_000
  const deadline = smsCountdownDeadline(60, start)
  assert.equal(smsCountdownRemaining(deadline, start), 60)
  assert.equal(smsCountdownRemaining(deadline, start + 5_000), 55)
  // Returning after a minute in another app: already resendable.
  assert.equal(smsCountdownRemaining(deadline, start + 61_000), 0)
  assert.equal(smsCountdownRemaining(0, start), 0)
})

test('merchant login/register use deadline countdown, not tick decrement', () => {
  for (const rel of ['../mobile/merchant/MerchantLogin.vue', '../mobile/merchant/MerchantRegister.vue']) {
    const src = readFileSync(new URL(rel, import.meta.url), 'utf8')
    assert.ok(src.includes('useSmsCountdown'), rel)
    assert.doesNotMatch(src, /[Cc]ountdown\.value--/)
  }
  const composable = readFileSync(new URL('./useSmsCountdown.js', import.meta.url), 'utf8')
  assert.ok(composable.includes('visibilitychange'))
  assert.ok(composable.includes('smsCountdownRemaining'))
})
