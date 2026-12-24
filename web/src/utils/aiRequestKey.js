// 2A-a: frontend request_key lifecycle (begin/retry/resume).
// Design: ai-saas-shangqing-2-0-2a-a-design-revision2-2026-12-22.
// Slot is persisted to localStorage BEFORE sending; only provably-safe
// outcomes clear it. Everything else becomes unknown and is retained
// (no expiry, no auto-release) until same-key replay reaches a
// terminal safe outcome. Unknown is never silently replaced by a new
// key for the same entry+fingerprint: that could double-call/double-bill.
import { extractAIErrorCode } from './aiContract.js'

export const AI_REQUEST_SLOTS_KEY = 'ai-request-slots-v1'

// Cleanup whitelist: success plus codes provably returned before any
// reservation/model call, or backend failed terminal state.
export const AI_REQUEST_CLEANUP_CODES = new Set([
  'idempotency_failed',
  'idempotency_rejected',
  'ai_model_rate_unknown',
  'ai_prompt_too_long',
])

export const AI_REQUEST_UNKNOWN_NOTICE = '上次请求结果尚未确认；再次点击将使用原请求编号确认结果，不会创建新请求。'

export class AIRequestKeyError extends Error {
  constructor(code, message) {
    super(message)
    this.code = code
  }
}

function stableStringify(value) {
  if (value === null || typeof value !== 'object') return JSON.stringify(value) ?? 'null'
  if (Array.isArray(value)) return `[${value.map(stableStringify).join(',')}]`
  const keys = Object.keys(value).filter((k) => value[k] !== undefined).sort()
  return `{${keys.map((k) => `${JSON.stringify(k)}:${stableStringify(value[k])}`).join(',')}}`
}

// cyrb53 double hash; fingerprint only, prompt text is never stored.
export function aiParamsFingerprint(params) {
  const str = stableStringify(params ?? {})
  let h1 = 0xdeadbeef
  let h2 = 0x41c6ce57
  for (let i = 0; i < str.length; i++) {
    const ch = str.charCodeAt(i)
    h1 = Math.imul(h1 ^ ch, 2654435761)
    h2 = Math.imul(h2 ^ ch, 1597334677)
  }
  h1 = Math.imul(h1 ^ (h1 >>> 16), 2246822507) ^ Math.imul(h2 ^ (h2 >>> 13), 3266489909)
  h2 = Math.imul(h2 ^ (h2 >>> 16), 2246822507) ^ Math.imul(h1 ^ (h1 >>> 13), 3266489909)
  return `${(h2 >>> 0).toString(16).padStart(8, '0')}${(h1 >>> 0).toString(16).padStart(8, '0')}`
}

function defaultStorage() {
  try {
    return globalThis.localStorage || null
  } catch {
    return null
  }
}

function readSlots(storage) {
  let raw
  try {
    raw = storage.getItem(AI_REQUEST_SLOTS_KEY)
  } catch {
    throw new AIRequestKeyError('ai_request_storage_unavailable', '浏览器存储不可用，无法安全发起 AI 请求')
  }
  if (!raw) return {}
  try {
    const parsed = JSON.parse(raw)
    if (!parsed || typeof parsed !== 'object' || Array.isArray(parsed)) throw new Error('bad slots')
    return parsed
  } catch {
    // Never silently overwrite corrupt state: it may hold unknown keys.
    throw new AIRequestKeyError('ai_request_slots_corrupt', 'AI 请求记录损坏，已暂停发起，请联系平台处理')
  }
}

function writeSlots(storage, slots) {
  const raw = JSON.stringify(slots)
  try {
    storage.setItem(AI_REQUEST_SLOTS_KEY, raw)
    if (storage.getItem(AI_REQUEST_SLOTS_KEY) !== raw) throw new Error('readback mismatch')
  } catch (err) {
    if (err instanceof AIRequestKeyError) throw err
    throw new AIRequestKeyError('ai_request_storage_unavailable', '浏览器存储不可用，无法安全发起 AI 请求')
  }
}

const slotId = (entry, fingerprint) => `${entry}|${fingerprint}`

export function classifyAIRequestOutcome(error) {
  if (!error) return 'cleanup'
  // Client cancel/timeout: request may have reached backend.
  if (error.code === 'ERR_CANCELED' || error.name === 'CanceledError' || error.name === 'AbortError') return 'unknown'
  if (error.code === 'ECONNABORTED') return 'unknown'
  const code = extractAIErrorCode(error)
  return AI_REQUEST_CLEANUP_CODES.has(code) ? 'cleanup' : 'unknown'
}

