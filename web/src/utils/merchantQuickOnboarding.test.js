import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildMerchantOnboardingWizard,
  buildMerchantQuickOnboardingView,
  merchantQuickOnboardingActionLabel,
  merchantQuickOnboardingActionPath,
  merchantHomeOnboardingGuide
} from './merchantQuickOnboarding.js'

const payload = {
  summary: {
    items: [
      { key: 'store_info', required: true, completed: true, pc_path: '/merchant/stores', mobile_path: '/m/merchant/stores', store_id: 7 },
      { key: 'products', required: true, completed: false, pc_path: '/merchant/stores', mobile_path: '/m/merchant/products', store_id: 7 },
      { key: 'tables', required: true, completed: true, pc_path: '/merchant/stores', mobile_path: '/m/merchant/quick-onboarding#tables' },
      { key: 'payment', required: true, completed: true, pc_path: '/merchant/payment-settings', mobile_path: '/m/merchant/quick-onboarding#payment' },
      { key: 'coupons', required: false, completed: false, pc_path: '/merchant/promotions', mobile_path: '/m/merchant/coupons' }
    ]
  }
}

test('quick onboarding adds device-local sound as optional and does not fake readiness', () => {
  const view = buildMerchantQuickOnboardingView(payload, { soundEnabled: false })
  assert.equal(view.requiredTotal, 4)
  assert.equal(view.requiredCompleted, 3)
  assert.equal(view.optionalTotal, 2)
  assert.equal(view.optionalCompleted, 0)
  assert.equal(view.readyToOpen, false)
  assert.equal(view.items.at(-1).status_text, '本机未开启')
})

test('optional sound and coupons do not block required readiness', () => {
  const readyPayload = structuredClone(payload)
  readyPayload.summary.items[1].completed = true
  const view = buildMerchantQuickOnboardingView(readyPayload, { soundEnabled: true })
  assert.equal(view.readyToOpen, true)
  assert.equal(view.optionalCompleted, 1)
  assert.equal(view.percent, 83)
})

test('action paths go directly to product configuration and readonly labels do not imply writing', () => {
  const product = payload.summary.items[1]
  assert.equal(merchantQuickOnboardingActionPath(product, 'pc'), '/merchant/stores/7/products')
  assert.equal(merchantQuickOnboardingActionPath(product, 'mobile'), '/m/merchant/products?storeId=7')
  assert.equal(merchantQuickOnboardingActionLabel({ key: 'payment', action_label: '去设置收款' }, { canWrite: false }), '查看收款配置')
  assert.equal(merchantQuickOnboardingActionLabel({ key: 'order_alert_sound', completed: false }, { canWrite: false }), '开启提示音')
})

test('onboarding wizard orders store products tables payment and points to first incomplete step', () => {
  const wizard = buildMerchantOnboardingWizard(buildMerchantQuickOnboardingView(payload))
  assert.deepEqual(wizard.steps.map((s) => s.key), ['store_info', 'products', 'tables', 'payment'])
  assert.deepEqual(wizard.steps.map((s) => s.state), ['done', 'current', 'done', 'done'])
  assert.equal(wizard.currentStep.key, 'products')
  assert.equal(wizard.activeIndex, 1)
})

test('home onboarding guide shows only when products or tables incomplete', () => {
  const guide = merchantHomeOnboardingGuide(payload)
  assert.deepEqual(guide.missing, ['products'])
  assert.equal(guide.path, '/m/merchant/quick-onboarding')
  const ready = structuredClone(payload)
  ready.summary.items[1].completed = true
  assert.equal(merchantHomeOnboardingGuide(ready), null)
  assert.equal(merchantHomeOnboardingGuide(null), null)
  assert.equal(merchantHomeOnboardingGuide({}), null)
  const both = structuredClone(payload)
  both.summary.items[2].completed = false
  assert.deepEqual(merchantHomeOnboardingGuide(both).missing, ['products', 'tables'])
})
