import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { LEGAL_DOCS_VERSION, legalDocByKey, legalDocs } from './legalDocs.js'

const read = (path) => readFile(new URL(path, import.meta.url), 'utf8')

test('legal docs: five draft documents with placeholder entity and lawyer review note', () => {
  assert.deepEqual(legalDocs.map((d) => d.key), ['merchant-agreement', 'privacy', 'subscription-rules', 'customer-notice', 'ai-notice'])
  for (const doc of legalDocs) {
    const text = doc.sections.map(([h, b]) => h + b).join('')
    assert.ok(text.includes('草案'), doc.key)
    assert.ok(text.includes('待填写'), doc.key)
    assert.ok(text.includes('律师审核'), doc.key)
    assert.doesNotMatch(text, /概不负责|一律不退|不承担任何责任/)
  }
  assert.ok(legalDocByKey('merchant-agreement').sections.flat().join('').includes('软件工具服务'))
  assert.ok(legalDocByKey('subscription-rules').sections.flat().join('').includes('未开通自动续费'))
  assert.ok(LEGAL_DOCS_VERSION.startsWith('v0.1-draft'))
})

test('legal docs: registration requires manual consent checkbox on PC and mobile', async () => {
  const pc = await read('../views/merchants/MerchantRegisterView.vue')
  const mobile = await read('../mobile/merchant/MerchantRegister.vue')
  for (const page of [pc, mobile]) {
    assert.ok(page.includes('v-model="agreedTerms" type="checkbox"'))
    assert.ok(page.includes('const agreedTerms = ref(false)') || page.includes('agreedTerms = ref(false)'))
    assert.ok(page.includes(':disabled="!agreedTerms"'))
    assert.ok(page.includes('agreed_terms: agreedTerms.value'))
    assert.ok(page.includes('agreement_version: LEGAL_DOCS_VERSION'))
    assert.doesNotMatch(page, /注册即表示同意/)
  }
})

test('legal docs: customer notice entry and AI first notice are wired', async () => {
  const customerMobile = await read('../mobile/customer/CustomerStore.vue')
  const customerPc = await read('../views/customer/CustomerStoreView.vue')
  const aiPc = await read('../views/merchants/MerchantAIView.vue')
  const aiMobile = await read('../mobile/merchant/MerchantAI.vue')
  assert.ok(customerMobile.includes('/m/legal/customer-notice'))
  assert.ok(customerPc.includes('/legal/customer-notice'))
  assert.ok(aiPc.includes('<AiFirstNotice />'))
  assert.ok(aiMobile.includes('<AiFirstNotice />'))
})
