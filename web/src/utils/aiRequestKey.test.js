import { test } from 'node:test'
import assert from 'node:assert/strict'
import { AI_REQUEST_SLOTS_KEY, AI_REQUEST_UNKNOWN_NOTICE, classifyAIRequestOutcome, pendingAIRequestSlots, resumeAIRequest, runAIRequest } from './aiRequestKey.js'

function fakeStorage() {
  const map = new Map()
  return {
    map,
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  }
}
// Mimics Web Locks: exclusive per name; ifAvailable invokes cb(null)
// immediately when held instead of queueing.
function fakeLocks() {
  const held = new Set()
  const queues = new Map()
  return { request(name, opts, cb) {
    if (held.has(name)) {
      if (opts?.ifAvailable) return Promise.resolve().then(() => cb(null))
      return new Promise((resolve, reject) => {
        const q = queues.get(name) || []
        q.push({ cb, resolve, reject })
        queues.set(name, q)
      })
    }
    held.add(name)
    return (async () => {
      try { return await cb({ name, mode: 'exclusive' }) } finally {
        held.delete(name)
        const next = (queues.get(name) || []).shift()
        if (next) this.request(name, {}, next.cb).then(next.resolve, next.reject)
      }
    })()
  } }
}
const locks = fakeLocks()
let seq = 0
const uuid = () => `key-${++seq}`
const errWithCode = (code) => ({ response: { data: { data: { error_code: code } } } })
const slotsOf = (storage) => JSON.parse(storage.map.get(AI_REQUEST_SLOTS_KEY) || '{}')

test('begin persists pending before send, success clears, same params begin gets new key', async () => {
  const storage = fakeStorage()
  const keys = []
  const fn = async (key) => {
    keys.push(key)
    const slots = slotsOf(storage)
    assert.equal(Object.values(slots)[0].state, 'pending')
    assert.equal(Object.values(slots)[0].key, key)
    return 'ok'
  }
  assert.equal(await runAIRequest('e1', { a: 1 }, fn, { storage, uuid, locks }), 'ok')
  assert.deepEqual(slotsOf(storage), {})
  await runAIRequest('e1', { a: 1 }, fn, { storage, uuid, locks })
  assert.notEqual(keys[0], keys[1])
})

test('unknown outcome retained; begin same fingerprint blocked; retry same key; success clears', async () => {
  const storage = fakeStorage()
  const keys = []
  await assert.rejects(runAIRequest('e1', { a: 1 }, async (k) => { keys.push(k); throw errWithCode('ai_rejected') }, { storage, uuid, locks }))
  assert.equal(Object.values(slotsOf(storage))[0].state, 'unknown')
  await assert.rejects(
    runAIRequest('e1', { a: 1 }, async () => 'x', { storage, uuid, locks }),
    (e) => e.code === 'ai_request_result_unknown',
  )
  const res = await runAIRequest('e1', { a: 1 }, async (k) => { keys.push(k); return 'ok' }, { storage, uuid, locks, mode: 'retry' })
  assert.equal(res, 'ok')
  assert.equal(keys[0], keys[1])
  assert.deepEqual(slotsOf(storage), {})
})

test('different fingerprint begin allowed, old unknown retained', async () => {
  const storage = fakeStorage()
  await assert.rejects(runAIRequest('e1', { a: 1 }, async () => { throw new Error('net') }, { storage, uuid, locks }))
  assert.equal(await runAIRequest('e1', { a: 2 }, async () => 'ok', { storage, uuid, locks }), 'ok')
  assert.equal(pendingAIRequestSlots('e1', { storage }).length, 1)
  assert.equal(pendingAIRequestSlots('e1', { storage })[0].state, 'unknown')
})

test('cleanup whitelist clears; all other codes unknown', async () => {
  for (const code of ['idempotency_failed', 'idempotency_rejected', 'ai_model_rate_unknown', 'ai_prompt_too_long']) {
    assert.equal(classifyAIRequestOutcome(errWithCode(code)), 'cleanup', code)
  }
  for (const code of ['ai_rejected', 'ai_rate_limited', 'ai_empty_result', 'ai_unavailable', 'invalid_request', 'ai_cancelled', 'idempotency_uncertain', 'idempotency_in_progress', 'idempotency_conflict', 'idempotency_record_failed', 'idempotency_reserve_failed', 'ai_outcome_unknown']) {
    assert.equal(classifyAIRequestOutcome(errWithCode(code)), 'unknown', code)
  }
  assert.equal(classifyAIRequestOutcome({ code: 'ERR_CANCELED' }), 'unknown')
  assert.equal(classifyAIRequestOutcome({ code: 'ECONNABORTED' }), 'unknown')
  assert.equal(classifyAIRequestOutcome({ response: { status: 400, data: {} } }), 'unknown')
  assert.equal(classifyAIRequestOutcome(new Error('net')), 'unknown')
})

