import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  segmentCouponCanConfirm,
  segmentCouponDraftPayload,
  segmentCouponReviewText
} from './customerSegmentCoupon.js'

test('segment coupon draft payload and confirm gate', () => {
  const draft = {
    draft_id: 'draft-1', segment: 'light', store_id: 3, title: '老顾客回店券',
    threshold_cents: 3000, discount_cents: 500, valid_days: 14, recipient_count: 2
  }
  assert.deepEqual(segmentCouponDraftPayload(draft), {
    draft_id: 'draft-1', segment: 'light', store_id: 3, title: '老顾客回店券',
    threshold_cents: 3000, discount_cents: 500, valid_days: 14
  })
  assert.equal(segmentCouponCanConfirm(draft), true)
  assert.equal(segmentCouponCanConfirm({ ...draft, recipient_count: 0 }), false)
})

test('segment coupon review text uses system-recorded counts only', () => {
  assert.equal(
    segmentCouponReviewText({ issued_count: 10, redeemed_count: 3, order_count: 3, order_amount_cents: 13500 }),
    '发券 10 张 · 核销 3 张 · 用券订单 3 单 · 已确认金额 ¥135.00'
  )
})

test('segment coupon panel is wired into PC and mobile customer pages', () => {
  const pc = readFileSync(new URL('../views/merchants/MerchantCustomersView.vue', import.meta.url), 'utf8')
  const mobile = readFileSync(new URL('../mobile/merchant/MerchantCustomers.vue', import.meta.url), 'utf8')
  const panel = readFileSync(new URL('../components/CustomerSegmentCouponPanel.vue', import.meta.url), 'utf8')
  assert.ok(pc.includes('CustomerSegmentCouponPanel'))
  assert.ok(mobile.includes('CustomerSegmentCouponPanel'))
  assert.ok(panel.includes('不自动发消息'))
  assert.ok(panel.includes('系统记录'))
  assert.ok(!panel.includes('导出顾客'))
})
