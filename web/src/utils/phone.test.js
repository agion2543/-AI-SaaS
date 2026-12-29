import test from 'node:test'
import assert from 'node:assert/strict'
import { isValidMerchantPhone, sanitizeMerchantPhone } from './phone.js'

test('merchant phone input keeps at most 11 digits', () => {
  assert.equal(sanitizeMerchantPhone('138-0000-00001'), '13800000000')
  assert.equal(sanitizeMerchantPhone('abc13800000000xyz'), '13800000000')
  assert.equal(sanitizeMerchantPhone('138000000001234'), '13800000000')
  assert.equal(sanitizeMerchantPhone(null), '')
})

test('merchant phone validation accepts any 11-digit number starting with 1', () => {
  assert.equal(isValidMerchantPhone('13800000000'), true)
  // 非号段测试号（如店员测试账号）与后端 isValidMainlandPhone 口径一致，允许登录
  assert.equal(isValidMerchantPhone('12345678999'), true)
  assert.equal(isValidMerchantPhone('12800000000'), true)
  assert.equal(isValidMerchantPhone('23800000000'), false)
  assert.equal(isValidMerchantPhone('1380000000'), false)
  assert.equal(isValidMerchantPhone('138000000000'), false)
})
