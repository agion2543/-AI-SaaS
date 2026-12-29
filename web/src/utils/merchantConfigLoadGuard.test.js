import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  createConfigLoadGuard,
  createQrUploadGuard,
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

const configuredPayment = {
  id: 7, merchant_id: 3, channel: 'alipay', mode: 'direct',
  account_name: '门店', account_no: 'a@b.c', alipay_qr_code: '/uploads/a.png',
  wechat_qr_code: '', app_id: '', status: 'enabled', audit_status: 'approved',
  audit_remark: '', contact_phone: '13800000000', remark: ''
}
// Backend default for a merchant with no saved config: identity/state fields
// present, account and QR fields empty.
const unconfiguredPayment = {
  id: 0, merchant_id: 3, channel: 'alipay', mode: 'direct',
  account_name: '', account_no: '', alipay_qr_code: '', wechat_qr_code: '',
  app_id: '', status: 'disabled', audit_status: 'pending',
  audit_remark: '', contact_phone: '', remark: ''
}

test('payment config payload must carry identity and state fields', () => {
  assert.deepEqual(parsePaymentConfigResponse({ config: configuredPayment }), configuredPayment)
  assert.deepEqual(parsePaymentConfigResponse({ config: unconfiguredPayment }), unconfiguredPayment)
  // Empty/malformed payloads are unknown, never "unconfigured".
  assert.equal(parsePaymentConfigResponse({ config: {} }), null)
  assert.equal(parsePaymentConfigResponse({ config: { id: 0 } }), null)
  assert.equal(parsePaymentConfigResponse({}), null)
  assert.equal(parsePaymentConfigResponse({ config: null }), null)
  assert.equal(parsePaymentConfigResponse({ config: [] }), null)
  assert.equal(parsePaymentConfigResponse(null), null)
  // Missing necessary state fields.
  for (const field of ['merchant_id', 'channel', 'mode', 'status', 'audit_status']) {
    const config = { ...unconfiguredPayment }
    delete config[field]
    assert.equal(parsePaymentConfigResponse({ config }), null, field)
  }
  // Wrong types / illegal state values.
  assert.equal(parsePaymentConfigResponse({ config: { ...unconfiguredPayment, merchant_id: '3' } }), null)
  assert.equal(parsePaymentConfigResponse({ config: { ...unconfiguredPayment, merchant_id: 0 } }), null)
  assert.equal(parsePaymentConfigResponse({ config: { ...unconfiguredPayment, status: 1 } }), null)
  assert.equal(parsePaymentConfigResponse({ config: { ...unconfiguredPayment, status: 'on' } }), null)
  assert.equal(parsePaymentConfigResponse({ config: { ...unconfiguredPayment, audit_status: '' } }), null)
  assert.equal(parsePaymentConfigResponse({ config: { ...unconfiguredPayment, channel: '' } }), null)
  assert.equal(parsePaymentConfigResponse({ config: { ...unconfiguredPayment, account_no: 123 } }), null)
  assert.equal(parsePaymentConfigResponse({ config: { ...unconfiguredPayment, alipay_qr_code: null } }), null)
})

test('qr upload guard allows only one upload across channels and releases on success or failure', async () => {
  const guard = createQrUploadGuard()
  let releaseUpload
  const first = (async () => {
    assert.equal(guard.begin('alipay'), true)
    try {
      await new Promise((resolve) => { releaseUpload = resolve })
    } finally {
      guard.end('alipay')
    }
  })()
  // While the first upload runs: second channel rejected, saving blocked,
  // and a stray end() for the other channel cannot clear the active upload.
  assert.equal(guard.busy, true)
  assert.equal(guard.begin('wechat'), false)
  assert.equal(guard.end('wechat'), false)
  assert.equal(guard.busy, true)
  assert.equal(guard.activeKey, 'alipay')
  releaseUpload()
  await first
  assert.equal(guard.busy, false)
  // Failure path releases too, then a new upload (and saving) can proceed.
  assert.equal(guard.begin('wechat'), true)
  try {
    throw new Error('upload failed')
  } catch {
    // expected
  } finally {
    guard.end('wechat')
  }
  assert.equal(guard.busy, false)
  assert.equal(guard.begin('alipay'), true)
  assert.equal(guard.end('alipay'), true)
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
  const onboarding = readFileSync(new URL('../mobile/merchant/MerchantQuickOnboarding.vue', import.meta.url), 'utf8')
  // Payment config lives in the shared panel (also the standalone page);
  // it loads independently on mount, so no Promise.all can discard it.
  assert.match(onboarding, /<PaymentConfigPanel @saved="refreshSummary" \/>/)
  assert.doesNotMatch(onboarding, /Promise\.all\(\[\s*fetchMerchantQuickOnboarding/)
  assert.match(onboarding, /Promise\.allSettled/)
  const page = onboarding + readFileSync(new URL('../components/PaymentConfigPanel.vue', import.meta.url), 'utf8')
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
  // Single-flight QR upload: both entries and the save button disable while
  // any upload runs, and uploadQr/savePayment re-check inside the functions.
  assert.match(page, /const uploadGuard = reactive\(createQrUploadGuard\(\)\)/)
  assert.equal((page.match(/:disabled="!paymentEditable \|\| uploadGuard\.busy"/g) || []).length, 3)
  assert.match(page, /if \(!uploadGuard\.begin\(key\)\)/)
  assert.match(page, /uploadGuard\.end\(key\)/)
  assert.match(page, /if \(uploadGuard\.busy\) \{\s*showToast\('收款码上传中，请稍候再保存'\)/)
  assert.doesNotMatch(page, /uploadingKey/)
  // Duplicate-submit protection and empty-input handling.
  assert.match(page, /if \(savingTables\.value\) return/)
  assert.match(page, /if \(savingPayment\.value\) return/)
  assert.match(page, /parseTableCountInput\(tableCountText\.value\)/)
  assert.doesNotMatch(page, /Number\(tableCountText\.value\)/)
  // After a successful save the page re-reads server state.
  assert.match(page, /showSuccessToast\('收款信息已提交，等待平台审核'\)\s*await loadPaymentConfig\(\)/)
  assert.match(page, /showSuccessToast\('桌台已保存，桌码已生成'\)\s*if \(selectedStoreId\.value === storeId\) await loadTableConfig\(\)/)
})
