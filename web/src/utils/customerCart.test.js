import test from 'node:test'
import assert from 'node:assert/strict'
import { loadCustomerCart, pruneCartEntries, saveCustomerCart } from './customerCart.js'

function memoryStorage(initial = {}) {
  const store = new Map(Object.entries(initial))
  return {
    getItem: (key) => (store.has(key) ? store.get(key) : null),
    setItem: (key, value) => store.set(key, String(value)),
    removeItem: (key) => store.delete(key),
    _dump: () => Object.fromEntries(store),
  }
}

test('pruneCartEntries drops zero, negative and non-integer quantities', () => {
  // 复现：加购 17 后，stepper 挂载给 18、19 留下的 0 条目。
  assert.deepEqual(pruneCartEntries({ 17: 1, 18: 0, 19: 0 }), { 17: 1 })
  assert.deepEqual(pruneCartEntries({ 1: 2, 2: -1, 3: 1.5, 4: NaN, 5: 'x', 6: null }), { 1: 2 })
  assert.deepEqual(pruneCartEntries({}), {})
  assert.deepEqual(pruneCartEntries(null), {})
  assert.deepEqual(pruneCartEntries('not-an-object'), {})
})

test('pruneCartEntries keeps positive integer quantities and normalises numeric strings', () => {
  assert.deepEqual(pruneCartEntries({ 7: 3, 8: '2' }), { 7: 3, 8: 2 })
})

test('saveCustomerCart never persists zero-quantity entries', () => {
  const storage = memoryStorage()
  globalThis.localStorage = storage
  try {
    saveCustomerCart(9, { 17: 1, 18: 0, 19: 0 })
    assert.equal(storage.getItem('cart_9'), '{"17":1}')
  } finally {
    delete globalThis.localStorage
  }
})

test('loadCustomerCart drops legacy zero entries and rewrites storage without them', () => {
  const storage = memoryStorage({ cart_9: '{"17":1,"18":0,"19":0}' })
  globalThis.localStorage = storage
  try {
    assert.deepEqual(loadCustomerCart(9), { 17: 1 })
    assert.equal(storage.getItem('cart_9'), '{"17":1}')
  } finally {
    delete globalThis.localStorage
  }
})

test('loadCustomerCart returns {} for missing or corrupt storage', () => {
  const storage = memoryStorage({ cart_9: '{broken json' })
  globalThis.localStorage = storage
  try {
    assert.deepEqual(loadCustomerCart(9), {})
    assert.deepEqual(loadCustomerCart(10), {})
  } finally {
    delete globalThis.localStorage
  }
})
