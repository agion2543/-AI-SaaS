import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const view = await readFile(new URL('../views/merchants/MerchantDashboardView.vue', import.meta.url), 'utf8')

test('dashboard has exactly the seven spec sections, verified against the file', () => {
  // Appendix item 2 of the UI design spec: enumerate the 7 sections before folding.
  const sections = [
    '今日经营日报',
    '今日优先动作',
    '顾客经营资产',
    '热销商品',
    '低动销商品',
    '最近订单',
    '最近线索'
  ]
  for (const title of sections) {
    assert.ok(view.includes(`title="${title}"`), `missing section: ${title}`)
  }
  assert.equal((view.match(/<DataPanel/g) || []).length, 7)
})

test('dashboard first screen keeps daily report, priority actions and one overview strip; the rest folds', () => {
  const foldAt = view.indexOf('class="dashboard-more"')
  assert.ok(foldAt > -1, 'missing dashboard-more fold')
  const firstScreen = view.slice(0, foldAt)
  const folded = view.slice(foldAt)
  assert.ok(firstScreen.includes('title="今日经营日报"'))
  assert.ok(firstScreen.includes('title="今日优先动作"'))
  assert.ok(firstScreen.includes('class="overview-strip"'))
  for (const label of ['今日订单', '今日应收', '待确认收款', '今日系统记录净额']) assert.ok(firstScreen.includes(label))
  assert.doesNotMatch(firstScreen, /PageHero|MetricCard|库存/)
  for (const title of ['顾客经营资产', '热销商品', '低动销商品', '最近订单', '最近线索']) {
    assert.ok(!firstScreen.includes(`title="${title}"`), `${title} should be folded`)
    assert.ok(folded.includes(`title="${title}"`), `${title} should be inside the fold`)
  }
  assert.ok(folded.includes('更多经营详情'))
})

test('dashboard first load shows a skeleton and tables explain their empty state', () => {
  assert.ok(view.includes('<el-skeleton :loading="firstLoading"'))
  assert.ok(view.includes('const firstLoading = ref(true)'))
  assert.ok(view.includes('暂无商品销量数据，产生销量后自动出现'))
  assert.ok(view.includes('暂无订单，顾客扫码下单后出现在这里'))
})

test('overview is today-focused charts distinct from monthly review', () => {
  for (const label of ['近 7 日系统确认交易 L1','今日下单时段','今日订单状态','近 7 日商品排行','当日小结','渠道验证 L3 未接入']) assert.ok(view.includes(label), label)
  assert.ok(view.includes("fetchOpsAnalytics({ period: 'custom'"))
  assert.ok(!view.includes('class="cashier-flow"'))
  assert.ok(!view.includes('class="shortcut-grid"'))
  assert.ok(!view.includes('Math.max(todayPaidAmount.value - todayRefundAmount.value, 0)'))
})

test('today board columns stretch to equal height without large blank areas', () => {
  assert.ok(view.includes('grid-template-columns:1.35fr 1fr 1fr;align-items:stretch'))
  assert.ok(view.includes('.chart-block{display:flex;flex-direction:column'))
  assert.ok(view.includes('.week-bars{flex:1;'))
  assert.ok(view.includes('.today-conclusion{margin-top:auto;'))
  assert.ok(view.includes('.chart-title--sub{margin-top:auto;'))
})
