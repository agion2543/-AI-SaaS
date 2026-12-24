import { test } from 'node:test'
import assert from 'node:assert/strict'
import { AI_REQUEST_SLOTS_KEY, classifyAIRequestOutcome, pendingAIRequestSlots, resumeAIRequest, runAIRequest } from './aiRequestKey.js'

function fakeStorage() {
  const map = new Map()
  return {
    map,
    getItem: (k) => (map.has(k) ? map.get(k) : null),
    setItem: (k, v) => map.set(k, String(v)),
    removeItem: (k) => map.delete(k),
  }
}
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
  assert.equal(await runAIRequest('e1', { a: 1 }, fn, { storage, uuid }), 'ok')
  assert.deepEqual(slotsOf(storage), {})
  await runAIRequest('e1', { a: 1 }, fn, { storage, uuid })
  assert.notEqual(keys[0], keys[1])
})

test('unknown outcome retained; begin same fingerprint blocked; retry same key; success clears', async () => {
  const storage = fakeStorage()
  const keys = []
  await assert.rejects(runAIRequest('e1', { a: 1 }, async (k) => { keys.push(k); throw errWithCode('ai_rejected') }, { storage, uuid }))
  assert.equal(Object.values(slotsOf(storage))[0].state, 'unknown')
  await assert.rejects(
    runAIRequest('e1', { a: 1 }, async () => 'x', { storage, uuid }),
    (e) => e.code === 'ai_request_result_unknown',
  )
  const res = await runAIRequest('e1', { a: 1 }, async (k) => { keys.push(k); return 'ok' }, { storage, uuid, mode: 'retry' })
  assert.equal(res, 'ok')
  assert.equal(keys[0], keys[1])
  assert.deepEqual(slotsOf(storage), {})
})

test('different fingerprint begin allowed, old unknown retained', async () => {
  const storage = fakeStorage()
  await assert.rejects(runAIRequest('e1', { a: 1 }, async () => { throw new Error('net') }, { storage, uuid }))
  assert.equal(await runAIRequest('e1', { a: 2 }, async () => 'ok', { storage, uuid }), 'ok')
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
  await assert.rejects(runAIRequest('e1', {}, async () => { throw errWithCode('ai_unavailable') }, { storage, uuid }))
  assert.equal(Object.keys(slotsOf(storage)).length, 1)
  await assert.rejects(runAIRequest('e1', {}, async () => { throw errWithCode('idempotency_failed') }, { storage, uuid, mode: 'retry' }))
  assert.deepEqual(slotsOf(storage), {})
})

test('storage write failure blocks request, fn never called', async () => {
  const storage = fakeStorage()
  storage.setItem = () => { throw new Error('quota') }
  let called = 0
  await assert.rejects(
    runAIRequest('e1', {}, async () => { called++; return 'ok' }, { storage, uuid }),
    (e) => e.code === 'ai_request_storage_unavailable',
  )
  assert.equal(called, 0)
})

test('corrupt slots block begin and raw value preserved', async () => {
  const storage = fakeStorage()
  storage.map.set(AI_REQUEST_SLOTS_KEY, '{broken')
  let called = 0
  await assert.rejects(
    runAIRequest('e1', {}, async () => { called++ }, { storage, uuid }),
    (e) => e.code === 'ai_request_slots_corrupt',
  )
  assert.equal(called, 0)
  assert.equal(storage.map.get(AI_REQUEST_SLOTS_KEY), '{broken')
})

test('resume converts pending to unknown without sending; retry without slot rejected', async () => {
  const storage = fakeStorage()
  // Simulate crash mid-request: pending slot only.
  await assert.rejects(runAIRequest('e1', { a: 1 }, async () => { throw errWithCode('ai_outcome_unknown') }, { storage, uuid }))
  const slots = slotsOf(storage)
  Object.values(slots)[0].state = 'pending'
  storage.map.set(AI_REQUEST_SLOTS_KEY, JSON.stringify(slots))
  const resumed = resumeAIRequest('e1', { a: 1 }, { storage })
  assert.equal(resumed.state, 'unknown')
  assert.equal(resumeAIRequest('e1', { a: 9 }, { storage }).state, 'none')
  assert.equal(resumeAIRequest('e1', { a: 9 }, { storage }).others.length, 1)
  await assert.rejects(
    runAIRequest('e1', { a: 9 }, async () => 'x', { storage, uuid, mode: 'retry' }),
    (e) => e.code === 'ai_request_no_slot',
  )
})

test('retryIfUnknown replays same key on explicit click', async () => {
  const storage = fakeStorage()
  const keys = []
  await assert.rejects(runAIRequest('e1', {}, async (k) => { keys.push(k); throw new Error('net') }, { storage, uuid }))
  await runAIRequest('e1', {}, async (k) => { keys.push(k); return 'ok' }, { storage, uuid, retryIfUnknown: true })
  assert.equal(keys[0], keys[1])
})

test('seven entries isolated', async () => {
  const storage = fakeStorage()
  for (const entry of ['merchant-ai-marketing', 'merchant-ai-video', 'share-review', 'share-copy', 'ops-content-script', 'ops-anomaly-explain', 'ops-campaign-plan']) {
    await assert.rejects(runAIRequest(entry, {}, async () => { throw new Error('net') }, { storage, uuid }))
    assert.equal(pendingAIRequestSlots(entry, { storage }).length, 1, entry)
  }
  assert.equal(Object.keys(slotsOf(storage)).length, 7)
})
