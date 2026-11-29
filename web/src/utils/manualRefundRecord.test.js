import test from 'node:test'
import assert from 'node:assert/strict'
import {
  buildManualRefundPayload,
  canShowManualRefundRecord,
  isManualRefundAmountValid,
  isManualRefundRecord,
  manualRefundAmountError,
  manualRefundReasonError,
  manualRefundSubmitMessage,
  manualRefundableAmount,
  newManualRefundIdempotencyKey
} from './manualRefundRecord.js'

const paidMerchantQrOrder = (overrides = {}) => ({
  id: 1,
  order_no: 'ORD202611290001',
  paid_at: '2026-11-29T10:00:00Z',
  payment_channel: 'merchant_qr',
  status: 'received',
  total_amount: 10000,
  refunded_amount: 0,
  ...overrides
})

test('merchant_qr 已付款订单可点线下登记入口', () => {
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder()), true)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ status: 'completed' })), true)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ status: 'closed' })), true)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ status: 'accepted' })), true)
})

test('alipay 订单不可点线下登记入口', () => {
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ payment_channel: 'alipay' })), false)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ payment_channel: 'platform_qr' })), false)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ payment_channel: '' })), false)
})

test('未付款订单不可点线下登记入口', () => {
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ paid_at: null })), false)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ paid_at: '' })), false)
})

test('已全额退款与非售后状态不可点线下登记入口', () => {
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ refunded_amount: 10000 })), false)
  assert.equal(manualRefundableAmount(paidMerchantQrOrder({ refunded_amount: 10000 })), 0)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ status: 'submitted' })), false)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ status: 'pending' })), false)
  assert.equal(canShowManualRefundRecord(paidMerchantQrOrder({ status: 'payment_confirming' })), false)
})

test('剩余可退金额 = 已付金额 - 已退款，未付款为 0', () => {
  assert.equal(manualRefundableAmount(paidMerchantQrOrder({ refunded_amount: 2500 })), 7500)
  assert.equal(manualRefundableAmount(paidMerchantQrOrder({ paid_at: null })), 0)
})

test('登记金额超剩余可退被拦，零与负数也被拦', () => {
  assert.equal(manualRefundAmountError(7501, 7500), '登记金额不能超过剩余可退金额')
  assert.equal(isManualRefundAmountValid(7501, 7500), false)
  assert.equal(manualRefundAmountError(7500, 7500), '')
  assert.equal(isManualRefundAmountValid(7500, 7500), true)
  assert.equal(manualRefundAmountError(0, 7500), '登记金额必须大于 0')
  assert.equal(manualRefundAmountError(-100, 7500), '登记金额必须大于 0')
})

test('登记原因必填且不超过 255 字', () => {
  assert.equal(manualRefundReasonError(''), '请填写退款原因')
  assert.equal(manualRefundReasonError('   '), '请填写退款原因')
  assert.equal(manualRefundReasonError('x'.repeat(256)), '退款原因不能超过 255 字')
  assert.equal(manualRefundReasonError('顾客现金退款'), '')
})

test('提交载荷复用退款请求字段并含 idempotency_key', () => {
  const key = newManualRefundIdempotencyKey('ORD202611290001')
  assert.match(key, /^manual-ORD202611290001-\d+-[a-z0-9]+$/)
  const payload = buildManualRefundPayload({
    amountCents: 5000,
    full: false,
    reason: ' 顾客现金退款 ',
    idempotencyKey: key
  })
  assert.deepEqual(payload, {
    amount: 5000,
    full: false,
    reason: '顾客现金退款',
    idempotency_key: key
  })
  const fullPayload = buildManualRefundPayload({
    amountCents: 10000,
    full: true,
    reason: '全额现金退回',
    idempotencyKey: key
  })
  assert.equal(fullPayload.full, true)
  assert.equal(fullPayload.amount, 10000)
})

// 回归：调用方 requestPayload 的字段名是 amount（不是 amountCents）。
// 2026-11-29 浏览器验证发现两处调用方用 ...requestPayload 展开后 amount 被静默丢成 0，
// 后端一律 400「refund amount must be greater than zero」，PC 与移动端登记入口全不可用。
// 载荷构造器须同时接受 amount；调用方也已改为显式传 amountCents。
test('提交载荷接受调用方字段名 amount，不丢金额', () => {
  const key = newManualRefundIdempotencyKey('ORD202611290002')
  const requestPayload = { full: false, amount: 5000, reason: '顾客现金退款' }
  const payload = buildManualRefundPayload({ ...requestPayload, idempotencyKey: key })
  assert.equal(payload.amount, 5000)
  assert.equal(payload.full, false)
  assert.equal(payload.reason, '顾客现金退款')
})

test('提交成功提示按 status 区分：超阈值等复核，否则登记成功', () => {
  assert.equal(manualRefundSubmitMessage({ status: 'pending_review' }), '已提交，等待超管复核')
  // 后端实际落地的超阈值信号是顶层 review_pending（另见 refund.status）。
  assert.equal(manualRefundSubmitMessage({ review_pending: true, refund: { status: 'pending_review' } }), '已提交，等待超管复核')
  assert.equal(manualRefundSubmitMessage({ review_pending: true }), '已提交，等待超管复核')
  assert.equal(manualRefundSubmitMessage({ status: 'success' }), '线下退款已登记成功')
  assert.equal(manualRefundSubmitMessage({ refunded: true, refund: { status: 'success' } }), '线下退款已登记成功')
  assert.equal(manualRefundSubmitMessage({}), '线下退款已登记成功')
})

test('手动记录按 manual_record 字段识别', () => {
  assert.equal(isManualRefundRecord({ manual_record: true }), true)
  assert.equal(isManualRefundRecord({ manual_record: false }), false)
  assert.equal(isManualRefundRecord({}), false)
  assert.equal(isManualRefundRecord(null), false)
})
