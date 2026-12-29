import test from 'node:test'
import assert from 'node:assert/strict'
import {
  merchantFromSubscriptionPayload,
  mobileMerchantSubscriptionState,
  mobileSubscriptionActions
} from './mobileMerchantSubscription.js'

const now = Date.parse('2030-01-01T00:00:00.000Z')
const active = {
  merchant: {
    status: 'active',
    subscription_status: 'active',
    subscription_expire_at: '2030-02-01T00:00:00.000Z'
  },
  plans: [{ id: 1, name: '月付', price_cents: 19900, duration_days: 30 }],
  active: true,
  platform_payment: { platform_subscription_note: '合成配置' }
}

test('parses the actual subscription endpoint envelope, not a legacy end_date field', () => {
  assert.equal(merchantFromSubscriptionPayload(active), active.merchant)
  assert.equal(mobileMerchantSubscriptionState(active, now), 'active')
  assert.equal(mobileMerchantSubscriptionState({ merchant: { end_date: '2030-02-01T00:00:00Z' } }, now), 'unknown')
})

test('recognizes ordinary expiry from the actual primary or legacy expiry field', () => {
  assert.equal(mobileMerchantSubscriptionState({
    merchant: { status: 'active', subscription_status: 'active', subscription_expire_at: '2029-12-31T23:59:59.000Z' }
  }, now), 'expired')
  assert.equal(mobileMerchantSubscriptionState({
    merchant: { status: 'active', subscription_status: 'active', subscription_expired_at: '2029-12-31T23:59:59.000Z' }
  }, now), 'expired')
})

test('safety pause takes precedence over a future expiry and exposes only recovery actions', () => {
  const paused = {
    merchant: {
      status: 'active',
      subscription_status: 'paused',
      subscription_expire_at: '2030-02-01T00:00:00.000Z',
      subscription_pause_reason: '合成暂停原因'
    }
  }
  assert.equal(mobileMerchantSubscriptionState(paused, now), 'paused')
  assert.deepEqual(mobileSubscriptionActions('paused'), {
    canReadBusiness: false,
    canWriteBusiness: false,
    canUseGrowth: false,
    isBasicFree: false,
    canRenew: false,
    canRecheck: true,
    showSupportPath: true
  })
  assert.equal(mobileMerchantSubscriptionState({
    merchant: { status: 'suspended', subscription_status: 'active', subscription_expire_at: '2030-02-01T00:00:00Z' }
  }, now), 'paused')
})

test('unknown or malformed responses fail closed and offer a recheck, not business actions', () => {
  for (const payload of [null, {}, { merchant: null }, { merchant: { subscription_status: 'active' } }, { merchant: { subscription_status: 'inactive' } }]) {
    assert.equal(mobileMerchantSubscriptionState(payload, now), 'unknown')
  }
  assert.deepEqual(mobileSubscriptionActions('unknown'), {
    canReadBusiness: false,
    canWriteBusiness: false,
    canUseGrowth: false,
    isBasicFree: false,
    canRenew: false,
    canRecheck: true,
    showSupportPath: false
  })
})

test('active and expired states keep read access but only active state exposes business writes', () => {
  assert.deepEqual(mobileSubscriptionActions('active'), {
    canReadBusiness: true,
    canWriteBusiness: true,
    canUseGrowth: true,
    isBasicFree: false,
    canRenew: true,
    canRecheck: false,
    showSupportPath: false
  })
  assert.deepEqual(mobileSubscriptionActions('expired'), {
    canReadBusiness: true,
    canWriteBusiness: false,
    canUseGrowth: false,
    isBasicFree: false,
    canRenew: true,
    canRecheck: false,
    showSupportPath: false
  })
})


test('basic free mobile merchant can operate basic business and upgrade', () => {
  assert.equal(mobileMerchantSubscriptionState({ merchant: { status: 'active', subscription_status: 'free', subscription_plan: '基础免费版' } }, now), 'free')
  assert.deepEqual(mobileSubscriptionActions('free'), {
    canReadBusiness: true,
    canWriteBusiness: true,
    canUseGrowth: false,
    isBasicFree: true,
    canRenew: true,
    canRecheck: false,
    showSupportPath: false
  })
})

import { readFileSync } from 'node:fs'

test('subscription payment happens on its own page, not an inline card', () => {
  const page = readFileSync(new URL('../mobile/merchant/MerchantSubscription.vue', import.meta.url), 'utf8')
  assert.ok(page.includes("path: '/m/merchant/subscription/pay'"))
  assert.doesNotMatch(page, /payment-card|平台收款码付款/)
  const pay = readFileSync(new URL('../mobile/merchant/MerchantSubscriptionPay.vue', import.meta.url), 'utf8')
  for (const label of ['待支付金额', '扫码付款', '我已付款，提交平台核对', '等待平台确认']) {
    assert.ok(pay.includes(label), label)
  }
  const router = readFileSync(new URL('../router/mobile.js', import.meta.url), 'utf8')
  assert.ok(router.includes("path: 'subscription/pay'"))
})
