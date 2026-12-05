import assert from 'node:assert/strict'
import test from 'node:test'
import { orderReceiptPrintability, printStoreOrderReceipt } from './orderReceipt.js'

const renderReceipt = (order) => {
  let html = ''
  const printWindow = {
    document: {
      open() {},
      write(value) { html = value },
      close() {}
    }
  }
  assert.equal(printStoreOrderReceipt(order, printWindow), true)
  return html
}

test('table order receipt prefers and HTML-escapes the immutable table label', () => {
  const html = renderReceipt({
    order_no: 'SYNTHETIC-TABLE-ORDER',
    table_no: 8,
    table_label: '<包间 & A>',
    store: { name: '合成门店' },
    items: [{ name: '合成商品', quantity: 1, price: 100, amount: 100 }]
  })
  assert.match(html, /桌号 &lt;包间 &amp; A&gt;/)
  assert.doesNotMatch(html, /桌号 8号/)
  assert.match(html, /class="table-number"/)
})
test('table order receipt falls back to the numbered table label for legacy orders', () => {
  const html = renderReceipt({ order_no: 'SYNTHETIC-OLD-TABLE', table_no: 8, items: [{ name: '合成商品', quantity: 1, price: 100, amount: 100 }] })
  assert.match(html, /桌号 8号桌/)
})

test('non-table order receipt does not show a table number', () => {
  const html = renderReceipt({
    order_no: 'SYNTHETIC-NON-TABLE-ORDER',
    table_no: 0,
    items: [{ name: '合成商品', quantity: 1, price: 100, amount: 100 }]
  })
  assert.doesNotMatch(html, /桌号/)
})


test('receipt printing refuses missing or empty printable content', () => {
  assert.equal(orderReceiptPrintability(null).ok, false)
  assert.match(orderReceiptPrintability({ items: [] }).message, /暂无可打印内容/)
  assert.equal(printStoreOrderReceipt({ items: [] }, { document: { open() {}, write() {}, close() {} } }), false)
})

test('receipt printability validates pickup code, items and amounts', () => {
  const base = { order_no: 'SYNTHETIC-1', table_no: 3, table_label: 'A3', amount: 100, discount_amount: 0, total_amount: 100, items: [{ name: '合成商品', quantity: 1, price: 100, amount: 100 }] }
  assert.equal(orderReceiptPrintability(base).ok, true)
  assert.equal(orderReceiptPrintability({ ...base, order_no: '', id: '' }).reason, 'missing_pickup_code')
  assert.equal(orderReceiptPrintability({ ...base, items: [{ name: '', quantity: 1, price: 100, amount: 100 }] }).reason, 'incomplete_item')
  assert.equal(orderReceiptPrintability({ ...base, items: [{ name: '合成商品', quantity: 0, price: 100, amount: 0 }] }).reason, 'incomplete_item')
  assert.equal(orderReceiptPrintability({ ...base, total_amount: 'bad', paid_amount: undefined, amount: 'bad' }).reason, 'invalid_amount')
  // Non-table orders print without a table number.
  assert.equal(orderReceiptPrintability({ ...base, table_no: 0, table_label: '' }).ok, true)
})
