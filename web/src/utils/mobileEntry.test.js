import test from 'node:test'
import assert from 'node:assert/strict'
import { legacyMobileHashToCleanPath, normalizeLegacyMobileHashUrl, pcMobileFallbackUrl } from './mobileEntry.js'

test('legacy mobile hash URLs normalize to clean mobile paths', () => {
  assert.equal(legacyMobileHashToCleanPath({ pathname: '/mobile.html', hash: '#/m/merchant/login' }), '/m/merchant/login')
  assert.equal(legacyMobileHashToCleanPath({ pathname: '/mobile.html', hash: '#/m/store/3?table=A1' }), '/m/store/3?table=A1')
  assert.equal(legacyMobileHashToCleanPath({ pathname: '/mobile.html', search: '?from=qr', hash: '#/m/store/3' }), '/m/store/3?from=qr')
  assert.equal(legacyMobileHashToCleanPath({ pathname: '/merchant/login', hash: '#/m/merchant/login' }), '')
})

test('normalizeLegacyMobileHashUrl replaces the browser URL without reload', () => {
  let replaced = ''
  const history = { state: { ok: true }, replaceState: (_state, _title, url) => { replaced = url } }
  assert.equal(normalizeLegacyMobileHashUrl({ pathname: '/mobile.html', search: '', hash: '#/m/merchant/register' }, history), true)
  assert.equal(replaced, '/m/merchant/register')
})

test('PC fallback sends clean mobile paths to the mobile entry if Nginx is stale', () => {
  assert.equal(pcMobileFallbackUrl('/m/merchant/login'), '/mobile.html#/m/merchant/login')
  assert.equal(pcMobileFallbackUrl('/merchant/login'), '')
})