// Read-only resume check. A pending slot found on (re)mount means the
// request may have reached the backend: convert to unknown, never
// auto-send.
export function resumeAIRequest(entry, params, opts = {}) {
  const storage = opts.storage || defaultStorage()
  if (!storage) return { state: 'storage_unavailable', slot: null, others: [] }
  const slots = readSlots(storage)
  const fingerprint = aiParamsFingerprint(params)
  const id = slotId(entry, fingerprint)
  let slot = slots[id] || null
  if (slot && slot.state === 'pending') {
    slot = { ...slot, state: 'unknown', updatedAt: Date.now() }
    slots[id] = slot
    writeSlots(storage, slots)
  }
  const others = Object.entries(slots)
    .filter(([k, v]) => k.startsWith(`${entry}|`) && k !== id)
    .map(([, v]) => v)
  return { state: slot ? slot.state : 'none', slot, others }
}

export function pendingAIRequestSlots(entry, opts = {}) {
  const storage = opts.storage || defaultStorage()
  if (!storage) return []
  const slots = readSlots(storage)
  return Object.entries(slots).filter(([k]) => k.startsWith(`${entry}|`)).map(([, v]) => v)
}

// mode: 'begin' (explicit new task) | 'retry' (same logical request).
// opts.retryIfUnknown: explicit user click on an entry whose main
// button doubles as confirm-result; replays same key instead of
// blocking forever. Never generates a new key over an unknown slot.
async function runAIRequestLocked(entry, params, fn, opts = {}) {
  const storage = opts.storage || defaultStorage()
  if (!storage) {
    throw new AIRequestKeyError('ai_request_storage_unavailable', '浏览器存储不可用，无法安全发起 AI 请求')
  }
  const mode = opts.mode || 'begin'
  const fingerprint = aiParamsFingerprint(params)
  const id = slotId(entry, fingerprint)
  const slots = readSlots(storage)
  const existing = slots[id]
  let key
  if (mode === 'retry') {
    if (!existing) {
      throw new AIRequestKeyError('ai_request_no_slot', '没有可重试的 AI 请求记录')
    }
    key = existing.key
  } else if (existing) {
    if (!opts.retryIfUnknown) {
      throw new AIRequestKeyError('ai_request_result_unknown', '上次生成结果待确认，请先确认结果，不要重复发起')
    }
    key = existing.key
  } else {
    key = (opts.uuid || (() => globalThis.crypto.randomUUID()))()
  }
  if (existing && (mode === 'retry' || opts.retryIfUnknown)) opts.onUnknownConfirm?.(AI_REQUEST_UNKNOWN_NOTICE)
  // Persist pending BEFORE sending; write failure blocks the request.
  slots[id] = { key, fingerprint, state: 'pending', updatedAt: Date.now() }
  writeSlots(storage, slots)
  try {
    const result = await fn(key)
    const after = readSlots(storage)
    if (after[id]?.key === key) {
      delete after[id]
      writeSlots(storage, after)
    }
    return result
  } catch (error) {
    const after = readSlots(storage)
    if (after[id]?.key === key) {
      if (classifyAIRequestOutcome(error) === 'cleanup') delete after[id]
      else after[id] = { ...after[id], state: 'unknown', updatedAt: Date.now() }
      try { writeSlots(storage, after) } catch { /* slot stays pending; resume converts to unknown */ }
    }
    throw error
  }
}

// Cross-tab atomicity: Web Locks exclusive lock per entry held for the
// whole slot decision + send + outcome update. localStorage write+
// readback is NOT a lock. No Web Locks (old browser / non-secure
// context) => fail closed, never unlocked begin.
//
// ifAvailable (not queueing) is essential: a queued second tab would
// acquire the lock after the first request succeeded and cleared its
// slot, then mint a new key and send the same operation again. With
// ifAvailable the concurrent duplicate is rejected without calling fn;
// a later deliberate click, after the lock is released, proceeds
// normally (including same params with a fresh key).
export async function runAIRequest(entry, params, fn, opts = {}) {
  const locks = 'locks' in opts ? opts.locks : globalThis.navigator?.locks
  if (!locks || typeof locks.request !== 'function') {
    throw new AIRequestKeyError('ai_request_lock_unavailable', '当前浏览器无法安全防重复发起 AI 请求，已暂停生成，请换用最新版浏览器或 HTTPS 访问')
  }
  return locks.request(`ai-request:${entry}`, { mode: 'exclusive', ifAvailable: true }, (lock) => {
    if (!lock) {
      throw new AIRequestKeyError('ai_request_duplicate_in_progress', '同一 AI 请求正在生成，已阻止重复发起，请等待当前结果')
    }
    return runAIRequestLocked(entry, params, fn, opts)
  })
}
