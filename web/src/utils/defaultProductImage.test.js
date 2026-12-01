import test from 'node:test'
import assert from 'node:assert/strict'
import { DEFAULT_PRODUCT_IMAGE } from './defaultProductImage.js'

test('default product image is an inline SVG, not an external placeholder service', () => {
  assert.ok(DEFAULT_PRODUCT_IMAGE.startsWith('data:image/svg+xml,'))
  assert.ok(!DEFAULT_PRODUCT_IMAGE.startsWith('http'))
  assert.ok(!DEFAULT_PRODUCT_IMAGE.includes('placeholder'))
  assert.ok(!DEFAULT_PRODUCT_IMAGE.includes('via.placeholder.com'))
})
