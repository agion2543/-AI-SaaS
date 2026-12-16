import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import {
  centsToYuan,
  isRejectReasonValid,
  isThresholdCentsValid,
  refundRecordStatusLabel,
  refundRecordStatusType,
  refundErrorClearsIdempotency,
  refundSubmitMessage,
  refundSubmitOutcome,
  rejectReasonError,
  thresholdYuanError,
  yuanToCents
} from './refundReview.js'

test('拒绝原因空值或仅空白不提交，255 字内可提交', () => {
  assert.equal(isRejectReasonValid(''), false)
  assert.equal(isRejectReasonValid('   '), false)
  assert.equal(isRejectReasonValid(null), false)
  assert.equal(rejectReasonError(''), '请填写拒绝原因')
  assert.equal(isRejectReasonValid('金额与订单不符'), true)
  assert.equal(isRejectReasonValid('拒'.repeat(255)), true)
  assert.equal(isRejectReasonValid('拒'.repeat(256)), false)
  assert.equal(rejectReasonError('拒'.repeat(256)), '拒绝原因不能超过 255 字')
})

test('阈值元→分换算为整数分，浮点输入不丢分', () => {
  assert.equal(yuanToCents(1000), 100000)
  assert.equal(yuanToCents(0), 0)
  assert.equal(yuanToCents('1000.00'), 100000)
  assert.equal(yuanToCents(0.29), 29)
  assert.equal(yuanToCents(123.45), 12345)
  assert.equal(Number.isInteger(yuanToCents(99.99)), true)
  assert.equal(centsToYuan(100000), '1000.00')
  assert.equal(centsToYuan(0), '0.00')
})

test('阈值元输入校验：允许 0，超过 1000000 元拒绝', () => {
  assert.equal(thresholdYuanError(0), '')
  assert.equal(thresholdYuanError(1000), '')
  assert.equal(thresholdYuanError(1000000), '')
  assert.notEqual(thresholdYuanError(1000000.01), '')
  assert.notEqual(thresholdYuanError(-1), '')
  assert.equal(isThresholdCentsValid(0), true)
  assert.equal(isThresholdCentsValid(100000), true)
  assert.equal(isThresholdCentsValid(100000000), true)
  assert.equal(isThresholdCentsValid(100000001), false)
  assert.equal(isThresholdCentsValid(-1), false)
})

test('M-D-02-A 待复核不提示退款成功且不清幂等键', () => {
  for (const data of [{ review_pending: true }, { review_pending: true, refunded: false }, { refund: { status: 'pending_review' }, refunded: false }]) {
    const outcome = refundSubmitOutcome(data)
    assert.equal(outcome.kind, 'pending_review')
    assert.equal(outcome.message, '退款申请已提交，等待平台审核，审核通过后才能执行退款')
    assert.equal(outcome.clearIdempotency, false)
    assert.ok(!outcome.message.includes('成功'))
  }
})

test('M-D-02-A 只有 refunded=true 才提示成功；HTTP200 未知响应不默认成功', () => {
  assert.deepEqual(refundSubmitOutcome({ refunded: true }), { kind: 'success', message: '支付宝退款已确认成功', clearIdempotency: true })
  for (const data of [{ refunded: false }, {}, null, undefined, { refunded: 'true' }]) {
    const outcome = refundSubmitOutcome(data)
    assert.equal(outcome.kind, 'unknown')
    assert.ok(!outcome.message.includes('成功'))
    assert.equal(outcome.clearIdempotency, false)
  }
  assert.equal(refundSubmitMessage({ refunded: false }), '退款结果待核实，请勿重复提交，先核对退款记录')
})

test('M-D-02-A 复核拒绝不提示成功且清键允许重新申请', () => {
  const outcome = refundSubmitOutcome({ refund: { status: 'review_rejected' }, refunded: false })
  assert.equal(outcome.kind, 'review_rejected')
  assert.ok(!outcome.message.includes('成功'))
  assert.equal(outcome.clearIdempotency, true)
  // 后端同键重试报错文案：复核拒绝/渠道明确拒绝清键，待复核/超时保留
  assert.equal(refundErrorClearsIdempotency('refund request R1 was rejected during review; use a new idempotency key to retry'), true)
  assert.equal(refundErrorClearsIdempotency('refund request R1 was definitively rejected; use a new idempotency key to retry'), true)
  assert.equal(refundErrorClearsIdempotency('refund request R1 is pending super-admin review'), false)
  assert.equal(refundErrorClearsIdempotency('timeout of 10000ms exceeded'), false)
  assert.equal(refundErrorClearsIdempotency(''), false)
})

test('M-D-02-A 商家三处调用点均按 outcome 判定，不再无条件报成功', () => {
  const files = [
    '../views/merchants/MerchantOrderDetailView.vue',
    '../mobile/merchant/MerchantOrderDetail.vue',
    '../mobile/merchant/MerchantOrders.vue'
  ]
  for (const file of files) {
    const src = readFileSync(new URL(file, import.meta.url), 'utf8')
    assert.ok(src.includes('refundSubmitOutcome(res?.data)'), file)
    assert.ok(src.includes('outcome.clearIdempotency'), file)
    assert.ok(src.includes('refundErrorClearsIdempotency(message)'), file)
    assert.ok(!src.includes("showSuccessToast('退款渠道已确认处理')"), file)
    assert.ok(!src.includes("ElMessage.success('支付宝退款已确认成功')"), file)
  }
})

test('退款记录状态含 pending_review / review_rejected 中文映射', () => {
  assert.equal(refundRecordStatusLabel('pending_review'), '待超管复核')
  assert.equal(refundRecordStatusLabel('review_rejected'), '复核已拒绝')
  assert.equal(refundRecordStatusLabel('success'), '渠道已确认')
  assert.equal(refundRecordStatusType('pending_review'), 'warning')
  assert.equal(refundRecordStatusType('review_rejected'), 'danger')
})
