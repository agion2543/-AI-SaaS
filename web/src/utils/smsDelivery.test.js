import assert from 'node:assert/strict'
import test from 'node:test'
import { smsSentMessage } from './smsDelivery.js'

test('dev_fixed delivery mentions the fixed acceptance code', () => {
  assert.match(smsSentMessage({ data: { delivery: 'dev_fixed' } }), /123456/)
})

test('hosted sms delivery never mentions the fixed code', () => {
  const message = smsSentMessage({ data: { delivery: 'sms' } })
  assert.match(message, /查收短信/)
  assert.doesNotMatch(message, /123456/)
})

test('missing delivery falls back to neutral sms copy', () => {
  assert.doesNotMatch(smsSentMessage(null), /123456/)
})
