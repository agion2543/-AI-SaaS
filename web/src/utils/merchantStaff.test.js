import test from 'node:test'
import assert from 'node:assert/strict'
import { isMerchantStaff, merchantStaffMobileAllowed, merchantStaffPCAllowed } from './merchantStaff.js'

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