test('idempotency_failed replay clears slot', async () => {
  const storage = fakeStorage()
  await assert.rejects(runAIRequest('e1', {}, async () => { throw errWithCode('ai_unavailable') }, { storage, uuid, locks }))
  assert.equal(Object.keys(slotsOf(storage)).length, 1)
  await assert.rejects(runAIRequest('e1', {}, async () => { throw errWithCode('idempotency_failed') }, { storage, uuid, locks, mode: 'retry' }))
  assert.deepEqual(slotsOf(storage), {})
})

test('storage write failure blocks request, fn never called', async () => {
  const storage = fakeStorage()
  storage.setItem = () => { throw new Error('quota') }
  let called = 0
  await assert.rejects(
    runAIRequest('e1', {}, async () => { called++; return 'ok' }, { storage, uuid, locks }),
    (e) => e.code === 'ai_request_storage_unavailable',
  )
  assert.equal(called, 0)
})

test('corrupt slots block begin and raw value preserved', async () => {
  const storage = fakeStorage()
  storage.map.set(AI_REQUEST_SLOTS_KEY, '{broken')
  let called = 0
  await assert.rejects(
    runAIRequest('e1', {}, async () => { called++ }, { storage, uuid, locks }),
    (e) => e.code === 'ai_request_slots_corrupt',
  )
  assert.equal(called, 0)
  assert.equal(storage.map.get(AI_REQUEST_SLOTS_KEY), '{broken')
})

test('resume converts pending to unknown without sending; retry without slot rejected', async () => {
  const storage = fakeStorage()
  // Simulate crash mid-request: pending slot only.
  await assert.rejects(runAIRequest('e1', { a: 1 }, async () => { throw errWithCode('ai_outcome_unknown') }, { storage, uuid, locks }))
  const slots = slotsOf(storage)
  Object.values(slots)[0].state = 'pending'
  storage.map.set(AI_REQUEST_SLOTS_KEY, JSON.stringify(slots))
  const resumed = resumeAIRequest('e1', { a: 1 }, { storage })
  assert.equal(resumed.state, 'unknown')
  assert.equal(resumeAIRequest('e1', { a: 9 }, { storage }).state, 'none')
  assert.equal(resumeAIRequest('e1', { a: 9 }, { storage }).others.length, 1)
  await assert.rejects(
    runAIRequest('e1', { a: 9 }, async () => 'x', { storage, uuid, locks, mode: 'retry' }),
    (e) => e.code === 'ai_request_no_slot',
  )
})

test('retryIfUnknown replays same key on explicit click', async () => {
  const storage = fakeStorage()
  const keys = []
  await assert.rejects(runAIRequest('e1', {}, async (k) => { keys.push(k); throw new Error('net') }, { storage, uuid, locks }))
  await runAIRequest('e1', {}, async (k) => { keys.push(k); return 'ok' }, { storage, uuid, locks, retryIfUnknown: true })
  assert.equal(keys[0], keys[1])
})

test('seven entries isolated', async () => {
  const storage = fakeStorage()
  for (const entry of ['merchant-ai-marketing', 'merchant-ai-video', 'share-review', 'share-copy', 'ops-content-script', 'ops-anomaly-explain', 'ops-campaign-plan']) {
    await assert.rejects(runAIRequest(entry, {}, async () => { throw new Error('net') }, { storage, uuid, locks }))
    assert.equal(pendingAIRequestSlots(entry, { storage }).length, 1, entry)
  }
  assert.equal(Object.keys(slotsOf(storage)).length, 7)
})

test('A: two contexts same entry+fingerprint simultaneously, first succeeds: fn called exactly once', async () => {
  const storage = fakeStorage(); const shared = fakeLocks(); const sent = []
  const fn = async (k) => { sent.push(k); await new Promise(r => setTimeout(r, 20)); return 'ok' }
  const results = await Promise.allSettled([
    runAIRequest('e1', { a: 1 }, fn, { storage, uuid, locks: shared, retryIfUnknown: true }),
    runAIRequest('e1', { a: 1 }, fn, { storage, uuid, locks: shared, retryIfUnknown: true }),
  ])
  assert.equal(sent.length, 1)
  assert.equal(results.filter(r => r.status === 'fulfilled' && r.value === 'ok').length, 1)
  const rejected = results.filter(r => r.status === 'rejected')
  assert.equal(rejected.length, 1)
  assert.equal(rejected[0].reason.code, 'ai_request_duplicate_in_progress')
  assert.deepEqual(slotsOf(storage), {})
})

