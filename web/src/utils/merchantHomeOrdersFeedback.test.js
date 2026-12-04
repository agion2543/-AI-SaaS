import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const merchantHome = await readFile(new URL('../mobile/merchant/MerchantHome.vue', import.meta.url), 'utf8')

test('H5 home distinguishes loading from successful zero-valued order summaries', () => {
  assert.ok(merchantHome.includes("const orderSummaryStatus = ref('loading')"))
  assert.ok(merchantHome.includes('v-if="loading" class="loading-container"'))
  assert.ok(merchantHome.includes('data-home-section="orders"'))
  assert.ok(merchantHome.includes("orderSummaryStatus.value = 'ready'"))
  assert.ok(merchantHome.includes('当前没有待处理订单'))
})

test('H5 home reports request failure instead of showing an empty result and exposes retry', () => {
  assert.ok(merchantHome.includes("orderSummaryStatus.value = 'error'"))
  assert.ok(merchantHome.includes('订单摘要加载失败'))
  assert.match(merchantHome, /@click="loadOrders">重试<\/button>/)
  assert.ok(merchantHome.includes("if (!orderList) throw new Error('订单接口未返回有效列表')"))
})
