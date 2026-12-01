import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const merchantHome = await readFile(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')
const merchantGroupBuy = await readFile(new URL('../mobile/merchant/MerchantGroupBuy.vue', import.meta.url), 'utf8')

test('H5 home formats API cent amounts as yuan for revenue and order cards', () => {
  assert.ok(merchantHome.includes("import { formatCents } from '@/utils/productPricing'"))
  // Count Up keeps raw cents in stats and formats at render time, so the
  // yuan formatting lives in the template bindings, not the assignment.
  assert.ok(merchantHome.includes('{{ formatCents(stats.todayRevenue) }}'))
  assert.ok(merchantHome.includes('{{ formatCents(stats.monthRevenue) }}'))
  assert.ok(merchantHome.includes('formatCents(order.total_amount ?? order.amount ?? 0)'))
  assert.ok(merchantHome.includes('收款按付款确认时间统计且未扣退款'))
})

test('H5 monthly order summary does not show zero values while loading or after failure', () => {
  assert.match(merchantHome, /本月订单与收款[\s\S]*?<div v-if="orderSummaryStatus === 'loading'"[\s\S]*?<div v-else-if="orderSummaryStatus === 'error'"[\s\S]*?<van-grid v-else :column="2" :gutter="10">/)
})

test('H5 group-buy metrics disclose the 100-store coverage limit on the group-buy page', () => {
  // Phase 3: the home summary block was removed; the coverage disclosure
  // lives on the group-buy page where the metrics are now viewed.
  assert.ok(merchantGroupBuy.includes('最多读取 100 家'))
  assert.ok(merchantGroupBuy.includes('超出部分不在此页显示'))
  assert.ok(merchantGroupBuy.includes('累计跳转点击'))
  assert.ok(merchantGroupBuy.includes('点击量不代表订单或收入'))
  assert.doesNotMatch(merchantHome, /已读取门店累计跳转点击|promotionSummary/)
})
