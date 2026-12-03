import test from 'node:test'
import assert from 'node:assert/strict'
import { formatLocalDate, formatLocalDateTime, positiveBadgeValue } from './visibleDisplay.js'

test('visible date time removes ISO separators and timezone suffixes', () => {
  const value = '2026-12-03T17:37:54+08:00'
  const formatted = formatLocalDateTime(value)
  assert.match(formatted, /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/)
  assert.ok(!formatted.includes('T'))
  assert.ok(!formatted.includes('+08:00'))
})

test('visible date keeps date-only values on the same calendar day', () => {
  assert.equal(formatLocalDate('2026-12-03'), '2026-12-03')
  assert.equal(formatLocalDate('2026-12-03T00:00:00+08:00'), formatLocalDate(new Date('2026-12-03T00:00:00+08:00')))
})

test('visible date helpers use fallbacks for empty or invalid values', () => {
  assert.equal(formatLocalDateTime(''), '-')
  assert.equal(formatLocalDateTime('not-a-date', '暂无'), '暂无')
  assert.equal(formatLocalDate(null, '不限'), '不限')
})

test('positive badge value hides zero and invalid counts', () => {
  assert.equal(positiveBadgeValue(3), 3)
  assert.equal(positiveBadgeValue('2'), 2)
  assert.equal(positiveBadgeValue(0), undefined)
  assert.equal(positiveBadgeValue(-1), undefined)
  assert.equal(positiveBadgeValue(''), undefined)
  assert.equal(positiveBadgeValue(null), undefined)
})
