import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'

const customer = readFileSync(new URL('../components/CustomerExperienceShare.vue', import.meta.url), 'utf8')
const merchant = readFileSync(new URL('../mobile/merchant/MerchantExperienceShare.vue', import.meta.url), 'utf8')
const stats = readFileSync(new URL('./experienceStats.js', import.meta.url), 'utf8')

test('hub entries and coupon claim are present with decoupled copy', () => {
  for (const label of ['团购入口', '加微信', '会员入口', '门店 WiFi', '去点单']) assert.ok(customer.includes(label), label)
  assert.ok(customer.includes('entry_clicked'))
  assert.ok(customer.includes('到店福利，与分享体验无关'))
  assert.ok(!customer.includes('好评送') && !merchant.includes('好评送'))
})

test('coupon scope distinguishes shangqing ordering from external cashier', () => {
  assert.ok(customer.includes('使用商擎点单时可用手机号查券抵扣'))
  assert.ok(customer.includes('商家手动核对确认'))
  assert.ok(merchant.includes('外部收银系统的门店，这里只登记领取'))
  assert.ok(merchant.includes('不与外部系统自动核销'))
  assert.ok(stats.includes('领券登记') && stats.includes('手动核销确认'))
})

test('standalone stats hide coupon metrics and register toast names chosen plan', () => {
  assert.ok(merchant.includes('visibleExperienceMetrics(zhongcaokaOnly.value)'))
  assert.ok(merchant.includes('funnelStages(rows.value, funnelSource.value, zhongcaokaOnly.value)'))
  assert.ok(merchant.includes('v-if="!zhongcaokaOnly">；领券登记与核销确认分开计数'))
  const register = readFileSync(new URL('../mobile/merchant/MerchantRegister.vue', import.meta.url), 'utf8')
  assert.ok(register.includes('registerSuccessMessage(form.value.productLine)'))
  assert.ok(!register.includes("showSuccessToast('基础免费版已开通"))
})
