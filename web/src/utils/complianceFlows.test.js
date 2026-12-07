import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')

test('legal reconsent gate checks backend status and requires manual checkbox', () => {
  const gate = read('../components/LegalReconsentGate.vue')
  assert.ok(gate.includes('fetchMerchantLegalConsent'))
  assert.ok(gate.includes('needs_reconsent'))
  assert.ok(gate.includes('type="checkbox"'))
  assert.ok(gate.includes(':disabled="!agreed || submitting"'))
  assert.ok(read('../layout/MerchantLayout.vue').includes('LegalReconsentGate'))
  assert.ok(read('../mobile/merchant/MerchantLayout.vue').includes('LegalReconsentGate'))
})

test('data exit panel requires exact confirm text and lists requests', () => {
  const panel = read('../components/DataExitRequestPanel.vue')
  assert.ok(panel.includes('申请注销'))
  assert.ok(panel.includes('申请导出'))
  assert.ok(panel.includes('申请删除'))
  assert.ok(panel.includes('form.confirm_text !== confirmText'))
  assert.ok(panel.includes('不会立即删除数据'))
  assert.ok(read('../views/merchants/MerchantProfileView.vue').includes('DataExitRequestPanel'))
  assert.ok(read('../mobile/merchant/MerchantSettings.vue').includes('DataExitRequestPanel'))
})

test('contract invoice panel requires checkbox and lists records', () => {
  const panel = read('../components/ContractInvoicePanel.vue')
  assert.ok(panel.includes('confirmSubscriptionContract'))
  assert.ok(panel.includes('createMerchantInvoiceRequest'))
  assert.ok(panel.includes('type="checkbox"'))
  assert.ok(panel.includes('主体信息待营业执照落地后填写'))
  assert.ok(read('../views/merchants/MerchantSubscriptionView.vue').includes('ContractInvoicePanel'))
})

test('subscription refund panel reuses order number and states no automatic refund', () => {
  const panel = read('../components/ContractInvoicePanel.vue')
  assert.ok(panel.includes('createMerchantSubscriptionRefundRequest'))
  assert.ok(panel.includes('fetchMerchantSubscriptionRefundRequests'))
  assert.ok(panel.includes('提交不自动退款'))
  assert.ok(panel.includes('原支付路径或双方确认的方式退还'))
  assert.ok(panel.includes('已消耗服务周期费用一般不予退款'))
  for (const scenario of ['voluntary_stop', 'system_failure', 'violation_termination_dispute', 'other']) {
    assert.ok(panel.includes(scenario), scenario)
  }
  assert.ok(read('../api/modules.js').includes('/merchant/subscription-refund-requests'))
})

test('customer privacy panel is customer-service flow not self-service deletion', () => {
  const panel = read('../components/CustomerPrivacyPanel.vue')
  assert.ok(panel.includes('createCustomerPrivacyRequest'))
  assert.ok(panel.includes('不是自助删除'))
  assert.ok(panel.includes('核验身份'))
  assert.ok(read('../mobile/customer/CustomerStore.vue').includes('CustomerPrivacyPanel'))
})

test('authorization panel and admin data-exit execution require confirm text', () => {
  const panel = read('../components/AuthorizationPanel.vue')
  assert.ok(panel.includes('撤销授权'))
  assert.ok(panel.includes('未接入'))
  assert.ok(read('../components/DataExitRequestPanel.vue').includes('AuthorizationPanel'))
  const tickets = read('../views/platform/SupportTicketsView.vue')
  assert.ok(tickets.includes('预览删除影响'))
  assert.ok(tickets.includes('确认执行删除'))
  assert.ok(tickets.includes('默认不自动删除'))
})
