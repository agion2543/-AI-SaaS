import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { buildQrImage, resolveQrDisplayUrl } from './qrImage.js'

test('qr image is generated locally as a data URL and cached', async () => {
  const value = 'https://example.com/store/3?share_code=local-qr-test'
  const first = await buildQrImage(value)
  assert.ok(first.startsWith('data:image/png;base64,'))
  const second = await buildQrImage(value)
  assert.equal(second, first)
  assert.equal(resolveQrDisplayUrl(value), first)
})

test('data image and image URLs are returned directly unless broken', async () => {
  assert.equal(resolveQrDisplayUrl('data:image/png;base64,abc'), 'data:image/png;base64,abc')
  assert.equal(resolveQrDisplayUrl('https://example.com/qr.png?v=1'), 'https://example.com/qr.png?v=1')
  assert.equal(resolveQrDisplayUrl(''), '')

  const brokenFallback = await buildQrImage('https://example.com/broken-qr.png')
  assert.ok(brokenFallback.startsWith('data:image/png;base64,'))
  assert.equal(resolveQrDisplayUrl('https://example.com/broken-qr.png', true), brokenFallback)
})

test('qr views do not use an external qr generator service', async () => {
  const externalGenerator = ['api', 'qr' + 'server', 'com'].join('.')
  const files = [
    '../views/customer/CustomerOrderSuccessView.vue',
    '../views/customer/CustomerStoreView.vue',
    '../views/merchants/MerchantDetailView.vue',
    '../views/merchants/MerchantPaymentSettingsView.vue',
    '../views/merchants/MerchantSubscriptionView.vue'
  ]
  for (const file of files) {
    const source = await readFile(new URL(file, import.meta.url), 'utf8')
    assert.ok(!source.includes(externalGenerator))
    assert.match(source, /utils\/qrImage\.js/)
  }
})
