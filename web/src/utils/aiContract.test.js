import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  AI_ERROR_CODES,
  AI_FIELD_LIMITS,
  aiAsOfLabel,
  aiQuotaCanGenerate,
  aiQuotaExhausted,
  aiSourceLabel,
  createAIInFlightGuard,
  describeAIError,
  describeTemplateDraftError,
  extractAIErrorCode,
} from './aiContract.js'

const errWithCode = (code, message = 'provider raw text with 用量 额度') => ({
  response: { data: { message, data: { error_code: code } } },
})

test('all seven backend error codes map to stable merchant copy', () => {
  assert.equal(AI_ERROR_CODES.length, 16)
  for (const code of AI_ERROR_CODES) {
    const described = describeAIError(errWithCode(code))
    assert.equal(described.code, code)
    assert.ok(described.title && described.message && described.suggestion)
    assert.ok(!described.message.includes('provider raw'))
  }
})

test('unknown warns against immediate regeneration and is not retryable', () => {
  const described = describeAIError(errWithCode('ai_outcome_unknown'))
  assert.equal(described.unknown, true)
  assert.equal(described.retryable, false)
  assert.match(described.message, /周额度不会按失败请求扣减/)
  assert.match(described.message, /可能已经发起模型调用并产生实际成本/)
  assert.match(described.suggestion, /不要立即重复点击生成/)
})

test('rejected and unavailable are not misread as quota exhaustion', () => {
  assert.match(describeAIError(errWithCode('ai_rejected')).suggestion, /不代表周额度不足/)
  assert.match(describeAIError(errWithCode('ai_unavailable')).suggestion, /不是额度用完/)
  assert.match(describeAIError(errWithCode('invalid_request')).title, /输入/)
  assert.match(describeAIError(errWithCode('ai_empty_result')).message, /没有返回可用内容/)
  assert.match(describeAIError(errWithCode('ai_rate_limited')).suggestion, /不会自动重复发送/)
  assert.match(describeAIError(errWithCode('ai_cancelled')).message, /已取消/)
})

test('client cancel and client timeout classify without backend code', () => {
  assert.equal(extractAIErrorCode({ code: 'ERR_CANCELED' }), 'ai_cancelled')
  assert.equal(extractAIErrorCode({ code: 'ECONNABORTED' }), 'ai_outcome_unknown')
  assert.equal(describeAIError({ code: 'ECONNABORTED' }).retryable, false)
  const generic = describeAIError(new Error('boom 用量'))
  assert.equal(generic.code, '')
  assert.ok(!generic.message.includes('boom'))
})

test('quota tri-state: unknown never enables generation or reads exhausted', () => {
  for (const status of ['loading', 'error']) {
    assert.equal(aiQuotaCanGenerate(status, { remaining_percent: 100 }), false)
    assert.equal(aiQuotaExhausted(status, { remaining_percent: 0 }), false)
  }
  assert.equal(aiQuotaCanGenerate('loaded', { remaining_percent: 0 }), false)
  assert.equal(aiQuotaExhausted('loaded', { remaining_percent: 0 }), true)
  assert.equal(aiQuotaCanGenerate('loaded', { remaining_percent: 55 }), true)
  assert.equal(aiQuotaCanGenerate('loaded', {}), false)
})

test('shared in-flight guard blocks other entries and releases after error', async () => {
  const guard = createAIInFlightGuard()
  let calls = 0
  const run = async (key) => {
    if (!guard.tryAcquire(key)) return 'blocked'
    calls += 1
    try {
      await Promise.resolve()
      if (key === 'boom') throw new Error('fail')
      return 'done'
    } finally {
      guard.release(key)
    }
  }
  const first = run('marketing')
  assert.equal(await run('video'), 'blocked')
  assert.equal(await first, 'done')
  await assert.rejects(run('boom'))
  assert.equal(guard.isBusy(), false)
  assert.equal(await run('video'), 'done')
  assert.equal(calls, 3)
})

test('field limits match backend caps', () => {
  assert.deepEqual(AI_FIELD_LIMITS, {
    product_name: 120,
    topic: 120,
    goal: 500,
    selling_points: 450,
  })
})

test('source labels only from returned fields, never invented', () => {
  assert.equal(aiSourceLabel({ generated_by: 'ai', fallback: false, source: '模型解释' }), '模型生成')
  assert.equal(aiSourceLabel({ generated_by: 'template', fallback: true, source: '模板生成' }), '模板兜底')
  assert.equal(aiSourceLabel({ source: '规则统计' }), '规则生成')
  assert.equal(aiSourceLabel({}), '')
  assert.equal(aiSourceLabel(null), '')
  assert.equal(aiAsOfLabel({ as_of_date: '2026-12-14' }), '数据截至 2026-12-14')
  assert.equal(aiAsOfLabel({}), '')
})

test('ops AI entries use 60s timeout with no auto retry wrapper', () => {
  const modules = readFileSync(new URL('../api/modules.js', import.meta.url), 'utf8')
  for (const name of ['fetchOpsContentScript', 'fetchOpsAnomalyReview', 'generateOpsCampaignPlan']) {
    const line = modules.split('\n').find((row) => row.includes(`export const ${name}`))
    assert.ok(line, name)
    assert.match(line, /timeout: 60000/)
  }
})

