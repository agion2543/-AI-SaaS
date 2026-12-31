import test from 'node:test'
import assert from 'node:assert/strict'
import { splitEventType, metricTotal, sourceTotals, dailySeries, configCompleteness } from './experienceStats.js'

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
