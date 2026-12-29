import assert from 'node:assert/strict'
import test from 'node:test'
import {
  MERCHANT_ORDER_ALERT_HIDDEN_POLL_MS,
  MERCHANT_ORDER_ALERT_FAILURE_RETRY_MS,
  MERCHANT_ORDER_ALERT_VISIBLE_POLL_MS,
  extractMerchantOrderAlertSummary,
  findNewMerchantOrderSoundAlerts,
  merchantOrderAlertBadgeText,
  merchantOrderAlertPollDelay,
  merchantOrderAlertRetryDelay,
  merchantOrderAlertSummaryText,
  normalizeMerchantOrderAlertSummary,
  readMerchantOrderAlertSoundPreference,
  shouldPollMerchantOrderAlerts,
  writeMerchantOrderAlertSoundPreference
} from './merchantOrderAlerts.js'

test('normalizes counts and badge copy without inventing pending payment work', () => {
  const summary = normalizeMerchantOrderAlertSummary({
    summary: {
      total: 3,
      payment_confirmation: 1,
      acceptance: 2,
      fulfillment: 0,
      alerts: [{ id: 9, status: 'received', category: 'acceptance' }]
    }
  })
  assert.equal(summary.total, 3)
  assert.equal(summary.latest.id, 9)
  assert.equal(merchantOrderAlertBadgeText(0), '')
  assert.equal(merchantOrderAlertBadgeText(3), '3')
  assert.equal(merchantOrderAlertBadgeText(120), '99+')
  assert.match(merchantOrderAlertSummaryText(summary), /待核对收款 1 单，待接单 2 单/)
  assert.doesNotMatch(merchantOrderAlertSummaryText(summary), /已收款/)
})

test('expired summary copy says readonly and cannot process', () => {
  const text = merchantOrderAlertSummaryText(
    { total: 1, payment_confirmation: 1, acceptance: 0, fulfillment: 0 },
    { expired: true }
  )
  assert.match(text, /只读提醒/)
  assert.match(text, /不能处理/)
})

test('sound dedupe uses order id plus status and allows payment-confirming to acceptance transition', () => {
  const first = [{ id: 1, status: 'payment_confirming', category: 'payment_confirmation' }]
  assert.deepEqual(
    findNewMerchantOrderSoundAlerts(new Set(), new Set(), first, { initialized: false }),
    []
  )
  assert.deepEqual(
    findNewMerchantOrderSoundAlerts(new Set(['1:payment_confirming']), new Set(['1']), first),
    []
  )
  const transitioned = [{ id: 1, status: 'received', category: 'acceptance' }]
  assert.equal(
    findNewMerchantOrderSoundAlerts(new Set(['1:payment_confirming']), new Set(['1']), transitioned).length,
    1
  )
})

test('fulfillment sounds only when the order first appears there', () => {
  const preparing = [{ id: 2, status: 'preparing', category: 'fulfillment' }]
  assert.equal(findNewMerchantOrderSoundAlerts(new Set(), new Set(), preparing).length, 1)
  assert.deepEqual(
    findNewMerchantOrderSoundAlerts(new Set(['2:received']), new Set(['2']), [
      { id: 2, status: 'accepted', category: 'fulfillment' }
    ]),
    []
  )
})

test('sound preference defaults off and persists on the device', () => {
  const values = new Map()
  const storage = {
    getItem: (key) => values.get(key) || null,
    setItem: (key, value) => values.set(key, value)
  }
  assert.equal(readMerchantOrderAlertSoundPreference(storage), false)
  assert.equal(writeMerchantOrderAlertSoundPreference(storage, true), true)
  assert.equal(readMerchantOrderAlertSoundPreference(storage), true)
  assert.equal(writeMerchantOrderAlertSoundPreference(storage, false), true)
  assert.equal(readMerchantOrderAlertSoundPreference(storage), false)
})

test('polling is restrained and only active or expired merchants poll', () => {
  assert.equal(merchantOrderAlertPollDelay(false), MERCHANT_ORDER_ALERT_VISIBLE_POLL_MS)
  assert.equal(merchantOrderAlertPollDelay(true), MERCHANT_ORDER_ALERT_HIDDEN_POLL_MS)
  assert.equal(shouldPollMerchantOrderAlerts({ hasToken: true, accessState: 'active' }), true)
  assert.equal(shouldPollMerchantOrderAlerts({ hasToken: true, accessState: 'expired' }), true)
  assert.equal(shouldPollMerchantOrderAlerts({ hasToken: true, accessState: 'free' }), true)
  assert.equal(shouldPollMerchantOrderAlerts({ hasToken: true, accessState: 'paused' }), false)
  assert.equal(shouldPollMerchantOrderAlerts({ hasToken: true, accessState: 'active', pendingOnboarding: true }), false)
  assert.equal(shouldPollMerchantOrderAlerts({ hasToken: false, accessState: 'active' }), false)
})

test('failed polling retries sooner and background return listeners are wired', async () => {
  assert.equal(merchantOrderAlertRetryDelay(true, false), MERCHANT_ORDER_ALERT_FAILURE_RETRY_MS)
  assert.equal(merchantOrderAlertRetryDelay(true, true), MERCHANT_ORDER_ALERT_FAILURE_RETRY_MS)
  assert.equal(merchantOrderAlertRetryDelay(false, true), MERCHANT_ORDER_ALERT_HIDDEN_POLL_MS)
  const { readFile } = await import('node:fs/promises')
  const source = await readFile(new URL('./useMerchantOrderAlerts.js', import.meta.url), 'utf8')
  assert.match(source, /addEventListener\('visibilitychange'/)
  assert.match(source, /addEventListener\('pageshow'/)
  assert.match(source, /addEventListener\('online'/)
  assert.match(source, /addEventListener\('focus'/)
})

test('extracts summary from every API envelope nesting (200 must not read as failure)', () => {
  const summary = { total: 2, payment_confirmation: 1, acceptance: 1, fulfillment: 0, generated_at: '2026-12-28T00:00:00Z', alerts: [] }
  for (const payload of [{ code: 0, data: { summary } }, { data: { summary } }, { summary }, { data: summary }, summary]) {
    assert.equal(extractMerchantOrderAlertSummary(payload).total, 2)
    const normalized = normalizeMerchantOrderAlertSummary(payload)
    assert.equal(normalized.total, 2)
    assert.equal(normalized.generated_at, summary.generated_at)
  }
})
