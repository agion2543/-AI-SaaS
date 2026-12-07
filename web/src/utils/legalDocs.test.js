import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { LEGAL_DOCS_VERSION, legalDocByKey, legalDocs } from './legalDocs.js'

const read = (path) => readFile(new URL(path, import.meta.url), 'utf8')

test('legal docs: six v0.2 draft documents with placeholder entity and lawyer review note', () => {
  assert.deepEqual(legalDocs.map((d) => d.key), ['merchant-agreement', 'privacy', 'subscription-rules', 'customer-notice', 'ai-notice', 'data-processing'])
  for (const doc of legalDocs) {
    const text = doc.sections.map(([h, b]) => h + b).join('')
    assert.ok(text.includes('草案'), doc.key)
    assert.ok(text.includes('待填写'), doc.key)
    assert.ok(text.includes('律师审核'), doc.key)
    assert.doesNotMatch(text, /概不负责|一律不退|不承担任何责任/)
  }
  assert.ok(legalDocByKey('merchant-agreement').sections.flat().join('').includes('软件工具服务'))
  assert.ok(legalDocByKey('subscription-rules').sections.flat().join('').includes('未开通自动续费'))
  assert.ok(LEGAL_DOCS_VERSION.startsWith('v0.2-draft'))
  const all = legalDocs.map((d) => d.sections.flat().join('')).join('')
  // v0.2: no absolute exemption, platform keeps its own obligations
  assert.ok(all.includes('由服务提供方依法承担'))
  assert.ok(all.includes('不因本协议而免除'))
  // privacy split merchant/customer with data list, flow and retention
  const privacy = legalDocByKey('privacy').sections.flat().join('')
  assert.ok(privacy.includes('商家管理员信息清单') && privacy.includes('顾客信息清单'))
  assert.ok(privacy.includes('保存期限') && privacy.includes('第三方处理'))
  // payment fund flow: manual confirmation is not channel verification
  assert.ok(all.includes('不代表支付机构已验证到账'))
  assert.ok(all.includes('不代收、不托管'))
  // unlaunched features labelled as such, never as provided
  assert.ok(all.includes('商家自有商户号自动支付尚未开通'))
  assert.ok(all.includes('抖音等第三方平台数据尚未接入'))
  // AI platform obligations and no-training boundary
  assert.ok(all.includes('不将商家经营数据用于模型训练'))
  // data exit mechanism in the new agreement
  const dp = legalDocByKey('data-processing').sections.flat().join('')
  assert.ok(dp.includes('退出与删除') && dp.includes('顾客手机号等个人信息不提供批量导出'))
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
    assert.ok(page.includes('legal/data-processing'))
    assert.doesNotMatch(page, /注册即表示同意/)
  }
})

test('legal docs: legal pages are reachable without login', async () => {
  const router = await read('../router/index.js')
  assert.ok(router.includes("to.path.startsWith('/legal/')"))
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
