import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

import {
  MERCHANT_HOME_PENDING_STATUSES,
  merchantHomePendingParams,
  merchantOrderTabParams
} from './merchantOrderQuery.js'

// Simulates the backend contract (status IN set / refunded_amount > 0,
// id desc, server pagination) so the page-level scenarios from H5-2B2-A
// are exercised end to end at the query level.
function fakeServer(orders) {
  return (params) => {
    let rows = [...orders].sort((a, b) => b.id - a.id)
    if (params.statuses) {
      const set = new Set(params.statuses.split(','))
      rows = rows.filter((o) => set.has(o.status))
    }
    if (params.refunded === 1) rows = rows.filter((o) => Number(o.refunded_amount || 0) > 0)
    const total = rows.length
    const start = (params.page - 1) * params.page_size
    return { list: rows.slice(start, start + params.page_size), total }
  }
}

function buriedScenario() {
  const orders = [{ id: 1, status: 'submitted', refunded_amount: 0 }]
  for (let i = 0; i < 30; i++) orders.push({ id: 2 + i, status: 'completed', refunded_amount: 0 })
  orders.push({ id: 100, status: 'pending', refunded_amount: 0 })
  orders.push({ id: 101, status: 'failed', refunded_amount: 0 })
  orders.push({ id: 102, status: 'completed', refunded_amount: 500 })
  return orders
}

test('home pending params use the badge five states, page 1 size 3', () => {
  assert.equal(MERCHANT_HOME_PENDING_STATUSES, 'payment_confirming,submitted,received,accepted,preparing')
  assert.deepEqual(merchantHomePendingParams(), { statuses: MERCHANT_HOME_PENDING_STATUSES, page: 1, page_size: 3 })
})

test('home list still finds early submitted under 30 newer completed', () => {
  const server = fakeServer(buriedScenario())
  const { list, total } = server(merchantHomePendingParams())
  assert.equal(total, 1)
  assert.deepEqual(list.map((o) => o.id), [1])
})

test('tab params map to server filters; pending tab first page finds buried order', () => {
  const server = fakeServer(buriedScenario())
  assert.deepEqual(merchantOrderTabParams('all', 1, 10), { page: 1, page_size: 10 })
  assert.deepEqual(merchantOrderTabParams('pending_payment', 1, 10), { statuses: 'pending,failed', page: 1, page_size: 10 })
  assert.deepEqual(merchantOrderTabParams('pending', 1, 10), { statuses: 'payment_confirming,submitted,received', page: 1, page_size: 10 })
  assert.deepEqual(merchantOrderTabParams('paid', 2, 10), { statuses: 'accepted,preparing', page: 2, page_size: 10 })
  assert.deepEqual(merchantOrderTabParams('completed', 1, 10), { statuses: 'completed,closed', page: 1, page_size: 10 })
  assert.deepEqual(merchantOrderTabParams('refunded', 1, 10), { refunded: 1, page: 1, page_size: 10 })

  const pending = server(merchantOrderTabParams('pending', 1, 10))
  assert.equal(pending.total, 1)
  assert.equal(pending.list[0].id, 1)

  const refunded = server(merchantOrderTabParams('refunded', 1, 10))
  assert.equal(refunded.total, 1)
  assert.equal(refunded.list[0].id, 102)

  const empty = server(merchantOrderTabParams('paid', 1, 10))
  assert.equal(empty.total, 0)
  assert.equal(empty.list.length, 0)
})

test('pages render server results without sample filtering or double slice', () => {
  const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
  const orders = readFileSync(new URL('../mobile/merchant/MerchantOrders.vue', import.meta.url), 'utf8')
  assert.match(home, /fetchMerchantOrders\(merchantHomePendingParams\(\)\)/)
  assert.doesNotMatch(home, /pendingOrders\.slice/)
  assert.doesNotMatch(home, /page_size: 20/)
  assert.match(orders, /merchantOrderTabParams\(activeTab\.value, request\.page, pageSize\)/)
  assert.doesNotMatch(orders, /orders\.value\.filter/)
  assert.match(orders, /title="已完成\/已关闭"/)
})
