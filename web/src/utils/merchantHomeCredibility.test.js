import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  briefPendingText, decideTableOverview, greetingForHour, overviewScopeLabel,
  storeScopeCompleteness, storeTruncationText, tablePartialText
} from './merchantHomeCredibility.js'

const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')

test('table overview: all success is ready, partial failure is partial, all failure is error', () => {
  assert.equal(decideTableOverview({ participating: 3, succeeded: 3, failed: 0 }).status, 'ready')
  assert.equal(decideTableOverview({ participating: 3, succeeded: 2, failed: 1 }).status, 'partial')
  assert.equal(decideTableOverview({ participating: 3, succeeded: 0, failed: 3 }).status, 'error')
  assert.equal(decideTableOverview({ participating: 0, succeeded: 0, failed: 0 }).status, 'ready')
})

test('table overview: refresh all-failure keeps previous counts marked stale, partial returns incomplete', () => {
  const kept = decideTableOverview({ participating: 2, succeeded: 0, failed: 2, hasPrevious: true })
  assert.equal(kept.keepPrevious, true)
  assert.equal(kept.stale, true)
  assert.equal(kept.complete, false)
  assert.equal(decideTableOverview({ participating: 2, succeeded: 1, failed: 1 }).complete, false)
  assert.match(tablePartialText({ succeeded: 2, failed: 1, participating: 3 }), /2\/3 家门店读取成功，1 家失败/)
})

test('store scope: 20 enabled complete, 21 truncated, total over loaded unloaded, disabled not enabled', () => {
  const ok = storeScopeCompleteness({ total: 20, loaded: 20, enabled: 20, participating: 20 })
  assert.equal(ok.incomplete, false)
  const capped = storeScopeCompleteness({ total: 25, loaded: 25, enabled: 21, participating: 20 })
  assert.equal(capped.truncatedByCap, true)
  assert.equal(capped.dropdownIncomplete, true)
  assert.match(storeTruncationText(capped), /仅统计前 20 家启用门店（已加载启用 21 家）/)
  const paged = storeScopeCompleteness({ total: 150, loaded: 100, enabled: 90, participating: 20 })
  assert.equal(paged.unloaded, true)
  assert.match(storeTruncationText(paged), /接口共 150 条，已加载 100 条，含停用门店/)
  // total 含 disabled：total=30、loaded=30、enabled=18 时不截断、不把 total 当启用数
  const withDisabled = storeScopeCompleteness({ total: 30, loaded: 30, enabled: 18, participating: 18 })
  assert.equal(withDisabled.incomplete, false)
  // total 不可靠时不生成未加载结论
  assert.equal(storeScopeCompleteness({ total: null, loaded: 5, enabled: 5, participating: 5 }).unloaded, false)
})

test('overview scope label names store and period, custom shows dates', () => {
  assert.equal(overviewScopeLabel({ storeId: 0, period: 'today' }), '全部门店 · 今日')
  assert.equal(overviewScopeLabel({ storeId: 7, storeName: '青禾小馆', period: 'yesterday' }), '青禾小馆 · 昨日')
  assert.equal(overviewScopeLabel({ storeId: 7, storeName: '青禾小馆', period: 'custom', startDate: '2026-12-01', endDate: '2026-12-07' }), '青禾小馆 · 2026-12-01 至 2026-12-07')
})

test('greeting follows time of day and brief text carries no pending number', () => {
  assert.equal(greetingForHour(9), '早上好')
  assert.equal(greetingForHour(15), '下午好')
  assert.equal(greetingForHour(20), '晚上好')
  assert.doesNotMatch(briefPendingText(3), /\d/)
  assert.match(briefPendingText(0), /没有待处理/)
})

test('home wiring: single AI entry, all-stores caliber, partial and scope labels, pending strip kept', () => {
  assert.equal((home.match(/AI经营助手/g) || []).length, 1)
  assert.doesNotMatch(home, /AI运营助手|AI营销助手/)
  assert.ok(!home.includes('本门店系统记录'))
  assert.ok(home.includes('全部门店系统记录'))
  assert.ok(home.includes("tableOverviewStatus === 'partial'"))
  assert.ok(home.includes('merchant-order-alert-banner'))
  assert.ok(home.includes("path: '/m/merchant/ai/chat'"))
  assert.ok(home.includes('overviewAppliedScope'))
  // 待处理简报区在 AI 卡之前
  assert.ok(home.indexOf('data-home-section="orders"') < home.indexOf('经营助手') || home.indexOf('data-home-section="orders"') < home.indexOf('AI经营助手'))
})
