import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/orders/OrdersAnomaliesView.vue', import.meta.url), 'utf8')
const css = await readFile(new URL('../views/orders/orders.css', import.meta.url), 'utf8')
const logic = await readFile(new URL('../views/orders/useOrders.js', import.meta.url), 'utf8')

test('UI V1 admin anomalies: summary strip above filters and 12px no-shadow surfaces', () => {
  assert.ok(page.includes('class="summary-strip"'))
  assert.ok(page.indexOf('summary-strip') < page.indexOf('chip-strip'))
  assert.ok(page.indexOf('summary-strip') < page.indexOf('filter-collapse'))
  for (const label of ['全部异常', '高风险', '需处理', '观察', '当前筛选']) {
    assert.ok(page.includes(label))
  }
  assert.ok(css.includes('.finance-page .chip-strip button'))
  assert.ok(css.includes('.finance-page .ds-data-panel'))
  assert.ok(css.includes('border-radius: 12px'))
  assert.doesNotMatch(css, /box-shadow: (?!none)/)
})

test('UI V1 admin anomalies: Chinese labels, wide table scroll, refund dialog responsive', () => {
  assert.doesNotMatch(page, /prop="(payment_channel|order_type|refund_status|status)"/)
  assert.ok(page.includes('orderTypeLabel(row.order_type)'))
  assert.ok(page.includes('paymentChannelLabel(row.payment_channel)'))
  assert.ok(page.includes('refundLabel(row.refund_status)'))
  assert.ok(page.includes('statusLabel(row.status)'))
  for (const label of ['扫码点单', '商家收款码', '付款确认中', '其他渠道', '其他状态']) {
    assert.ok(logic.includes(label))
  }
  assert.equal((page.match(/class="table-scroll"/g) || []).length, 1)
  assert.ok(page.includes('width="min(520px,calc(100vw-32px))"'))
})

test('admin anomalies keeps follow-up and refund handling entries unchanged', () => {
  assert.ok(page.includes('@click="createExceptionFollowUp(row)"'))
  assert.ok(page.includes(':disabled="!canRefund(row)"'))
  assert.ok(page.includes('@click="openRefund(row)"'))
  assert.ok(page.includes('@click="submitRefund"'))
})
