// Mirrors backend bestPromotionForStore + coupon stacking order:
// promotion first (best single), coupon capped by remaining payable.
function promotionDiscountFor(promotion,total){
 const threshold=Number(promotion?.threshold||promotion?.threshold_amount||0)
 if(total<threshold)return 0
 let discount=Number(promotion?.discount||promotion?.discount_amount||0)
 const rate=Number(promotion?.discount_rate||0)
 if(promotion?.type==='discount'&&rate>0&&rate<100)discount=total-Math.floor(total*rate/100)
 return Math.min(Math.max(0,discount),total)
}
export function promotionBreakdown(promotions,amount,couponValue=0){
 const total=Math.max(0,Number(amount||0)); let best=null,bestDiscount=0,next=null,nextGap=Infinity
 for(const promotion of promotions||[]){
  const threshold=Number(promotion?.threshold||promotion?.threshold_amount||0)
  const discount=promotionDiscountFor(promotion,total)
  if(discount>bestDiscount){best=promotion;bestDiscount=discount}
  const gap=threshold-total
  if(gap>0&&gap<nextGap){next=promotion;nextGap=gap}
 }
 const couponDiscount=Math.min(Math.max(0,Number(couponValue||0)),total-bestDiscount)
 return {promotion:best,promotionDiscount:bestDiscount,couponDiscount,totalDiscount:bestDiscount+couponDiscount,nextPromotion:best?null:next,nextGap:best?0:(Number.isFinite(nextGap)?nextGap:0)}
}
export function bestPromotionDiscount(promotions,amount){return promotionBreakdown(promotions,amount).promotionDiscount}
export function combinedDiscount(promotions,amount,couponValue){return promotionBreakdown(promotions,amount,couponValue).totalDiscount}
export function promotionRuleText(promotion){
 if(!promotion)return ''
 const threshold=Number(promotion.threshold||promotion.threshold_amount||0),discount=Number(promotion.discount||promotion.discount_amount||0),rate=Number(promotion.discount_rate||0)
 const yuan=v=>`¥${(v/100).toFixed(2).replace(/\.00$/,'')}`
 if(promotion.type==='discount'&&rate>0)return `${threshold>0?`满${yuan(threshold)} `:''}${rate/10}折`
 if(threshold>0&&discount>0)return `满${yuan(threshold)}减${yuan(discount)}`
 if(discount>0)return `立减${yuan(discount)}`
 return promotion.description||'优惠活动'
}
export function promotionDisplayName(promotion){return promotion?.title||promotion?.name||'满减活动'}
