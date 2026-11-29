// 线下退款记账（方案 A）纯逻辑：商家 PC 端与移动端共用，便于 node --test 覆盖。
// 入口可见条件与网关退款（can_refund）无关：只看已付款、商户收款码渠道、
// 订单状态与剩余可退金额。平台不退钱，商家线下退款后仅作登记。

export const MANUAL_REFUND_RECORD_STATUSES = ['received', 'accepted', 'completed', 'closed']
export const MANUAL_REFUND_REASON_MAX = 255

// 已付金额：与订单详情页 refundableAmount 的口径一致。
export const manualRefundPaidAmount = (order) =>
  Number(order?.paid_amount ?? order?.total_amount ?? order?.amount ?? 0)

// 剩余可退金额（分）：未确认收款时为 0。
export const manualRefundableAmount = (order) => {
  if (!order?.paid_at) return 0
  return Math.max(manualRefundPaidAmount(order) - Number(order?.refunded_amount || 0), 0)
}

// “线下已退款，登记”入口是否可点。
export const canShowManualRefundRecord = (order) => {
  if (!order || !order.paid_at) return false
  if (order.payment_channel !== 'merchant_qr') return false
  if (!MANUAL_REFUND_RECORD_STATUSES.includes(order.status)) return false
  return manualRefundableAmount(order) > 0
}

// 登记金额校验（分）：必须为正整数且不超过剩余可退金额。
export const manualRefundAmountError = (amountCents, refundableCents) => {
  const amount = Number(amountCents)
  if (!Number.isInteger(amount) || amount <= 0) return '登记金额必须大于 0'
  if (amount > Number(refundableCents || 0)) return '登记金额不能超过剩余可退金额'
  return ''
}
export const isManualRefundAmountValid = (amountCents, refundableCents) =>
  manualRefundAmountError(amountCents, refundableCents) === ''

// 原因校验：必填，≤255 字。
export const manualRefundReasonError = (reason) => {
  const value = String(reason ?? '').trim()
  if (!value) return '请填写退款原因'
  if (value.length > MANUAL_REFUND_REASON_MAX) return '退款原因不能超过 255 字'
  return ''
}
export const isManualRefundReasonValid = (reason) => manualRefundReasonError(reason) === ''

// 幂等键：manual-<订单号>-<时间戳>-<随机>，每次提交生成一个；
// 同一订单的登记请求用独立的 sessionStorage 命名空间保存，避免与网关
// 退款的幂等键互相冲突（两者请求体指纹不同）。
export const newManualRefundIdempotencyKey = (orderNo) => {
  const random = globalThis.crypto?.getRandomValues
    ? Array.from(globalThis.crypto.getRandomValues(new Uint8Array(6)), (byte) =>
        byte.toString(16).padStart(2, '0')).join('')
    : Math.random().toString(36).slice(2, 10)
  return `manual-${orderNo || 'unknown'}-${Date.now()}-${random}`
}

const manualRefundStorageKey = (orderID) => `cue:manual-refund-idempotency:${orderID}`

const getSessionStorage = () => {
  try {
    return globalThis.sessionStorage
  } catch {
    return null
  }
}

export const getOrCreateManualRefundIdempotency = (orderID, orderNo, payload, currentKey = '', currentFingerprint = '') => {
  const fingerprint = JSON.stringify(payload)
  const storage = getSessionStorage()
  const key = manualRefundStorageKey(orderID)
  let stored = null
  if (storage) {
    try {
      stored = JSON.parse(storage.getItem(key) || 'null')
    } catch {
      stored = null
    }
  }
  if (currentKey) {
    const knownFingerprint = currentFingerprint || (stored?.key === currentKey ? stored.fingerprint : '')
    if (knownFingerprint && knownFingerprint !== fingerprint) {
      return { key: currentKey, fingerprint: knownFingerprint, conflict: true }
    }
    if (storage) {
      try {
        storage.setItem(key, JSON.stringify({ key: currentKey, fingerprint }))
      } catch {
        // Keep the in-memory key when browser storage is unavailable.
      }
    }
    return { key: currentKey, fingerprint, conflict: false }
  }
  if (stored?.key) {
    if (stored.fingerprint !== fingerprint) {
      return { key: stored.key, fingerprint: stored.fingerprint || '', conflict: true }
    }
    return { key: stored.key, fingerprint, conflict: false }
  }
  const nextKey = newManualRefundIdempotencyKey(orderNo)
  if (storage) {
    try {
      storage.setItem(key, JSON.stringify({ key: nextKey, fingerprint }))
    } catch {
      // The request remains protected for this component lifetime.
    }
  }
  return { key: nextKey, fingerprint, conflict: false }
}

export const clearManualRefundIdempotency = (orderID) => {
  const storage = getSessionStorage()
  if (!storage) return
  try {
    storage.removeItem(manualRefundStorageKey(orderID))
  } catch {
    // Best-effort cleanup; backend idempotency remains authoritative.
  }
}

// 提交载荷：复用网关退款请求字段，amount 为整数分。
// amountCents 为主参数名；同时接受 amount（调用方 requestPayload 的字段名），
// 防止调用方展开 { full, amount, reason } 时金额被静默丢成 0。
export const buildManualRefundPayload = ({ amountCents, amount, full, reason, idempotencyKey }) => ({
  amount: Number(amountCents ?? amount ?? 0),
  full: Boolean(full),
  reason: String(reason ?? '').trim(),
  idempotency_key: idempotencyKey
})

// 提交成功提示：超阈值时后端返回 review_pending=true（顶层字段；退款记录
// 本身 status 也为 pending_review），此时只是已提交待超管复核，绝不能
// 提示“登记成功”。
export const manualRefundSubmitMessage = (data) =>
  data?.review_pending === true ||
  data?.refund?.status === 'pending_review' ||
  data?.status === 'pending_review'
    ? '已提交，等待超管复核'
    : '线下退款已登记成功'

// 退款记录是否为手动登记：后端在商家退款列表与待复核列表中返回 manual_record。
export const isManualRefundRecord = (row) => Boolean(row?.manual_record)
