import test from 'node:test'
import assert from 'node:assert/strict'
import {
  TABLE_BOARD_LEGEND,
  TABLE_BOARD_STATUSES,
  filterTableBoardTables,
  findNewTableBoardAttention,
  formatTableBoardDuration,
  tableBoardActionLabel,
  tableBoardCounts,
  tableBoardOrders,
  tableBoardPriorityOrder,
  tableBoardStatusMeta,
  tableBoardSummary
} from './tableBoard.js'

const tables = [
  { table_no: 1, status: 'available', attention: false },
  { table_no: 2, status: 'ordering', attention: false },
  { table_no: 3, status: 'awaiting_payment_confirmation', attention: true, order: { id: 30, status: 'payment_confirming' } },
  { table_no: 4, status: 'dining', attention: false, order: { id: 40, status: 'completed' } },
  { table_no: 5, status: 'mystery', attention: true, order: { id: 50, status: 'closed' } }
]

test('table board exposes every required status with explicit text', () => {
  assert.deepEqual(
    TABLE_BOARD_STATUSES.map((item) => item.value),
    ['all', 'attention', 'available', 'ordering', 'awaiting_payment', 'awaiting_payment_confirmation', 'awaiting_acceptance', 'preparing', 'dining', 'cleaning', 'exception']
  )
  for (const status of TABLE_BOARD_STATUSES.slice(2)) {
    assert.equal(tableBoardStatusMeta(status.value).label, status.label)
    assert.ok(tableBoardStatusMeta(status.value).tone)
  }
  assert.equal(tableBoardStatusMeta('unknown').label, '异常')
})

test('table board filters and counts attention separately', () => {
  assert.equal(filterTableBoardTables(tables, 'all').length, 5)
  assert.deepEqual(filterTableBoardTables(tables, 'attention').map((item) => item.table_no), [3, 5])
  assert.deepEqual(filterTableBoardTables(tables, 'dining').map((item) => item.table_no), [4])
  const counts = tableBoardCounts(tables)
  assert.equal(counts.all, 5)
  assert.equal(counts.attention, 2)
  assert.equal(counts.available, 1)
  assert.equal(counts.exception, 1)
})

test('table board duration is readable and never negative', () => {
  const now = new Date('2026-12-03T12:00:00+08:00')
  assert.equal(formatTableBoardDuration(null, now), '未占用')
  assert.equal(formatTableBoardDuration('2026-12-03T12:01:00+08:00', now), '刚刚占用')
  assert.equal(formatTableBoardDuration('2026-12-03T11:35:00+08:00', now), '已占用 25 分钟')
  assert.equal(formatTableBoardDuration('2026-12-03T10:35:00+08:00', now), '已占用 1 小时 25 分钟')
})

test('only newly appearing attention tables are highlighted', () => {
  const previous = [tables[2]]
  const next = [
    tables[2],
    { table_no: 6, status: 'awaiting_acceptance', attention: true, order: { id: 60, status: 'received' } },
    { table_no: 7, status: 'ordering', attention: false }
  ]
  assert.deepEqual(findNewTableBoardAttention(previous, next).map((item) => item.table_no), [6])
  assert.equal(tableBoardActionLabel('mark_left'), '顾客已离店')
  assert.equal(tableBoardActionLabel('finish_cleaning'), '清台完成')
  assert.equal(tableBoardActionLabel('release_table'), '释放桌台')
})

test('add-dishes table summary separates received and pending amounts', () => {
  const table = {
    status: 'awaiting_payment_confirmation',
    status_label: '待核对收款',
    order_count: 2,
    item_count: 3,
    received_amount: 500,
    pending_amount: 250,
    refunded_amount: 0,
    cart_item_count: 0,
    cart_amount: 0,
    order: { id: 2, round: 2, status: 'payment_confirming' },
    orders: [
      { id: 2, round: 2, status: 'payment_confirming', created_at: '2026-12-03T12:10:00+08:00' },
      { id: 1, round: 1, status: 'completed', created_at: '2026-12-03T12:00:00+08:00' }
    ]
  }
  assert.deepEqual(tableBoardSummary(table), {
    orderCount: 2,
    itemCount: 3,
    receivedAmount: 500,
    pendingAmount: 250,
    refundedAmount: 0,
    cartItemCount: 0,
    cartAmount: 0,
    isAddDishes: false
  })
  assert.deepEqual(tableBoardOrders(table).map((order) => order.round), [1, 2])
  assert.equal(tableBoardPriorityOrder(table).id, 2)
  assert.equal(tableBoardStatusMeta('ordering', { ...table, status: 'ordering', status_label: '加菜中' }).label, '加菜中')
  assert.equal(tableBoardSummary({ ...table, status: 'ordering' }).isAddDishes, true)
  assert.equal(tableBoardActionLabel('release_table', table), '清空加菜购物车')
})

test('table board five categories have color tone and text, reserved is visual mapping only', () => {
  assert.deepEqual(TABLE_BOARD_LEGEND.map((i) => i.category), ['空闲', '已预订', '用餐中', '待清台', '异常'])
  assert.equal(tableBoardStatusMeta('available').category, '空闲')
  assert.equal(tableBoardStatusMeta('reserved').label, '已预订')
  assert.equal(tableBoardStatusMeta('dining').category, '用餐中')
  assert.equal(tableBoardStatusMeta('cleaning').category, '待清台')
  assert.equal(tableBoardStatusMeta('unknown').category, '异常')
})
