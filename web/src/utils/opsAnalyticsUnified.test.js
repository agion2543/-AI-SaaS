import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const view = readFileSync(new URL('../views/merchants/MerchantOpsDashboardView.vue', import.meta.url), 'utf8')
const api = readFileSync(new URL('../api/modules.js', import.meta.url), 'utf8')
const monthly = readFileSync(new URL('../views/merchants/MerchantMonthlyReviewView.vue', import.meta.url), 'utf8')

test('P1-B unified analytics endpoint and evidence grading labels', () => {
  assert.ok(api.includes("fetchOpsAnalytics = (params) => http.get('/merchant/ops-dashboard/analytics'"))
  for (const label of ['系统确认交易金额 L1', '商家确认 L2', '来源未核实 L0', '渠道验证 L3 未接入', '系统记录退款 R1', '系统记录净额']) {
    assert.ok(view.includes(label), label)
  }
  assert.ok(!view.includes('>交易额<'))
  assert.ok(!monthly.includes('营业额'))
})

test('P1-B period and store filters link overview, daily, product, monthly', () => {
  for (const period of ['value="today"', 'value="week"', 'value="month"', 'value="custom"']) {
    assert.ok(view.includes(period), period)
  }
  assert.ok(view.includes('fetchOpsDailySummary({ date: dailyDate.value, ...storeParams() })'))
  assert.ok(view.includes('fetchOpsPeriodComparisons({ date: dailyDate.value, ...storeParams() })'))
  assert.ok(view.includes('fetchOpsProductHealth({ days: healthDays.value, ...storeParams() })'))
  assert.ok(view.includes(':store-id="selectedStoreId || 0"'))
  assert.ok(monthly.includes('params.store_id = props.storeId'))
  assert.ok(view.includes('@click="openAnalyticsDay(d.date)"'))
})
