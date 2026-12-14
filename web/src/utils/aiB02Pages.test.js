import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')
const aiView = read('../views/merchants/MerchantAIView.vue')
const opsView = read('../views/merchants/MerchantOpsDashboardView.vue')
const mobileAi = read('../mobile/merchant/MerchantAI.vue')
const share = read('../views/merchants/share/useMerchantShare.js')

test('merchant AI quota is tri-state and never defaults to remaining 100', () => {
  assert.ok(!aiView.includes('remaining_percent ?? 100'))
  assert.match(aiView, /quotaState = ref\('loading'\)/)
  assert.match(aiView, /quotaState\.value = 'error'/)
  assert.match(aiView, /额度暂不可确认/)
  assert.match(aiView, /重试额度查询/)
  assert.match(aiView, /aiQuotaCanGenerate\(quotaState\.value/)
})

test('merchant AI error handling branches on error_code, not message substrings', () => {
  assert.match(aiView, /describeAIError\(error\)/)
  assert.ok(!aiView.includes("message.includes('用量')"))
  assert.match(aiView, /aiError\.retryable/)
})

test('all generation entries share an in-flight guard', () => {
  for (const source of [aiView, opsView, mobileAi, share]) {
    assert.match(source, /createAIInFlightGuard\(\)/)
    assert.match(source, /tryAcquire\(/)
    assert.match(source, /aiBusy/)
  }
})

test('input maxlengths match backend limits', () => {
  assert.match(aiView, /copyForm\.product_name" maxlength="120"/)
  assert.match(aiView, /copyForm\.goal" type="textarea" :rows="3" maxlength="500"/)
  assert.match(aiView, /videoForm\.topic" maxlength="120"/)
  assert.match(aiView, /videoForm\.selling_points" type="textarea" :rows="3" maxlength="450"/)
})

test('result stays bound to generation scenario and draft defaults are labelled', () => {
  assert.match(aiView, /aiResultMeta\.scenario = requestScenario/)
  assert.match(aiView, /aiResultMeta\.generatedAt/)
  assert.match(aiView, /buildStructuredOutput\(aiResult\.value\.content \|\| '', aiResultMeta\.scenario/)
  assert.match(aiView, /默认模板值，不是 AI 根据本店数据生成/)
  assert.match(aiView, /draft_params_source: 'default_template'/)
})

test('ops source labels come from returned fields on PC and mobile', () => {
  for (const source of [opsView, mobileAi]) {
    assert.match(source, /aiSourceLabel\(/)
    assert.match(source, /aiAsOfLabel\(/)
    assert.match(source, /describeAIError\(err/)
  }
  assert.match(opsView, /aiSourceLabel\(script\.value\)/)
})

test('template promotion draft is labelled rule-template and not AI-quota gated', () => {
  // Backend GeneratePromotionDraft is a fixed rule template: no model
  // call, no usage record, no quota check. Gating it on canUseAI would
  // block a free template when quota is loading/error/exhausted.
  assert.match(aiView, /生成模板活动草稿/)
  assert.match(aiView, /未消耗 AI 额度/)
  const button = aiView.split('\n').find((row) => row.includes('generateDraft()'))
  assert.ok(button)
  assert.match(button, /:disabled="aiBusy"/)
  assert.ok(!button.includes('canUseAI'))
  const draftFn = aiView.slice(aiView.indexOf('async function generateDraft()'), aiView.indexOf('async function createPromotionFromAI()'))
  assert.match(draftFn, /beginAIGeneration\('draft'\)/)
  assert.match(draftFn, /describeTemplateDraftError\(error\)/)
  assert.match(draftFn, /finally \{[^}]*endAIGeneration\('draft'\)/s)
  assert.ok(!draftFn.includes('canUseAI'))
  assert.ok(!draftFn.includes('handleAIError'))
  assert.ok(!draftFn.includes('fetchMerchantAIQuota'))
})
