import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const dash = readFileSync(new URL('../views/dashboard/DashboardView.vue', import.meta.url), 'utf8')
const report = readFileSync(new URL('../views/platform/PlatformReportView.vue', import.meta.url), 'utf8')
const heat = readFileSync(new URL('../components/design/OpsCalendarHeat.vue', import.meta.url), 'utf8')

test('platform sales separated from merchant trade on admin home', () => {
  assert.ok(dash.includes('平台销售（SaaS 自身）'))
  assert.ok(dash.includes('fetchAdminPlatformReport'))
  assert.ok(dash.includes('套餐档位销售占比'))
  assert.ok(dash.includes('含人工确认，非渠道到账'))
  assert.ok(dash.includes('全平台商家系统确认交易'))
})

test('platform report labels merchant trade vs subscription paid', () => {
  assert.ok(report.includes('全平台商家系统确认交易'))
  assert.ok(report.includes('平台订阅付费（含人工确认）'))
  assert.ok(report.includes('plan_sales'))
  assert.ok(!report.includes('门店营业额'))
  assert.ok(heat.includes('系统确认交易'))
  assert.ok(!heat.includes('营业额'))
})
