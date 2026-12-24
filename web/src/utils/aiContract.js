// B0-2: shared frontend contract for merchant AI calls. The backend
// (B0-1) returns a stable error_code in data.error_code; the UI must
// branch on that code only, never on Chinese message substrings, and
// must never surface provider text, model names, tokens or cost.

export const AI_ERROR_CODES = [
  'invalid_request',
  'ai_unavailable',
  'ai_cancelled',
  'ai_rate_limited',
  'ai_rejected',
  'ai_empty_result',
  'ai_outcome_unknown',
  'ai_model_rate_unknown',
  'ai_prompt_too_long',
  'idempotency_uncertain',
  'idempotency_in_progress',
  'idempotency_conflict',
  'idempotency_failed',
  'idempotency_record_failed',
  'idempotency_reserve_failed',
  'idempotency_rejected',
]

// Field limits mirror the backend DTO/service rune limits. topic and
// selling_points are composed into product_name/goal on the video
// entry, so they keep the tighter front-end caps from the B0 plan.
export const AI_FIELD_LIMITS = {
  product_name: 120,
  topic: 120,
  goal: 500,
  selling_points: 450,
}

export function extractAIErrorCode(error) {
  const data = error?.response?.data
  const code = data?.data?.error_code || data?.error_code || ''
  if (AI_ERROR_CODES.includes(code)) return code
  // Client-side outcomes without a backend code: a user abort is a
  // cancellation; a client timeout means the server call may still be
  // in flight, so the outcome is unknown, not a plain failure.
  if (error?.code === 'ERR_CANCELED' || error?.name === 'CanceledError' || error?.name === 'AbortError') {
    return 'ai_cancelled'
  }
  if (error?.code === 'ECONNABORTED') return 'ai_outcome_unknown'
  return ''
}

const AI_ERROR_PRESENTATION = {
  invalid_request: {
    title: '输入需要检查',
    message: '本次输入不符合要求，请检查填写内容后重试。',
    suggestion: '请确认场景和填写内容完整、长度在限制内，再重新生成。',
    retryable: true,
  },
  ai_unavailable: {
    title: 'AI 暂时不可用',
    message: 'AI 服务当前未启用或暂时不可用，本次没有生成内容。',
    suggestion: '这不是额度用完；可稍后再试，或先用已有结果继续经营。',
    retryable: true,
  },
  ai_cancelled: {
    title: '请求已取消',
    message: '本次请求已取消，没有生成新内容。',
    suggestion: '如仍需要，可重新发起生成。',
    retryable: true,
  },
  ai_rate_limited: {
    title: 'AI 服务繁忙',
    message: '当前请求较多，AI 服务暂时限流。',
    suggestion: '请稍等片刻再手动重试，系统不会自动重复发送。',
    retryable: true,
  },
  ai_rejected: {
    title: '本次请求被拒绝',
    message: 'AI 服务拒绝了本次请求，没有生成内容。',
    suggestion: '这不代表周额度不足；可调整输入后稍后再试。',
    retryable: true,
  },
  ai_empty_result: {
    title: '未生成可用内容',
    message: 'AI 本次没有返回可用内容，结果未保存。',
    suggestion: '可调整输入后重新生成；失败请求不扣本周额度。',
    retryable: true,
  },
  ai_model_rate_unknown: {
    title: 'AI 暂时不可用',
    message: 'AI 服务配置暂时无法确认，本次没有生成内容。',
    suggestion: '可稍后再试。',
    retryable: true,
  },
  ai_prompt_too_long: {
    title: '输入过长',
    message: '本次输入超过长度限制，没有生成内容。',
    suggestion: '请缩短填写内容后重试。',
    retryable: true,
  },
  idempotency_uncertain: {
    title: '生成结果暂时无法确认',
    message: '上次生成结果暂时无法确认，系统不会重复发起以免重复计费。',
    suggestion: '请点击重试确认结果；确认前不要重复生成。',
    retryable: true,
  },
  idempotency_in_progress: {
    title: '生成处理中',
    message: '上次生成仍在处理中。',
    suggestion: '请稍后点击重试确认结果，不要重复生成。',
    retryable: true,
  },
  idempotency_conflict: {
    title: '生成记录异常',
    message: '本次请求与上次生成记录不一致，已暂停发起。',
    suggestion: '请先确认上次结果；如仍异常请联系平台。',
    retryable: true,
  },
  idempotency_failed: {
    title: '本次未生成',
    message: '上次请求未成功发送到 AI 服务，没有生成内容。',
    suggestion: '可重新发起生成。',
    retryable: true,
  },
  idempotency_record_failed: {
    title: '生成结果暂时无法确认',
    message: '生成结果记录异常，暂时无法确认。',
    suggestion: '请点击重试确认结果，不要重复生成。',
    retryable: true,
  },
  idempotency_reserve_failed: {
    title: '生成结果暂时无法确认',
    message: '本次生成暂时无法确认是否已受理。',
    suggestion: '请点击重试确认结果，不要重复生成。',
    retryable: true,
  },
  idempotency_rejected: {
    title: '本次请求被拒绝',
    message: '本次请求参数不被接受，没有生成内容。',
    suggestion: '可重新发起生成。',
    retryable: true,
  },
  ai_outcome_unknown: {
    title: '生成结果暂时无法确认',
    message: '本次生成结果暂时无法确认：周额度不会按失败请求扣减，但平台可能已经发起模型调用并产生实际成本。',
    suggestion: '请不要立即重复点击生成；先检查是否已有结果，或稍后再确认状态。',
    retryable: false,
  },
}

