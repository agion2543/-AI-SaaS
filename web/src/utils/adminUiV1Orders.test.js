import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/orders/OrdersView.vue', import.meta.url), 'utf8')
const css = await readFile(new URL('../views/orders/orders.css', import.meta.url), 'utf8')
const logic = await readFile(new URL('../views/orders/useOrders.js', import.meta.url), 'utf8')

test('UI V1 admin orders: note one line, summary above filters, tight spacing', () => {
  assert.doesNotMatch(page, /tips-grid|ActionCard/)
  assert.ok(page.includes('class="finance-note"'))
  assert.ok(page.includes('待支付不计入实收'))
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
