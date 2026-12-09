import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const view = await readFile(new URL('../views/merchants/MerchantOrderDetailView.vue', import.meta.url), 'utf8')

test('aftersale refund lives in a right drawer, not in the main detail flow', () => {
  assert.doesNotMatch(view, /<DataPanel eyebrow="AFTERSALE"/)
  assert.ok(view.includes(`<el-drawer v-model="refundDrawerVisible" :title="pageActions.orderDetail.refundRecordsEntry ? '退款记录' : '售后退款'" size="min(680px, 100%)" destroy-on-close>`))
  assert.ok(view.includes('const refundDrawerVisible = ref(false)'))
  assert.ok(view.includes('refundDrawerVisible.value = true'))
  // Drawer content keeps the refund status, amounts, records and advice.
  const drawerAt = view.indexOf('<el-drawer')
  const drawer = view.slice(drawerAt, view.indexOf('</el-drawer>', drawerAt))
  assert.ok(drawer.includes('refund-dashboard'))
  assert.ok(drawer.includes('refund-advice'))
  assert.ok(drawer.includes('refund-records'))
  assert.ok(drawer.includes('该订单暂无退款记录'))
  assert.ok(drawer.includes('openRefundForm'))
})

test('receipt printing stays in the main detail area and the refund form stays a dialog', () => {
  const drawerAt = view.indexOf('<el-drawer')
  const main = view.slice(0, drawerAt)
  assert.ok(main.includes('打印订单小票'))
  assert.ok(main.includes('打印小票'))
  assert.ok(main.includes('打印含追加记录小票'))
  assert.ok(view.includes('<el-dialog v-model="refundDialogVisible" title="售后退款记录"'))
  assert.ok(view.includes('const openRefundForm = () => {'))
  assert.ok(view.includes('refundDialogVisible.value = true'))
})
