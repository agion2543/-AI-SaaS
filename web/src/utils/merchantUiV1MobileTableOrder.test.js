import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const tableBoard = await readFile(new URL('../mobile/merchant/MerchantTableBoard.vue', import.meta.url), 'utf8')
const orderDetail = await readFile(new URL('../mobile/merchant/MerchantOrderDetail.vue', import.meta.url), 'utf8')

test('UI V1 mobile table board and order detail use flat 12px cards without gradients or shadows', () => {
  for (const page of [tableBoard, orderDetail]) {
    assert.doesNotMatch(page, /linear-gradient|radial-gradient/)
    assert.doesNotMatch(page, /box-shadow: (?!var\(--sq-shadow-card\))/) // UI批4吸底动作区令牌阴影
    assert.doesNotMatch(page, /border-radius: (?:8|16)px/)
    assert.ok(page.includes('border-radius: 12px'))
  }
})

test('UI V1 status is carried by text labels, not color alone', () => {
  assert.ok(tableBoard.includes('<span class="status-pill">{{ table.status_label }}</span>'))
  assert.ok(tableBoard.includes('<span class="status-pill">{{ selectedTable.status_label }}</span>'))
  assert.ok(orderDetail.includes('<div class="status-text">{{ statusText }}</div>'))
})

test('UI V1 keeps table and order actions wired', () => {
  // UI批4：动作经 SqOrderActions 数据驱动分发，条件与处理器不变
  assert.ok(tableBoard.includes("add('confirm_payment', '已核对到账，确认收款'"))
  assert.ok(tableBoard.includes('runOrderAction(key)'))
  assert.ok(tableBoard.includes('runTableAction(key)'))
  assert.ok(orderDetail.includes('confirmPayment, rejectMark:'))
  assert.ok(orderDetail.includes('manualRefund: openManualRefundPopup'))
})
