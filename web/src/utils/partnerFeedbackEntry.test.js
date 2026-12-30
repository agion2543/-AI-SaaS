import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import {
  buildPartnerFeedbackUrl,
  createPartnerFeedbackNavigator,
  orderPaymentSatisfied,
  resolvePartnerFeedbackUrl,
  shouldShowPartnerFeedbackEntry,
  shouldShowPartnerEntryWithLocal
} from './partnerFeedbackEntry.js'

// Placeholder only for local logic tests; not a real partner address and
// never shipped as configuration.
const TEST_URL = 'https://example.invalid/feedback'
const paidCompleted = { status: 'completed', total_amount: 3500, paid_at: '2026-12-22T10:00:00Z' }

test('entry shows only for completed orders with payment satisfied', () => {
  assert.equal(shouldShowPartnerFeedbackEntry(paidCompleted, TEST_URL), true)
  assert.equal(shouldShowPartnerFeedbackEntry({ ...paidCompleted, paid_at: null }, TEST_URL), false)
})

test('non-completed statuses never show the entry, even when paid', () => {
  for (const status of ['pending', 'submitted', 'preparing', 'payment_confirming', 'paid', 'received', 'accepted', 'ready', 'failed', 'cancelled', 'closed', 'refunded']) {
    assert.equal(
      shouldShowPartnerFeedbackEntry({ status, total_amount: 3500, paid_at: '2026-12-22T10:00:00Z' }, TEST_URL),
      false,
      status
    )
  }
})

test('zero-amount completed orders follow the existing payment-satisfied rule', () => {
  assert.equal(orderPaymentSatisfied({ total_amount: 0, paid_at: null }), true)
  assert.equal(shouldShowPartnerFeedbackEntry({ status: 'completed', total_amount: 0, paid_at: null }, TEST_URL), true)
  assert.equal(orderPaymentSatisfied({ total_amount: 1, paid_at: null }), false)
  assert.equal(orderPaymentSatisfied({ paid_at: null }), false)
  assert.equal(orderPaymentSatisfied(null), false)
})

test('unconfigured or invalid URL keeps the entry hidden', () => {
  for (const raw of ['', '   ', null, undefined, 'not-a-url', 'javascript:alert(1)', 'ftp://example.invalid/x', 'https://user:pass@example.invalid/x']) {
    assert.equal(resolvePartnerFeedbackUrl(raw), '', String(raw))
    assert.equal(shouldShowPartnerFeedbackEntry(paidCompleted, raw), false, String(raw))
  }
  assert.equal(resolvePartnerFeedbackUrl(` ${TEST_URL} `), TEST_URL)
})

test('jump carries only the one-time ticket, rapid clicks navigate once', () => {
  const navigated = []
  const navigator = createPartnerFeedbackNavigator({ url: TEST_URL, navigate: (url) => navigated.push(url) })
  assert.equal(navigator.open('ticket-abc', 1000), true)
  assert.equal(navigator.open('ticket-abc', 1100), false)
  assert.deepEqual(navigated, [`${TEST_URL}?ticket=ticket-abc`])
  assert.equal(buildPartnerFeedbackUrl(TEST_URL, ''), '')
  assert.equal(buildPartnerFeedbackUrl('', 'ticket-abc'), '')
  assert.doesNotMatch(navigated[0], /order|phone|access_token/)
})

test('navigator without a valid URL never navigates', () => {
  const navigated = []
  const navigator = createPartnerFeedbackNavigator({ url: '', navigate: (url) => navigated.push(url) })
  assert.equal(navigator.open('ticket-abc', 1000), false)
  assert.deepEqual(navigated, [])
})

test('order status page wires the entry without leaking order credentials', async () => {
  const source = await readFile(new URL('../mobile/customer/CustomerOrderStatus.vue', import.meta.url), 'utf8')
  assert.match(source, /分享本次消费体验/)
  assert.match(source, /VITE_PARTNER_FEEDBACK_URL/)
  assert.match(source, /shouldShowPartnerFeedbackEntry\(order\.value, partnerFeedbackUrl\)/)
  assert.match(source, /window\.location\.href = url/)
  // The partner jump must not carry order identifiers or credentials.
  const entryStart = source.indexOf('<section v-if="showPartnerFeedbackEntry"')
  const entryBlock = source.slice(entryStart, source.indexOf('</section>', entryStart))
  assert.doesNotMatch(entryBlock, /access_token|order_no|phone/)
})

test('partner card hidden when self-built share enabled, shown when not', () => {
  // Enabled: only the self-built card shows.
  assert.equal(shouldShowPartnerEntryWithLocal(true, true, true), false)
  // Not enabled: partner card remains.
  assert.equal(shouldShowPartnerEntryWithLocal(true, true, false), true)
  // Availability unknown while local entry may appear: no flash of both.
  assert.equal(shouldShowPartnerEntryWithLocal(true, true, null), false)
  // Local entry cannot appear (e.g. no items): partner logic unchanged.
  assert.equal(shouldShowPartnerEntryWithLocal(true, false, true), true)
  assert.equal(shouldShowPartnerEntryWithLocal(false, true, false), false)
})
