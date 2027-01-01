import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const read = (p) => readFileSync(new URL(p, import.meta.url), 'utf8')
const orders = read('../mobile/merchant/MerchantOrders.vue')
const detail = read('../mobile/merchant/MerchantOrderDetail.vue')
const home = read('../mobile/merchant/MerchantHome.vue')
const table = read('../mobile/merchant/MerchantTableBoard.vue')
const tasks = read('../mobile/merchant/MerchantTasks.vue')
const card = read('../components/mobile/SqOrderCard.vue')
const actions = read('../components/mobile/SqOrderActions.vue')

test('batch4 order card/actions reused in four places', () => {
  for (const src of [orders, home]) assert.match(src, /SqOrderCard/)
  for (const src of [orders, detail, home, table]) assert.match(src, /SqOrderActions/)
})

test('batch4 components token-only, no scattered hex', () => {
  for (const src of [card, actions, tasks, orders]) assert.doesNotMatch(src, /#[0-9a-fA-F]{6}/)
  assert.match(actions, /--sq-touch-min/)
})

test('batch4 action conditions preserved verbatim', () => {
  assert.match(orders, /canConfirmPaymentAndComplete\(order\)/)
  assert.match(orders, /label: '确认收款并完成'/)
  assert.match(detail, /label: '核实到账后，确认收款'/)
  assert.match(detail, /position: sticky/)
  assert.match(home, /canWrite\.value && canConfirmMerchantPayment\(order\)/)
  assert.match(table, /已核对到账，确认收款/)
  assert.match(table, /board-controls/)
})

test('batch4 task cards merged onto SqCard/SqStatusPill', () => {
  assert.match(tasks, /<SqCard v-for="task in visibleTasks"/)
  assert.match(tasks, /<SqCard v-if="tab === 'processing'/)
  assert.match(tasks, /SqStatusPill/)
  assert.doesNotMatch(tasks, /class="status-pill"/)
})
