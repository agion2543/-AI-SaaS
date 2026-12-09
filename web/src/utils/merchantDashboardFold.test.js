import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const view = await readFile(new URL('../views/merchants/MerchantDashboardView.vue', import.meta.url), 'utf8')
const ops = await readFile(new URL('../views/merchants/MerchantOpsDashboardView.vue', import.meta.url), 'utf8')
const monthly = await readFile(new URL('../views/merchants/MerchantMonthlyReviewView.vue', import.meta.url), 'utf8')

test('overview answers only today: four numbers, week bars, one-sentence daily, max three todos', () => {
  for (const label of ['今日系统确认交易', '今日订单', '待确认收款', '待处理订单', '近 7 日走势', '今日日报', 'dailySentence', 'overviewTodos', 'list.slice(0, 3)']) assert.ok(view.includes(label), label)
  for (const gone of ['今日下单时段', '今日订单状态', '近 7 日商品排行', '今日应收', '今日系统记录净额', 'daily-ledger', '顾客经营资产', '热销商品', '最近订单', '最近线索', 'priority-notice']) assert.ok(!view.slice(0, view.indexOf('<script setup>')).includes(gone), gone)
  assert.ok(view.includes('看时段、排行与证据分级'))
  assert.ok(view.includes("router.push('/merchant/ops-dashboard?tab=daily')"))
  assert.ok(view.includes("router.push('/merchant/ops-dashboard?tab=dormant')"))
})

test('overview first load shows a skeleton', () => {
  assert.ok(view.includes('<el-skeleton :loading="firstLoading"'))
  assert.ok(view.includes('const firstLoading = ref(true)'))
})

test('analysis page keeps evidence, ranking and period detail without duplicated daily numbers', () => {
  for (const label of ['系统确认交易金额 L1', '商家确认 L2', '来源未核实 L0', '渠道验证 L3 未接入', '商品排行', '经营同环比']) assert.ok(ops.includes(label), label)
  assert.ok(!ops.includes('class="daily-numbers"'))
  assert.ok(!ops.includes('<el-table :data="daily.by_channel"'))
  assert.ok(ops.includes('v-if="healthCheck.items.length || healthPartialError"'))
  assert.ok(ops.includes('v-if="daily.manual_redemption_count || daily.manual_redemption_amount_cents"'))
})

test('monthly review is whole-month only and hides empty sections', () => {
  for (const label of ['本月系统确认交易金额', '近 6 个月走势', '本月每天卖了多少', '时段与菜品']) assert.ok(monthly.includes(label), label)
  assert.ok(monthly.includes('v-if="data.actions?.length"'))
  assert.ok(monthly.includes('v-if="data.promotion_matches?.length"'))
  assert.ok(monthly.includes('data.time_slots.filter'))
})
