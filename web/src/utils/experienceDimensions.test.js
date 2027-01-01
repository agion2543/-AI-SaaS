import test from 'node:test'
import assert from 'node:assert/strict'
import { EXPERIENCE_DIMENSIONS, dimensionByKey, toggleDimensionKeyword } from './experienceDimensions.js'

test('every dimension has neutral or negative options', () => {
  for (const d of EXPERIENCE_DIMENSIONS) {
    assert.ok(d.keywords.some(k => /一般|中规|偏|久|吵|不太/.test(k)), d.key)
  }
})

test('single choice replaces', () => {
  const pace = dimensionByKey('pace')
  assert.deepEqual(toggleDimensionKeyword(pace, ['上菜快'], '等得有点久'), ['等得有点久'])
  assert.deepEqual(toggleDimensionKeyword(pace, ['上菜快'], '上菜快'), [])
})

test('multi choice respects max and mutex', () => {
  const value = dimensionByKey('value')
  assert.deepEqual(toggleDimensionKeyword(value, ['分量足'], '分量一般'), ['分量一般'])
  assert.equal(toggleDimensionKeyword(value, ['分量足', '价格实惠', '丰俭由人'], '性价比合适'), null)
})
