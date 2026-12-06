import { test } from 'node:test'
import assert from 'node:assert/strict'
import { bestPromotionDiscount, combinedDiscount } from './promotionDiscount.js'

test('满40减5活动在确认页计入优惠', () => {
  assert.equal(bestPromotionDiscount([{ type: 'amount', threshold: 4000, discount: 500 }], 4000), 500)
  assert.equal(combinedDiscount([{ type: 'amount', threshold: 4000, discount: 500 }], 4000, 0), 500)
})

test('未达门槛不优惠，折扣活动按后端整数口径', () => {
  assert.equal(bestPromotionDiscount([{ type: 'amount', threshold: 4000, discount: 500 }], 3999), 0)
  assert.equal(bestPromotionDiscount([{ type: 'discount', threshold: 0, discount_rate: 85 }], 4000), 600)
})

test('多活动取最优，优惠券按活动后剩余封顶', () => {
  const promotions = [
    { type: 'amount', threshold: 0, discount: 300 },
    { type: 'amount', threshold: 0, discount: 500 },
  ]
  assert.equal(combinedDiscount(promotions, 4000, 9999), 4000)
})
