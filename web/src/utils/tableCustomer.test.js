import test from 'node:test'
import assert from 'node:assert/strict'
import { readTableAccess, rememberTableAccess, tableSessionCustomerState } from './tableCustomer.js'

test('dining table session opens add-dishes while cleaning stays locked', () => {
  assert.deepEqual(tableSessionCustomerState({ status: 'dining', locked: false, add_dishes: true }), {
    locked: false,
    addDishes: true,
    statusText: '本桌正在就餐，可继续加菜；加菜会生成新订单',
    tagText: '继续加菜'
  })
  assert.equal(tableSessionCustomerState({ status: 'cleaning', locked: true }).locked, true)
  assert.match(tableSessionCustomerState({ status: 'cleaning', locked: true }).statusText, /不能加菜/)
  assert.equal(tableSessionCustomerState({ status: 'checkout_locked', locked: true }).locked, true)
  assert.equal(tableSessionCustomerState({ status: 'open', locked: false }).addDishes, false)
})

test('table access is remembered only for the matching store and table', () => {
  const values = new Map()
  const storage = {
    getItem: (key) => values.get(key) || null,
    setItem: (key, value) => values.set(key, value)
  }
  const tableCode = 'a'.repeat(43)
  assert.equal(rememberTableAccess(storage, { storeId: 7, tableNo: 3, tableCode }), true)
  assert.deepEqual(readTableAccess(storage, 7, 3), { storeId: 7, tableNo: 3, tableCode })
  assert.equal(readTableAccess(storage, 7, 4), null)
  assert.equal(readTableAccess(storage, 8, 3), null)
  assert.equal(rememberTableAccess(storage, { storeId: 7, tableNo: 3, tableCode: 'short' }), false)
})
