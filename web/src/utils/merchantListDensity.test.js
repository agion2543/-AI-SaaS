import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const orders = await readFile(new URL('../views/merchants/MerchantOrdersView.vue', import.meta.url), 'utf8')
const products = await readFile(new URL('../views/merchants/MerchantStoreProductsView.vue', import.meta.url), 'utf8')
const finance = await readFile(new URL('../views/merchants/MerchantFinanceView.vue', import.meta.url), 'utf8')

test('orders list folds advanced filters and caps the action column at 180px', () => {
  assert.ok(orders.includes('title="更多筛选：门店与状态"'))
  const foldAt = orders.indexOf('class="filter-more"')
  const firstScreen = orders.slice(0, foldAt)
  assert.ok(firstScreen.includes('placeholder="搜索订单号、顾客手机号、商品"'))
  assert.ok(firstScreen.includes('>查询</el-button>'))
  const folded = orders.slice(foldAt)
  assert.ok(folded.includes('placeholder="全部门店"'))
  assert.ok(folded.includes('placeholder="全部状态"'))
  assert.ok(orders.includes('<el-table-column label="操作" width="180" fixed="right">'))
  assert.doesNotMatch(orders, /label="操作" width="320"/)
})

test('products list folds advanced filters and caps the action column at 180px', () => {
  assert.ok(products.includes('title="更多筛选：状态、排序与运营问题"'))
  const foldAt = products.indexOf('class="filter-more"')
  const firstScreen = products.slice(0, foldAt)
  assert.ok(firstScreen.includes('placeholder="搜索商品名称、描述"'))
  assert.ok(firstScreen.includes('placeholder="全部分类"'))
  const folded = products.slice(foldAt)
  assert.ok(folded.includes('placeholder="全部状态"'))
  assert.ok(folded.includes('placeholder="排序方式"'))
  assert.ok(folded.includes('placeholder="运营问题"'))
  assert.ok(products.includes('<el-table-column label="操作" width="180" fixed="right">'))
  assert.doesNotMatch(products, /label="操作" width="280"/)
})

test('finance keeps its 4 tabs and gains loading + reasoned empty states', () => {
  for (const name of ['income', 'exception', 'refund', 'settlement']) {
    assert.ok(finance.includes(`name="${name}"`), `missing finance tab: ${name}`)
  }
  assert.equal((finance.match(/v-loading="loading"/g) || []).length, 4)
  assert.ok(finance.includes('暂无已支付扫码订单，调整日期或门店筛选后重试'))
  assert.ok(finance.includes('暂无退款记录，产生退款后出现在这里'))
  assert.ok(finance.includes('暂无结算单，平台生成结算单后出现在这里'))
})
