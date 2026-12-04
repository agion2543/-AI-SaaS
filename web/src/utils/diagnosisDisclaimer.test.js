import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const disclaimer = await readFile(new URL('../components/design/DiagnosisDisclaimer.vue', import.meta.url), 'utf8')
const opsView = await readFile(new URL('../views/merchants/MerchantOpsDashboardView.vue', import.meta.url), 'utf8')
const aiView = await readFile(new URL('../views/merchants/MerchantAIView.vue', import.meta.url), 'utf8')
const mobileAi = await readFile(new URL('../mobile/merchant/MerchantAI.vue', import.meta.url), 'utf8')

const SHORT_LINE = '基于本店系统数据的经营参考，不承诺流量、销量或税务结果；本平台交易不等于门店全部营收。'
const PROMISE_WORDS = ['保证获客', '保证销量', '保证流量', '保证营收', '包获客', '稳赚', '必涨']

test('disclaimer card states data scope and no-result promise in one short line', () => {
  assert.ok(disclaimer.includes(SHORT_LINE))
  assert.ok(disclaimer.includes('本店系统数据'))
  assert.ok(disclaimer.includes('不承诺流量、销量或税务结果'))
  assert.ok(disclaimer.includes('本平台交易不等于门店全部营收'))
})

test('disclaimer detail is collapsible and covers unconnected data and tax scope', () => {
  assert.ok(disclaimer.includes('<details class="diagnosis-disclaimer">'))
  assert.ok(disclaimer.includes('<summary>'))
  assert.ok(disclaimer.includes('>详情</span>'))
  assert.ok(disclaimer.includes('未接入或未登记的数据不在内'))
  assert.ok(disclaimer.includes('不替代财务与税务核算'))
  assert.ok(disclaimer.includes('平台不作承诺'))
})

test('disclaimer and its three pages contain no guaranteed-result wording', () => {
  for (const source of [disclaimer, opsView, aiView, mobileAi]) {
    for (const word of PROMISE_WORDS) {
      assert.ok(!source.includes(word), `unexpected promise wording: ${word}`)
    }
  }
})

test('ops dashboard, PC AI page and mobile AI assistant all render the fixed card', () => {
  assert.ok(opsView.includes("import DiagnosisDisclaimer from '../../components/design/DiagnosisDisclaimer.vue'"))
  assert.ok(aiView.includes("import DiagnosisDisclaimer from '../../components/design/DiagnosisDisclaimer.vue'"))
  assert.ok(mobileAi.includes("import DiagnosisDisclaimer from '@/components/design/DiagnosisDisclaimer.vue'"))
  // In-flow placement ahead of the core content, never an overlay.
  assert.ok(opsView.indexOf('<DiagnosisDisclaimer />') < opsView.indexOf('<el-tabs'))
  assert.ok(aiView.indexOf('<DiagnosisDisclaimer />') < aiView.indexOf('class="quota-strip"'))
  assert.ok(mobileAi.indexOf('<DiagnosisDisclaimer') < mobileAi.indexOf('class="intro campaign"'))
  assert.doesNotMatch(disclaimer, /position:\s*(fixed|absolute)/)
})

test('disclaimer card cannot overflow a 390px viewport', () => {
  assert.ok(disclaimer.includes('box-sizing: border-box'))
  assert.ok(disclaimer.includes('max-width: 100%'))
  assert.ok(disclaimer.includes('min-width: 0'))
  assert.ok(disclaimer.includes('overflow-wrap: break-word'))
  assert.ok(disclaimer.includes('flex: 0 0 auto'))
})
