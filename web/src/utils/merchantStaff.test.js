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
