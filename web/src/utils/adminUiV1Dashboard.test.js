import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const page = await readFile(new URL('../views/dashboard/DashboardView.vue', import.meta.url), 'utf8')
const api = await readFile(new URL('../api/modules.js', import.meta.url), 'utf8')

test('UI V1 admin dashboard uses PageHeader and one flat summary strip', () => {
  assert.ok(page.includes('<PageHeader'))
  assert.ok(page.includes('class="summary-strip admin-summary-strip"'))
  assert.ok(page.includes('border-radius:12px;box-shadow:none'))
  assert.doesNotMatch(page, /kpi-grid|kpi-card|PageHero|MetricCard|linear-gradient|radial-gradient/)
  assert.doesNotMatch(page, /box-shadow: (?!none)/)
})

test('admin dashboard keeps real endpoints and honest empty/error states', () => {
  assert.ok(api.includes("fetchDashboard = (params) => http.get('/admin/dashboard'"))
  assert.ok(page.includes('fetchAdminConversionFunnel()'))
  assert.ok(page.includes('未取得真实接口数据，因此不展示估算数字'))
  assert.ok(page.includes('暂无转化漏斗数据'))
  assert.ok(page.includes('暂无收入结构数据'))
  assert.ok(page.includes('暂无商家经营数据'))
})