test('B: two contexts same entry+fingerprint simultaneously, first unknown: fn once, unknown slot retained', async () => {
  const storage = fakeStorage(); const shared = fakeLocks(); const sent = []
  const fn = async (k) => { sent.push(k); await new Promise(r => setTimeout(r, 20)); throw new Error('net') }
  const results = await Promise.allSettled([
    runAIRequest('e1', { a: 1 }, fn, { storage, uuid, locks: shared, retryIfUnknown: true }),
    runAIRequest('e1', { a: 1 }, fn, { storage, uuid, locks: shared, retryIfUnknown: true }),
  ])
  assert.equal(sent.length, 1)
  assert.equal(results.filter(r => r.status === 'rejected' && r.reason.code === 'ai_request_duplicate_in_progress').length, 1)
  const slots = Object.values(slotsOf(storage))
  assert.equal(slots.length, 1)
  assert.equal(slots[0].state, 'unknown')
  assert.equal(slots[0].key, sent[0])
})

test('C: different fingerprint while in progress rejected without send; after unknown, original rule applies', async () => {
  const storage = fakeStorage(); const shared = fakeLocks(); let calls = 0
  const slow = async () => { calls++; await new Promise(r => setTimeout(r, 20)); throw new Error('net') }
  const other = async () => { calls++; return 'ok' }
  const results = await Promise.allSettled([
    runAIRequest('e1', { a: 1 }, slow, { storage, uuid, locks: shared }),
    runAIRequest('e1', { a: 2 }, other, { storage, uuid, locks: shared }),
  ])
  assert.equal(calls, 1)
  assert.equal(results.filter(r => r.status === 'rejected' && r.reason.code === 'ai_request_duplicate_in_progress').length, 1)
  // Original unknown rule: same fingerprint begin stays blocked, the
  // unknown slot is retained, a different fingerprint may proceed.
  await assert.rejects(runAIRequest('e1', { a: 1 }, other, { storage, uuid, locks: shared }),
    (e) => e.code === 'ai_request_result_unknown')
  assert.equal(calls, 1)
  assert.equal(await runAIRequest('e1', { a: 2 }, other, { storage, uuid, locks: shared }), 'ok')
  assert.equal(calls, 2)
  assert.equal(pendingAIRequestSlots('e1', { storage }).length, 1)
  assert.equal(pendingAIRequestSlots('e1', { storage })[0].state, 'unknown')
})

test('D: later deliberate click after completion sends again with fresh key', async () => {
  const storage = fakeStorage(); const shared = fakeLocks(); const sent = []
  const fn = async (k) => { sent.push(k); return 'ok' }
  assert.equal(await runAIRequest('e1', { a: 1 }, fn, { storage, uuid, locks: shared, retryIfUnknown: true }), 'ok')
  assert.equal(await runAIRequest('e1', { a: 1 }, fn, { storage, uuid, locks: shared, retryIfUnknown: true }), 'ok')
  assert.equal(sent.length, 2)
  assert.notEqual(sent[0], sent[1])
  assert.deepEqual(slotsOf(storage), {})
})

test('no Web Locks fails closed, fn never called', async () => {
  const storage = fakeStorage(); let called = 0
  await assert.rejects(runAIRequest('e1', {}, async () => { called++ }, { storage, uuid, locks: null }),
    (e) => e.code === 'ai_request_lock_unavailable')
  assert.equal(called, 0); assert.deepEqual(slotsOf(storage), {})
})

test('unknown retry emits notice', async () => {
  const storage = fakeStorage(); const notices = []
  await assert.rejects(runAIRequest('e1', {}, async () => { throw new Error('net') }, { storage, uuid, locks }))
  await runAIRequest('e1', {}, async () => 'ok', { storage, uuid, locks, retryIfUnknown: true, onUnknownConfirm: (m) => notices.push(m) })
  assert.deepEqual(notices, [AI_REQUEST_UNKNOWN_NOTICE])
  assert.match(AI_REQUEST_UNKNOWN_NOTICE, /原请求编号.*不会创建新请求/)
})
