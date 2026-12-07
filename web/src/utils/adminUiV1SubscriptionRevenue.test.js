import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const pending = await readFile(new URL('../views/orders/subscription-revenue/SubscriptionPendingView.vue', import.meta.url), 'utf8')
const income = await readFile(new URL('../views/orders/subscription-revenue/SubscriptionIncomeView.vue', import.meta.url), 'utf8')
const expiring = await readFile(new URL('../views/orders/subscription-revenue/SubscriptionExpiringView.vue', import.meta.url), 'utf8')
const css = await readFile(new URL('../views/orders/subscription-revenue/subscription-revenue.css', import.meta.url), 'utf8')
const logic = await readFile(new URL('../views/orders/subscription-revenue/useSubscriptionRevenue.js', import.meta.url), 'utf8')

test('UI V1 subscription revenue: summary strips and 12px no-shadow surfaces', () => {
  for (const page of [pending, income, expiring]) assert.ok(page.includes('class="summary-strip"'))
  assert.ok(css.includes('.subscription-revenue-page .summary-strip'))
  assert.ok(css.includes('.subscription-revenue-page .ds-data-panel'))
  assert.ok(css.includes('border-radius: 12px'))
  assert.doesNotMatch(css, /box-shadow: (?!none)/)
  assert.doesNotMatch(css, /border-radius: (8|16)px/)
})

test('UI V1 subscription revenue: wide tables scroll and dialog fits narrow screens', () => {
  assert.equal((pending.match(/class="table-scroll"/g) || []).length, 3)
  assert.equal((income.match(/class="table-scroll"/g) || []).length, 2)
  assert.equal((expiring.match(/class="table-scroll"/g) || []).length, 1)
  assert.ok(css.includes('.table-scroll { max-width: 100%; overflow-x: auto; }'))
  assert.ok(pending.includes('width="min(720px,calc(100vw-32px))"'))
})

test('UI V1 subscription revenue: Chinese labels and unvalidated price copy', () => {
  assert.doesNotMatch(pending, /\{\{ row\.status \}\}/)
  assert.ok(pending.includes('statusLabel(row.status)'))
  assert.ok(pending.includes('actorRoleLabel('))
  assert.ok(pending.includes('subscriptionStateLabel('))
  for (const label of ['其他状态', '其他渠道', '其他操作者', '微信支付', '人工确认']) assert.ok(logic.includes(label))
  assert.ok(pending.includes('套餐价格为系统配置，尚未经真实商家付费验证'))
})

test('subscription revenue keeps confirm, export and permission entries unchanged', () => {
  assert.ok(pending.includes("auth.hasPermission('customer_order_export')"))
  assert.ok(pending.includes('@click="confirmSubscription(row)"'))
  assert.ok(pending.includes('@click="exportRevenue"'))
  assert.ok(logic.includes('confirmMerchantSubscriptionPayment(row.id'))
})
