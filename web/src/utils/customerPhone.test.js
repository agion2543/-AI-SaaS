import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { isContactableCustomerPhone } from './customerPhone.js'

test('only full digit customer phones are dialable/copyable', () => {
  assert.equal(isContactableCustomerPhone('13800138000'), true)
  assert.equal(isContactableCustomerPhone('138****8000'), false)
  assert.equal(isContactableCustomerPhone(''), false)
  assert.equal(isContactableCustomerPhone(null), false)
  assert.equal(isContactableCustomerPhone('未留手机号'), false)
})

test('PC and mobile order detail gate call/copy on contactable phone', () => {
  const pc = readFileSync(new URL('../views/merchants/MerchantOrderDetailView.vue', import.meta.url), 'utf8')
  const mobile = readFileSync(new URL('../mobile/merchant/MerchantOrderDetail.vue', import.meta.url), 'utf8')
  assert.match(pc, /isContactableCustomerPhone\(order\.value\.customer_phone\)/)
  assert.doesNotMatch(pc, /v-if="order\.customer_phone"[^>]*@click="callCustomer"/)
  assert.match(mobile, /isContactableCustomerPhone\(order\.value\?\.customer_phone\)/)
})

test('coupon phone search is hidden for staff on PC and mobile', () => {
  const pc = readFileSync(new URL('../views/merchants/MerchantCouponsView.vue', import.meta.url), 'utf8')
  const mobile = readFileSync(new URL('../mobile/merchant/MerchantCoupons.vue', import.meta.url), 'utf8')
  assert.match(pc, /v-if="!pageActions\.isStaff"[\s\S]{0,120}v-model="filters\.phone"/)
  assert.match(mobile, /<van-search\s+v-if="!isStaff"/)
})
