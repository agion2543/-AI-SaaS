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

import { adminPathAllowed } from './adminNavigation.js'

test('1-2E action tiers only use real pending settlements and sampled risk lists', () => {
  assert.ok(page.includes("label: '立即处理'"))
  assert.ok(page.includes("label: '需关注'"))
  assert.ok(page.includes("label: '普通信息'"))
  assert.ok(page.includes("title: '待付款结算单'"))
  assert.ok(page.includes('status=pending 结算单累计存量（非未入结算订单）'))
  assert.ok(page.includes('交易额前 20 商家样本'))
  assert.ok(page.includes('非全平台风险总数'))
  assert.ok(page.includes('row.refund_rate > 0.2'))
  assert.ok(page.includes('金额为成功退款、数量为全状态记录，不代表异常'))
  assert.ok(page.includes('v-if="hasActionItems"'))
  assert.doesNotMatch(page, /待结算巡检|区间退款异常|\/admin\/merchants\?risk=high/)
})

test('1-2E entries are gated by the navigation registry and super-only sales data', () => {
  assert.ok(page.includes("adminPathAllowed('/admin/orders'"))
  assert.ok(page.includes("adminPathAllowed('/admin/audit-logs'"))
  assert.ok(page.includes("adminPathAllowed('/admin/merchants/1'"))
  assert.ok(page.includes('当前账号无处理权限'))
  assert.ok(page.includes('<DataPanel v-if="isSuperAdmin" title="平台销售'))
  assert.ok(page.includes('if (!isSuperAdmin.value) { platformSales.value = null; return }'))
  const roles = {
    super: { isSuperAdmin: true, permissions: [] },
    operations: { isSuperAdmin: false, permissions: ['read_only', 'operations'] },
    readonly: { isSuperAdmin: false, permissions: ['read_only'] },
    finance: { isSuperAdmin: false, permissions: ['read_only', 'finance'] },
    system: { isSuperAdmin: false, permissions: ['read_only', 'system_admin'] }
  }
  assert.equal(adminPathAllowed('/admin/orders', roles.super), true)
  assert.equal(adminPathAllowed('/admin/orders', roles.finance), true)
  assert.equal(adminPathAllowed('/admin/orders', roles.operations), false)
  assert.equal(adminPathAllowed('/admin/orders', roles.readonly), false)
  assert.equal(adminPathAllowed('/admin/audit-logs', roles.system), true)
  assert.equal(adminPathAllowed('/admin/audit-logs', roles.operations), false)
  assert.equal(adminPathAllowed('/admin/merchants/1', roles.operations), true)
  assert.equal(adminPathAllowed('/admin/merchants/1', { isSuperAdmin: false, permissions: ['finance'] }), false)
})

test('1-2E metric calibres are labelled and negative net is not truncated', () => {
  assert.ok(page.includes('区间流水参考（支付记录口径）'))
  assert.ok(page.includes('累计订阅付费（含人工确认）'))
  assert.ok(page.includes('累计系统记录交易净额'))
  assert.ok(page.includes('累计系统记录退款'))
  assert.ok(page.includes('平台订阅付费（区间，含人工确认）'))
  assert.ok(page.includes('系统记录净额（区间）'))
  assert.ok(page.includes('非同批商家严格漏斗'))
  assert.ok(page.includes('net_amount: netAmount,'))
  assert.doesNotMatch(page, /Math\.max\(netAmount, 0\)|净额参考|商家总数 \{\{ platformSales/)
  assert.equal(page.match(/商家总数/g).length, 1)
})

test('1-2F-A hero mixed flow leaves first screen and refund patrol shows status', () => {
  const strip = page.slice(page.indexOf('admin-summary-strip'), page.indexOf('action-tiers'))
  assert.ok(!strip.includes('区间流水参考'))
  assert.ok(page.includes('区间流水参考（支付记录口径）：{{ formatMoney(rangeNetRevenue) }}'))
  assert.ok(page.includes('与环图分段不同源'))
  assert.ok(page.includes('非渠道到账'))
  assert.ok(page.includes('最近退款（最近 8 条 · 不限区间）'))
  assert.ok(page.includes('refundStatusLabel(row.status)'))
  assert.ok(page.includes("success: '退款成功'"))
  assert.ok(page.includes('未知状态（'))
  assert.doesNotMatch(page, /heroNetDisplay|animateHeroNet/)
})

test('P1-8 audit panel is hidden as a whole without audit permission', () => {
  // Whole panel gated by canAudit, not only the "view all" button.
  assert.ok(page.includes('<DataPanel v-if="canAudit" title="最近操作审计"'))
  assert.equal(page.match(/title="最近操作审计"/g).length, 1)
  // Registry behaviour behind canAudit: super/system see it, others do not.
  assert.equal(adminPathAllowed('/admin/audit-logs', { isSuperAdmin: true, permissions: [] }), true)
  assert.equal(adminPathAllowed('/admin/audit-logs', { isSuperAdmin: false, permissions: ['read_only', 'system_admin'] }), true)
  assert.equal(adminPathAllowed('/admin/audit-logs', { isSuperAdmin: false, permissions: ['read_only'] }), false)
  assert.equal(adminPathAllowed('/admin/audit-logs', { isSuperAdmin: false, permissions: ['read_only', 'operations'] }), false)
  // Sibling patrol panels stay visible regardless of audit permission.
  assert.ok(page.includes('label="最近商品"'))
  assert.ok(page.includes('label="最近订单"'))
  assert.doesNotMatch(page, /<DataPanel v-if="canAudit" title="(?!最近操作审计)/)
})
