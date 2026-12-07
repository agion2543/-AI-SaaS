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