test('template draft error: ECONNABORTED without request evidence is plain failure', () => {
  for (const error of [
    { isAxiosError: true, code: 'ECONNABORTED', config: {} },
    {
      isAxiosError: true,
      code: 'ECONNABORTED',
      request: { readyState: 4 },
      response: { status: 400, data: { message: 'explicit server answer' } },
      config: {},
    },
  ]) {
    const described = describeTemplateDraftError(error)
    assert.equal(described.unknown, false)
    assert.equal(described.cancelled, false)
    assert.equal(described.retryable, true)
    assert.match(described.message, /模板活动草稿生成失败/)
    assert.ok(!described.message.includes('可能已经创建'))
  }
})

test('template draft error: ordinary failure stays a plain retryable template failure', () => {
  for (const error of [new Error('boom'), { response: { status: 400, data: { message: 'bad request' } } }, null]) {
    const described = describeTemplateDraftError(error)
    assert.equal(described.unknown, false)
    assert.equal(described.retryable, true)
    assert.match(described.message, /模板活动草稿生成失败/)
    assert.ok(!described.message.includes('boom'))
  }
})

// Axios-shaped errors as re-rejected unchanged by the http interceptor:
// error.request is set once the request was sent, error.response only
// when the server explicitly answered.
const axiosSentNoResponse = (code) => ({
  isAxiosError: true,
  code,
  request: { readyState: 4 },
  response: undefined,
  config: { method: 'post', url: '/merchant/promotions/ai-draft' },
})

test('template draft error: sent request with no response (incl. ECONNABORTED timeout) is unknown creation', () => {
  for (const code of ['ERR_NETWORK', 'ECONNRESET', 'ECONNABORTED']) {
    const described = describeTemplateDraftError(axiosSentNoResponse(code))
    assert.equal(described.unknown, true, code)
    assert.equal(described.cancelled, false, code)
    assert.equal(described.retryable, false, code)
    assert.match(described.message, /草稿可能已经创建/)
    assert.match(described.message, /先到活动列表检查/)
    assert.match(described.message, /不要立即重复生成/)
    assert.ok(!described.message.includes('模型'))
    assert.ok(!described.message.includes('额度'))
  }
})

test('template draft error: user cancellation is separate, never unknown creation', () => {
  for (const error of [
    { ...axiosSentNoResponse('ERR_CANCELED'), name: 'CanceledError' },
    { name: 'AbortError', request: { readyState: 4 } },
  ]) {
    const described = describeTemplateDraftError(error)
    assert.equal(described.unknown, false)
    assert.equal(described.cancelled, true)
    assert.equal(described.retryable, true)
    assert.match(described.message, /已取消/)
    assert.ok(!described.message.includes('可能已经创建'))
  }
})

test('template draft error: explicit 4xx response is plain failure, not unknown', () => {
  for (const status of [400, 403, 422]) {
    const described = describeTemplateDraftError({
      isAxiosError: true,
      code: 'ERR_BAD_REQUEST',
      request: { readyState: 4 },
      response: { status, data: { message: 'explicit server answer' } },
      config: { method: 'post', url: '/merchant/promotions/ai-draft' },
    })
    assert.equal(described.unknown, false, String(status))
    assert.equal(described.cancelled, false, String(status))
    assert.equal(described.retryable, true, String(status))
    assert.match(described.message, /模板活动草稿生成失败/)
  }
})

// The handler maps its own service errors to 400, so a 5xx reaching
// the client comes from panic recovery or a gateway and may fire
// after the draft Create committed; it must not invite regeneration.
test('template draft error: 5xx response is unknown creation, not plain failure', () => {
  for (const status of [500, 502, 503, 504]) {
    const described = describeTemplateDraftError({
      isAxiosError: true,
      code: 'ERR_BAD_RESPONSE',
      request: { readyState: 4 },
      response: { status, data: { message: 'gateway or recovery error' } },
      config: { method: 'post', url: '/merchant/promotions/ai-draft' },
    })
    assert.equal(described.unknown, true, String(status))
    assert.equal(described.cancelled, false, String(status))
    assert.equal(described.retryable, false, String(status))
    assert.match(described.message, /草稿可能已经创建/)
    assert.match(described.message, /先到活动列表检查/)
    assert.match(described.message, /不要立即重复生成/)
    assert.ok(!described.message.includes('模型'))
    assert.ok(!described.message.includes('额度'))
    assert.ok(!described.message.includes('成本'))
  }
})

test('template draft error: network code without a sent request stays plain failure', () => {
  const described = describeTemplateDraftError({ isAxiosError: true, code: 'ERR_NETWORK', config: {} })
  assert.equal(described.unknown, false)
  assert.equal(described.retryable, true)
})

test('template draft double click sends once and lock releases after error', async () => {
  const guard = createAIInFlightGuard()
  let calls = 0
  const generateDraft = async (fail) => {
    if (!guard.tryAcquire('draft')) return 'blocked'
    calls += 1
    try {
      await Promise.resolve()
      if (fail) throw new Error('fail')
      return 'done'
    } finally {
      guard.release('draft')
    }
  }
  const first = generateDraft(false)
  assert.equal(await generateDraft(false), 'blocked')
  assert.equal(await first, 'done')
  await assert.rejects(generateDraft(true))
  assert.equal(guard.isBusy(), false)
  assert.equal(await generateDraft(false), 'done')
  assert.equal(calls, 3)
})
