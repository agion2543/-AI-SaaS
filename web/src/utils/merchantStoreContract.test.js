import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { buildMerchantStorePayload, isValidMerchantStorePhone } from './merchantStoreContract.js'

test('builds create and update payloads with the backend store DTO field names', () => {
  const payload = buildMerchantStorePayload({
    name: ' 合成门店 ',
    address: ' 合成地址 ',
    contact_phone: ' 13800138000 ',
    is_open: false,
    business_hours: ' 周一至周日 09:00-21:00 ',
    phone: 'legacy-phone',
    is_active: true,
    description: '旧版不支持的简介',
    notice: '旧版不支持的公告',
    image: '旧版不支持的图片'
  })

  assert.deepEqual(payload, {
    name: '合成门店',
    address: '合成地址',
    contact_phone: '13800138000',
    is_open: false,
    business_hours: '周一至周日 09:00-21:00',
    order_mode: 'submit_later'
  })
  assert.equal('phone' in payload, false)
  assert.equal('is_active' in payload, false)
  assert.equal('description' in payload, false)
  assert.equal('notice' in payload, false)
  assert.equal('image' in payload, false)
})

test('builds a complete required payload when toggling a store open or closed', () => {
  const store = { name: '合成门店', address: '合成地址', contact_phone: '13800138000', is_open: true, business_hours: '09:00-21:00', order_mode: 'submit_later' }
  assert.deepEqual(buildMerchantStorePayload(store, { is_open: false }), {
    name: '合成门店',
    address: '合成地址',
    contact_phone: '13800138000',
    is_open: false,
    business_hours: '09:00-21:00',
    order_mode: 'submit_later'
  })
})

test('defaults new stores to open when the DTO optional field is omitted from the form', () => {
  assert.equal(buildMerchantStorePayload({ name: '合成门店', contact_phone: '13800138000' }).is_open, true)
})

test('defaults mobile-created stores to submit_later and preserves an existing order mode', () => {
  assert.equal(buildMerchantStorePayload({ name: '合成门店', contact_phone: '13800138000' }).order_mode, 'submit_later')
  assert.equal(buildMerchantStorePayload({ name: '合成门店', contact_phone: '13800138000', order_mode: 'pay_first' }).order_mode, 'pay_first')
  assert.equal(buildMerchantStorePayload({ name: '合成门店', contact_phone: '13800138000', order_mode: 'pay_first' }, { is_open: false }).order_mode, 'pay_first')
})

test('accepts only an 11-digit mainland mobile number for the required contact_phone', () => {
  for (const phone of ['13800138000', ' 13800138000 ']) {
    assert.equal(isValidMerchantStorePhone(phone), true)
  }
  for (const phone of ['', '1380013800', '23800138000', '1380013800a']) {
    assert.equal(isValidMerchantStorePhone(phone), false)
  }
})

test('PC store edit and toggle never fall back to pay_first for an empty order mode', () => {
  const source = readFileSync(new URL('../views/merchants/MerchantStoresView.vue', import.meta.url), 'utf8')
  assert.equal(source.includes("|| 'pay_first'"), false)
  assert.equal((source.match(/order_mode: row\.order_mode \|\| 'submit_later'/g) || []).length, 2)
})
