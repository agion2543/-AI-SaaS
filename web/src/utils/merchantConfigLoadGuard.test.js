import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  createConfigLoadGuard,
  parsePaymentConfigResponse,
  parseTableCountInput,
  parseTableCountResponse
} from './merchantConfigLoadGuard.js'

test('config cannot be saved before a successful read', () => {
  const guard = createConfigLoadGuard()
  assert.equal(guard.state, 'loading')
  assert.equal(guard.canSave(), false)
  const token = guard.begin()
  assert.equal(guard.canSave(), false)
  assert.equal(guard.fail(token), true)
  assert.equal(guard.state, 'error')
  assert.equal(guard.canSave(), false)
})

test('successful read allows saving; refresh failure blocks again but keeps stale marker', () => {
  const guard = createConfigLoadGuard()
  const at = new Date('2026-12-14T10:00:00')
  assert.equal(guard.succeed(guard.begin(), null, at), true)
  assert.equal(guard.canSave(), true)
  assert.equal(guard.fail(guard.begin()), true)
  assert.equal(guard.canSave(), false)
  assert.equal(guard.lastLoadedAt, at)
  // Retry success restores saving.
  assert.equal(guard.succeed(guard.begin()), true)
  assert.equal(guard.canSave(), true)
})

test('table guard is keyed by store and stale responses cannot overwrite', async () => {
  const guard = createConfigLoadGuard()
  let resolveOld
  const oldRequest = new Promise((resolve) => { resolveOld = resolve })
  const oldToken = guard.begin() // store 1
  const newToken = guard.begin() // switched to store 2
  assert.equal(guard.succeed(newToken, 2), true)
  assert.equal(guard.canSave(2), true)
  assert.equal(guard.canSave(1), false)
  resolveOld()
  await oldRequest
  // Late store-1 response/failure must not disturb store 2 state.
  assert.equal(guard.succeed(oldToken, 1), false)
  assert.equal(guard.fail(oldToken), false)
  assert.equal(guard.state, 'loaded')
  assert.equal(guard.loadedKey, 2)
  assert.equal(guard.canSave(2), true)
})

test('payment config payload must be an object; missing config is unknown, not unconfigured', () => {
  assert.deepEqual(parsePaymentConfigResponse({ config: { id: 0 } }), { id: 0 })
  assert.equal(parsePaymentConfigResponse({}), null)
  assert.equal(parsePaymentConfigResponse({ config: null }), null)
  assert.equal(parsePaymentConfigResponse({ config: [] }), null)
  assert.equal(parsePaymentConfigResponse(null), null)
})

test('table count payload requires explicit integer; real zero stays valid', () => {
  assert.equal(parseTableCountResponse({ table_count: 12 }), 12)
  assert.equal(parseTableCountResponse({ table_count: 0 }), 0)
  assert.equal(parseTableCountResponse({}), null)
  assert.equal(parseTableCountResponse({ table_count: '12' }), null)
  assert.equal(parseTableCountResponse({ table_count: 1.5 }), null)
  assert.equal(parseTableCountResponse(null), null)
})

test('empty table input is never converted to zero', () => {
  assert.equal(parseTableCountInput(''), null)
  assert.equal(parseTableCountInput('   '), null)
  assert.equal(parseTableCountInput('0'), 0)
  assert.equal(parseTableCountInput('12'), 12)
  assert.equal(parseTableCountInput('301'), null)
  assert.equal(parseTableCountInput('-1'), null)
  assert.equal(parseTableCountInput('1.5'), null)
})

test('quick onboarding page wires guards into load, edit, upload and save paths', () => {
  const page = readFileSync(new URL('../mobile/merchant/MerchantQuickOnboarding.vue', import.meta.url), 'utf8')
  // Independent payment load: no Promise.all discarding a successful read.
  assert.doesNotMatch(page, /Promise\.all\(\[\s*fetchMerchantQuickOnboarding/)
  assert.match(page, /const paymentPromise = loadPaymentConfig\(\)/)
  assert.match(page, /Promise\.allSettled/)
  // Unknown state is shown as unknown with its own retry, not as unconfigured.
  assert.match(page, /收款配置无法读取，当前状态未知/)
  assert.match(page, /桌台配置读取失败，当前桌数未知/)
  assert.match(page, /@click="loadPaymentConfig">重试/)
  assert.match(page, /@click="loadTableConfig">重试/)
  // Edit/upload/save all gated on a successful read, including inside the
  // save functions themselves (not only via disabled buttons).
  assert.match(page, /paymentEditable = computed\(\(\) => canWrite\.value && paymentGuard\.canSave\(\)/)
  assert.match(page, /tableEditable = computed\(/)
  assert.match(page, /if \(!paymentGuard\.canSave\(\)\) \{\s*showToast\('收款配置尚未成功读取，不能保存'\)/)
  assert.match(page, /if \(!storeId \|\| !tableGuard\.canSave\(storeId\)\)/)
  assert.match(page, /if \(!paymentGuard\.canSave\(\)\) \{\s*showToast\('收款配置尚未成功读取，不能上传收款码'\)/)
  // Duplicate-submit protection and empty-input handling.
  assert.match(page, /if \(savingTables\.value\) return/)
  assert.match(page, /if \(savingPayment\.value\) return/)
  assert.match(page, /parseTableCountInput\(tableCountText\.value\)/)
  assert.doesNotMatch(page, /Number\(tableCountText\.value\)/)
  // After a successful save the page re-reads server state.
  assert.match(page, /showSuccessToast\('收款信息已提交，等待平台审核'\)\s*await loadPaymentConfig\(\)/)
  assert.match(page, /showSuccessToast\('桌台已保存，桌码已生成'\)\s*if \(selectedStoreId\.value === storeId\) await loadTableConfig\(\)/)
})
