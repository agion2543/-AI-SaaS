import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const view = await readFile(new URL('../views/merchants/MerchantDashboardView.vue', import.meta.url), 'utf8')
const ops = await readFile(new URL('../views/merchants/MerchantOpsDashboardView.vue', import.meta.url), 'utf8')
const monthly = await readFile(new URL('../views/merchants/MerchantMonthlyReviewView.vue', import.meta.url), 'utf8')

test('overview cockpit: five zones, four core cards, trend, operations, reminders', () => {
  for (const label of ['经营概览', '实时了解门店经营情况', '全部门店', '今日', '昨日', '自定义', '订单金额', '有效订单数', '系统记录退款金额', '系统记录净额', '客单价', '近 7 日订单金额走势', '查看经营分析', '门店运营状态', '使用中桌台', '待处理订单', '经营提醒', '近期动态', 'fetchMerchantOverview']) assert.ok(view.includes(label), label)
  for (const gone of ['库存预警', '今日下单时段', '商品排行', '最近订单列表', 'linear-gradient']) assert.ok(!view.includes(gone), gone)
  assert.ok(view.includes("router.push('/merchant/ops-dashboard?tab=daily')"))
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