export function describeAIError(error, fallbackMessage = 'AI 生成失败，请稍后再试') {
  const code = extractAIErrorCode(error)
  const presentation = AI_ERROR_PRESENTATION[code]
  if (presentation) return { code, unknown: code === 'ai_outcome_unknown' || code.startsWith('idempotency_') && code !== 'idempotency_failed' && code !== 'idempotency_rejected', ...presentation }
  return {
    code: '',
    unknown: false,
    title: 'AI 暂时不可用',
    message: fallbackMessage,
    suggestion: '页面内容已保留，可稍后重试；如连续失败，请联系平台检查服务状态。',
    retryable: true,
  }
}

// POST /merchant/promotions/ai-draft is a rule-template draft, not a
// model call: the backend picks fixed title/threshold/discount values
// from lead counts and customer_tag, records no AI usage and checks no
// AI quota. It must therefore not be quota-gated or described with AI
// error copy. Its real risk is duplicate draft rows, so any outcome
// where the request may already have reached the server (a client
// timeout or network failure with request evidence and no response
// received) must warn against immediate regeneration instead
// of claiming plain failure. The shared http interceptor re-rejects
// the original Axios error, so code/request/response survive intact:
// Axios sets error.request when a request was made but no response
// was received, and error.response when the server explicitly
// answered. A 5xx answer is still unknown, not a definite failure:
// this handler maps its own service errors to 400, so a 500/502/503/
// 504 reaching the client comes from panic recovery or a gateway,
// either of which can fire after the draft Create has committed, and
// a Create error itself cannot strictly prove the row did not commit
// (e.g. connection lost after commit). Explicit 4xx stays a plain
// failure. A user cancellation is checked first and is its own class;
// it must not imply a draft exists.
export function describeTemplateDraftError(error) {
  if (error?.code === 'ERR_CANCELED' || error?.name === 'CanceledError' || error?.name === 'AbortError') {
    return {
      unknown: false,
      cancelled: true,
      retryable: true,
      message: '模板活动草稿生成已取消。如仍需要，可重新生成。',
    }
  }
  // ECONNABORTED alone is not evidence the request was sent: Axios
  // attaches error.request for a sent request with no response, so a
  // timeout only counts as unknown through sentWithoutResponse.
  const sentWithoutResponse = !error?.response && Boolean(error?.request)
  const serverErrorResponse = Number(error?.response?.status) >= 500
  if (sentWithoutResponse || serverErrorResponse) {
    return {
      unknown: true,
      cancelled: false,
      retryable: false,
      message: '生成结果暂时无法确认：草稿可能已经创建。请先到活动列表检查，不要立即重复生成，以免产生重复草稿。',
    }
  }
  return {
    unknown: false,
    cancelled: false,
    retryable: true,
    message: '模板活动草稿生成失败，请稍后再试。',
  }
}

// Quota tri-state: only a successfully loaded quota may enable
// generation. loading/error must never render as 0% or 100%.
export function aiQuotaCanGenerate(quotaStatus, quota) {
  if (quotaStatus !== 'loaded') return false
  const remaining = Number(quota?.remaining_percent)
  return Number.isFinite(remaining) && remaining > 0
}

export function aiQuotaExhausted(quotaStatus, quota) {
  if (quotaStatus !== 'loaded') return false
  const remaining = Number(quota?.remaining_percent)
  return Number.isFinite(remaining) && remaining <= 0
}

// One in-flight guard shared by every generation entry on a page:
// different buttons cannot bypass each other, and release is explicit
// so a thrown error cannot leave the page locked forever.
export function createAIInFlightGuard() {
  let busyKey = ''
  return {
    tryAcquire(key = 'ai') {
      if (busyKey) return false
      busyKey = key
      return true
    },
    release(key) {
      if (!key || busyKey === key) busyKey = ''
    },
    isBusy() {
      return Boolean(busyKey)
    },
    busyKey() {
      return busyKey
    },
  }
}

// Source label from fields the backend actually returns. When an
// endpoint returns none of generated_by/fallback/source, return ''
// so the UI shows no label instead of inventing one.
export function aiSourceLabel(payload) {
  if (!payload || typeof payload !== 'object') return ''
  const generatedBy = String(payload.generated_by || '').trim()
  const source = String(payload.source || '').trim()
  const hasFallback = typeof payload.fallback === 'boolean'
  if (!generatedBy && !source && !hasFallback) return ''
  if (payload.fallback === true || generatedBy === 'template' || source === '模板生成') {
    return '模板兜底'
  }
  if (generatedBy === 'ai' || source === '模型解释' || source === '模型估算') {
    return '模型生成'
  }
  if (source === '规则统计' || generatedBy === 'rule' || generatedBy === 'system') {
    return '规则生成'
  }
  return source
}

export function aiAsOfLabel(payload) {
  const date = String(payload?.as_of_date || '').trim()
  return /^\d{4}-\d{2}-\d{2}$/.test(date) ? `数据截至 ${date}` : ''
}
