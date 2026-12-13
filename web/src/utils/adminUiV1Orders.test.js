import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/orders/OrdersView.vue', import.meta.url), 'utf8')
const css = await readFile(new URL('../views/orders/orders.css', import.meta.url), 'utf8')
const logic = await readFile(new URL('../views/orders/useOrders.js', import.meta.url), 'utf8')

test('UI V1 admin orders: note one line, summary above filters, tight spacing', () => {
  assert.doesNotMatch(page, /tips-grid|ActionCard/)
  assert.ok(page.includes('class="finance-note"'))
  assert.ok(page.includes('待支付不计入系统记录已支付金额'))
  assert.ok(!page.includes('不计入实收'))
  assert.ok(page.includes('真实退款仍需在实际收款账户同步处理'))
  assert.ok(page.indexOf('summary-strip') < page.indexOf('filter-collapse'))
  assert.ok(css.includes('gap: 12px'))
  assert.ok(css.includes('border-radius: 12px'))
  assert.doesNotMatch(css, /box-shadow: (?!none)/)
})

test('UI V1 admin orders: payment channel Chinese labels, wide tables scroll, refund dialog responsive', () => {
  assert.doesNotMatch(page, /prop="payment_channel"/)
  assert.equal((page.match(/paymentChannelLabel\(row\.payment_channel\)/g) || []).length, 3)
  for (const label of ['微信支付', '商家收款码', '平台人工核对']) {
    assert.ok(logic.includes(label))
  }
  assert.equal((page.match(/class="table-scroll"/g) || []).length, 4)
  assert.ok(css.includes('.table-scroll {\n  max-width: 100%;\n  overflow-x: auto;\n}'))
  assert.ok(page.includes('width="min(520px,calc(100vw-32px))"'))
})

test('admin orders keeps permission guards and export entry unchanged', () => {
  assert.ok(page.includes("auth.hasPermission('customer_contact_view')"))
  assert.ok(page.includes("auth.hasPermission('customer_order_export')"))
  assert.ok(page.includes('@click="exportOrdersXlsx"'))
  assert.ok(page.includes('@click="submitRefund"'))
})

test('1-2F-A order summary scope labelled and negative net not truncated', () => {
  assert.ok(page.includes('以下四张汇总卡随当前筛选变化'))
  assert.ok(page.includes('退款卡仅按日期与关键词筛选'))
  for (const label of ['平台订阅收入（筛选内）', '顾客交易流水（筛选内）', '售后退款（筛选内）', '顾客交易净额（筛选内）']) assert.ok(page.includes(label))
  assert.ok(page.includes('退款大于交易时为负，不截断为零'))
  assert.ok(logic.includes('const customerTradeNet = computed(() => customerTradeIncome.value - totalRefunded.value)'))
  assert.doesNotMatch(logic, /customerTradeNet = computed\(\(\) => Math\.max/)
  // refundable floor is a business limit and must stay
  assert.ok(logic.includes('return Math.max(Number(row.total_amount'))
  assert.equal(10000 - 15000, -5000)
})
