import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { aiTodaySummarySource, overviewScopeMatches, todayMetricDisplay, validatedTodaySummary } from './merchantHomeMetrics.js'
import { createLatestRequestGuard } from './latestRequest.js'

const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')

const todaySummary = {
  period: 'today', store_id: 0, start_date: '2026-12-15', end_date: '2026-12-15',
  order_count: 7, trade_cents: 12345, merchant_confirmed_cents: 10000, unverified_cents: 2345
}

test('validated today summary accepts only today all-stores scope', () => {
  assert.deepEqual(validatedTodaySummary(todaySummary), {
    orderCount: 7, tradeCents: 12345, merchantConfirmedCents: 10000,
    unverifiedCents: 2345, startDate: '2026-12-15', endDate: '2026-12-15'
  })
  assert.equal(validatedTodaySummary({ ...todaySummary, period: 'yesterday' }), null)
  assert.equal(validatedTodaySummary({ ...todaySummary, store_id: 3 }), null)
  assert.equal(validatedTodaySummary({ ...todaySummary, end_date: '2026-12-16' }), null)
  assert.equal(validatedTodaySummary({ ...todaySummary, order_count: null }), null)
  assert.equal(validatedTodaySummary({ ...todaySummary, trade_cents: '12345' }), null)
  assert.equal(validatedTodaySummary(null), null)
  assert.equal(validatedTodaySummary({}), null)
})

test('real zero today summary stays zero, unknown stays unknown', () => {
  const zero = validatedTodaySummary({ ...todaySummary, order_count: 0, trade_cents: 0, merchant_confirmed_cents: 0, unverified_cents: 0 })
  assert.equal(todayMetricDisplay({ isStaff: false, status: 'ready', summary: zero }).ordersText, '0')
  assert.equal(todayMetricDisplay({ isStaff: false, status: 'ready', summary: zero }).revenueCents, 0)
  const failed = todayMetricDisplay({ isStaff: false, status: 'error', summary: null })
  assert.equal(failed.ordersText, '—')
  assert.equal(failed.revenueCents, null)
  assert.match(failed.note, /加载失败/)
  const loading = todayMetricDisplay({ isStaff: false, status: 'loading', summary: null })
  assert.equal(loading.ordersText, '—')
})

test('staff today metric is dash with permission note, never estimated', () => {
  const display = todayMetricDisplay({ isStaff: true, status: 'ready', summary: validatedTodaySummary(todaySummary) })
  assert.equal(display.ordersText, '—')
  assert.equal(display.revenueCents, null)
  assert.match(display.note, /暂无该项统计权限/)
  assert.equal(aiTodaySummarySource({ isStaff: true, status: 'ready', summary: validatedTodaySummary(todaySummary) }), null)
})

test('stale refresh keeps top values labelled, AI copy shows numbers only when ready', () => {
  const summary = validatedTodaySummary(todaySummary)
  const stale = todayMetricDisplay({ isStaff: false, status: 'stale', summary })
  assert.equal(stale.ordersText, '7')
  assert.match(stale.note, /显示上一次数据/)
  assert.equal(aiTodaySummarySource({ isStaff: false, status: 'ready', summary }), summary)
  assert.equal(aiTodaySummarySource({ isStaff: false, status: 'stale', summary }), null)
  assert.equal(aiTodaySummarySource({ isStaff: false, status: 'error', summary }), null)
  assert.equal(aiTodaySummarySource({ isStaff: false, status: 'loading', summary }), null)
})

test('overview scope must match requested period store and custom dates', () => {
  assert.equal(overviewScopeMatches(todaySummary, { period: 'today', storeId: 0 }), true)
  assert.equal(overviewScopeMatches(todaySummary, { period: 'yesterday', storeId: 0 }), false)
  assert.equal(overviewScopeMatches(todaySummary, { period: 'today', storeId: 2 }), false)
  const custom = { period: 'custom', store_id: 2, start_date: '2026-12-01', end_date: '2026-12-10' }
  assert.equal(overviewScopeMatches(custom, { period: 'custom', storeId: 2, startDate: '2026-12-01', endDate: '2026-12-10' }), true)
  assert.equal(overviewScopeMatches(custom, { period: 'custom', storeId: 2, startDate: '2026-12-02', endDate: '2026-12-10' }), false)
})

test('latest request guard drops slower earlier overview response', async () => {
  const guard = createLatestRequestGuard()
  const applied = []
  let releaseFirst
  const first = guard.run(() => new Promise((resolve) => { releaseFirst = () => resolve('yesterday') }),
    { onSuccess: (v) => applied.push(v) })
  const second = guard.run(async () => 'today', { onSuccess: (v) => applied.push(v) })
  await second
  releaseFirst()
  await first
  assert.deepEqual(applied, ['today'])
})

test('home wiring: today metrics decoupled, no local order aggregation', () => {
  assert.ok(home.includes('loadTodaySummary'))
  assert.ok(home.includes("const params = { period: 'today' }"))
  assert.ok(home.includes('validatedTodaySummary(res?.data?.summary)'))
  assert.ok(home.includes('overviewScopeMatches(data.summary, request)'))
  assert.ok(home.includes('createLatestRequestGuard()'))
  assert.doesNotMatch(home, /periodComparisons/)
  assert.doesNotMatch(home, /animateStatsTo|animateCountUp/)
  // loadOrders only fills the pending list; it must not compute metrics.
  const loadOrders = home.slice(home.indexOf('async function loadOrders()'), home.indexOf('async function loadTableOverview()'))
  assert.doesNotMatch(loadOrders, /todayOrders|todayRevenue|toDateString|monthStart/)
  // Overview loader must not write the top today metrics.
  const loadOverview = home.slice(home.indexOf('async function loadOverview()'), home.indexOf('function setOverviewPeriod'))
  assert.doesNotMatch(loadOverview, /stats\.value\.today/)
  assert.doesNotMatch(loadOverview, /overviewLoading\.value\) return/)
  // AI copy reads the validated today summary, not the overview filter.
  assert.ok(home.includes('aiTodaySummarySource({ isStaff, status: todayMetricStatus.value, summary: todaySummary.value })'))
  assert.ok(home.includes('当前账号暂无该项统计权限') || home.includes('todayDisplay.note'))
})
