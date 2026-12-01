import test from 'node:test'
import assert from 'node:assert/strict'
import { COUNT_UP_DURATION_MS, animateCountUp, countUpValue, easeOutCubic } from './countUp.js'

test('easeOutCubic clamps to 0–1 and eases out', () => {
  assert.equal(easeOutCubic(0), 0)
  assert.equal(easeOutCubic(1), 1)
  assert.equal(easeOutCubic(-2), 0)
  assert.equal(easeOutCubic(3), 1)
  // Ease out: halfway through time, more than halfway through value.
  assert.ok(easeOutCubic(0.5) > 0.5)
  assert.equal(easeOutCubic(0.5), 0.875)
})

test('countUpValue interpolates from start to end and clamps at duration', () => {
  assert.equal(countUpValue(0, 100, 0), 0)
  assert.equal(countUpValue(0, 100, COUNT_UP_DURATION_MS), 100)
  assert.equal(countUpValue(0, 100, COUNT_UP_DURATION_MS + 500), 100)
  assert.equal(countUpValue(0, 100, COUNT_UP_DURATION_MS / 2), 87.5)
  assert.equal(countUpValue(100, 0, COUNT_UP_DURATION_MS / 2), 12.5)
  assert.equal(countUpValue(0, 100, -50), 0)
})

test('countUpValue with zero duration jumps to the target', () => {
  assert.equal(countUpValue(0, 42, 0, 0), 42)
  assert.equal(countUpValue(0, 42, 0, -10), 42)
})

test('animateCountUp without requestAnimationFrame jumps straight to the target', () => {
  const seen = []
  const cancel = animateCountUp({ from: 0, to: 250, onUpdate: (value) => seen.push(value) })
  assert.deepEqual(seen, [250])
  assert.equal(typeof cancel, 'function')
  cancel()
})
