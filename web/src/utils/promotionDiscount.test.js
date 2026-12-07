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

import { promotionBreakdown, promotionRuleText } from './promotionDiscount.js'
test('优惠来源拆分满减与优惠券并提示还差多少', () => {
  const promo={title:'演示：满 50 减 5',type:'amount',threshold:5000,discount:500}
  assert.deepEqual(promotionBreakdown([promo],6200,300),{promotion:promo,promotionDiscount:500,couponDiscount:300,totalDiscount:800,nextPromotion:null,nextGap:0})
  assert.equal(promotionBreakdown([promo],4200).nextGap,800)
  assert.equal(promotionRuleText(promo),'满¥50减¥5')
})
