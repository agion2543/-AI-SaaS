import test from 'node:test'
import assert from 'node:assert/strict'
import { splitEventType, metricTotal, sourceTotals, dailySeries, configCompleteness, funnelStages, formatRate } from './experienceStats.js'

test('splits source prefixes, plain is table manual', () => {
  assert.deepEqual(splitEventType('draft_prepared'), { source: 'table', type: 'draft_prepared' })
  assert.deepEqual(splitEventType('order_platform_clicked'), { source: 'order', type: 'platform_clicked' })
  assert.deepEqual(splitEventType('external_entry_viewed'), { source: 'external', type: 'entry_viewed' })
})
test('totals metric across sources and per source', () => {
  const rows = [
    { event_type: 'entry_viewed', count: 5 }, { event_type: 'order_entry_viewed', count: 3 },
    { event_type: 'external_draft_prepared', count: 2 }, { event_type: 'platform_clicked', count: 1 },
  ]
  assert.equal(metricTotal(rows, 'entry_viewed'), 8)
  const s = sourceTotals(rows)
  assert.equal(s.find(x => x.key === 'table').entry, 5)
  assert.equal(s.find(x => x.key === 'order').entry, 3)
  assert.equal(s.find(x => x.key === 'external').draft, 2)
})
test('daily series fills missing days with zero', () => {
  const series = dailySeries([{ day: '2026-12-31', event_type: 'order_entry_viewed', count: 4 }], 'entry_viewed', 7, new Date(2026, 11, 31))
  assert.equal(series.length, 7)
  assert.equal(series[6].count, 4)
  assert.equal(series[0].count, 0)
})
test('completeness percent', () => {
  assert.equal(configCompleteness({ enabled: true, platformCount: 1, hasDeskUrl: false }).percent, 67)
  assert.equal(configCompleteness({ enabled: false, platformCount: 0, hasDeskUrl: false }).percent, 0)
})

test('funnel stages with conversion rates and source split', () => {
  const rows = [
    { event_type: 'entry_viewed', count: 100 }, { event_type: 'entry_clicked', count: 40 },
    { event_type: 'draft_prepared', count: 20 }, { event_type: 'platform_clicked', count: 10 },
    { event_type: 'coupon_claimed', count: 8 }, { event_type: 'coupon_redeemed', count: 4 },
    { event_type: 'feedback_submitted', count: 2 }, { event_type: 'order_entry_viewed', count: 10 },
  ]
  const funnel = funnelStages(rows)
  assert.equal(funnel[0].count, 110)
  assert.equal(funnel[1].label, '入口点击')
  assert.equal(Math.round(funnel[3].rateFromEntry), 9)
  assert.equal(funnelStages(rows, 'order')[0].count, 10)
  assert.equal(funnelStages(rows, 'table')[6].count, 2)
  assert.equal(formatRate(12.34), '12.3%')
})

test('one-sentence conclusion stays within recorded-action calibre', async () => {
  const { experienceConclusion } = await import('./experienceStats.js')
  assert.match(experienceConclusion([]), /暂无已记录操作/)
  assert.match(experienceConclusion([{ event_type: 'entry_viewed', count: 10 }]), /尚无草稿整理/)
  const text = experienceConclusion([
    { event_type: 'entry_viewed', count: 100 }, { event_type: 'draft_prepared', count: 20 },
    { event_type: 'platform_clicked', count: 10 }, { event_type: 'feedback_submitted', count: 2 },
  ], [{ event_type: 'entry_viewed', count: 80 }])
  assert.match(text, /打开到跳转为 10\.0%/)
  assert.match(text, /增加 20 次/)
  assert.match(text, /不代表已发布/)
  assert.doesNotMatch(text, /好评|成交|收入增加/)
})

test('zhongcaoka standalone metrics and funnel hide coupon claim/redeem, shangqing keeps them', async () => {
  const { visibleExperienceMetrics, EXPERIENCE_METRICS, experienceConclusion } = await import('./experienceStats.js')
  const standaloneLabels = visibleExperienceMetrics(true).map(m => m.label)
  assert.ok(!standaloneLabels.includes('领券登记'))
  assert.ok(!standaloneLabels.includes('手动核销确认'))
  assert.ok(standaloneLabels.includes('入口打开'))
  assert.ok(standaloneLabels.includes('私下反馈'))
  const shangqingLabels = visibleExperienceMetrics(false).map(m => m.label)
  assert.ok(shangqingLabels.includes('领券登记'))
  assert.ok(shangqingLabels.includes('手动核销确认'))
  assert.equal(visibleExperienceMetrics().length, EXPERIENCE_METRICS.length)
  const rows = [
    { event_type: 'entry_viewed', count: 100 }, { event_type: 'draft_prepared', count: 20 },
    { event_type: 'platform_clicked', count: 10 }, { event_type: 'coupon_claimed', count: 8 },
    { event_type: 'coupon_redeemed', count: 4 }, { event_type: 'feedback_submitted', count: 2 },
  ]
  const standaloneFunnel = funnelStages(rows, '', true)
  assert.deepEqual(standaloneFunnel.map(s => s.key),
    ['entry_viewed', 'entry_clicked', 'draft_prepared', 'platform_clicked', 'feedback_submitted'])
  // rate chain skips removed coupon stages: feedback compares to platform jump
  assert.equal(Math.round(standaloneFunnel[4].rateFromPrevious), 20)
  assert.deepEqual(funnelStages(rows).map(s => s.key),
    ['entry_viewed', 'entry_clicked', 'draft_prepared', 'platform_clicked', 'coupon_claimed', 'coupon_redeemed', 'feedback_submitted'])
  // conclusion layer never mentions coupon claim/redeem calibre
  assert.doesNotMatch(experienceConclusion(rows), /领券|核销/)
  assert.doesNotMatch(experienceConclusion([{ event_type: 'coupon_claimed', count: 3 }]), /领券|核销/)
})
