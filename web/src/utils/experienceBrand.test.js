import test from 'node:test'
import assert from 'node:assert/strict'
import { DEFAULT_BRAND_COLOR, normalizeBrandColor, safeBrandColor, contrastWithWhite } from './experienceBrand.js'

test('invalid or empty brand colour falls back to default', () => {
  assert.equal(normalizeBrandColor('red'), '')
  assert.equal(safeBrandColor(''), DEFAULT_BRAND_COLOR)
  assert.equal(safeBrandColor('#xyz123'), DEFAULT_BRAND_COLOR)
})

test('dark brand colour is kept, light colour is darkened for white text', () => {
  assert.equal(safeBrandColor('#7C2D12'), '#7c2d12')
  const light = safeBrandColor('#facc15')
  assert.notEqual(light, '#facc15')
  assert.ok(contrastWithWhite(light) >= 4.5)
})
