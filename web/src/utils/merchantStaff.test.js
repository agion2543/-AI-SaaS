import test from 'node:test'
import assert from 'node:assert/strict'
import { isMerchantStaff, merchantStaffMobileAllowed, merchantStaffPCAllowed, merchantStaffSubscriptionSummary } from './merchantStaff.js'

test('merchant staff role and route allowlists are least privilege', () => {
  const storage = { getItem: () => JSON.stringify({ role: 'merchant_staff' }) }
  assert.equal(isMerchantStaff(storage), true)
  assert.equal(merchantStaffMobileAllowed('/m/merchant/orders/12'), true)
  assert.equal(merchantStaffMobileAllowed('/m/merchant/finance'), false)
  assert.equal(merchantStaffMobileAllowed('/m/merchant/customers'), false)
  assert.equal(merchantStaffMobileAllowed('/m/merchant/ai'), false)
  assert.equal(merchantStaffPCAllowed('/merchant/table-board'), true)
  assert.equal(merchantStaffPCAllowed('/merchant/payment-settings'), false)
  assert.equal(merchantStaffPCAllowed('/merchant/subscription'), false)
})

import { readFileSync } from 'node:fs'
test('mobile login stores user role and PC settings exposes staff management to owner only', () => {
  const login = readFileSync(new URL('../mobile/merchant/MerchantLogin.vue', import.meta.url), 'utf8')
  assert.match(login, /merchant_profile', JSON\.stringify\(res\.data\.user\)/)
  assert.doesNotMatch(login, /merchant_profile', JSON\.stringify\(res\.data\.merchant\)/)
  const layout = readFileSync(new URL('../layout/MerchantLayout.vue', import.meta.url), 'utf8')
  assert.match(layout, /v-if="!isStaff" class="settings-group">\s*<h3>店员账号<\/h3>/)
  assert.match(layout, /createMerchantStaff\(staffForm\.value\)/)
})

test('staff subscription summary is read-only plan status and expiry', () => {
  const now = Date.parse('2026-12-06T00:00:00+08:00')
  assert.deepEqual(
    merchantStaffSubscriptionSummary({ status: 'active', subscription_status: 'active', subscription_plan: 'month', subscription_expire_at: '2027-01-15T00:00:00+08:00' }, now),
    { planText: '月付增长版', statusText: '服务中', expiryText: '到期 2027-01-15', summaryText: '店员账号 · 月付增长版 · 服务中 · 到期 2027-01-15' }
  )
  assert.equal(
    merchantStaffSubscriptionSummary({ status: 'active', subscription_status: 'free', subscription_plan: '基础免费版' }, now).summaryText,
    '店员账号 · 基础免费版 · 无到期时间'
  )
  assert.equal(
    merchantStaffSubscriptionSummary({ status: 'active', subscription_status: 'active', subscription_plan: 'year', subscription_expire_at: '2026-12-01T00:00:00+08:00' }, now).summaryText,
    '店员账号 · 年付增长版 · 已到期 · 到期 2026-12-01'
  )
  const home = readFileSync(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
  const mine = readFileSync(new URL('../mobile/merchant/MerchantMine.vue', import.meta.url), 'utf8')
  assert.match(home, /staffSubscription\.value\.planText/)
  assert.match(home, /v-if="!isStaff" size="small" plain type="primary" @click="router\.push\('\/m\/merchant\/subscription'\)"/)
  assert.match(mine, /merchantStaffSubscriptionSummary\(merchant\.value\)\.summaryText/)
  assert.match(mine, /v-if="!isStaff" size="small" plain type="primary" @click="router\.push\('\/m\/merchant\/subscription'\)"/)
})
