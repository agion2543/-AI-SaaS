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

test('orders table keeps key columns visible without separate low-priority columns', () => {
  assert.ok(orders.includes('class="orders-table-wrap"'))
  assert.ok(orders.includes('label="金额 / 收款" width="165"'))
  assert.ok(orders.includes('退款后净额 {{ formatMoney(netReceived(row)) }}'))
  assert.ok(orders.includes('label="备注" width="80"'))
  assert.doesNotMatch(orders, /label="退款后净额"/)
  assert.doesNotMatch(orders, /label="顾客备注"/)
  assert.doesNotMatch(orders, /label="内部备注"/)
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

test('Doubao P0: small confirms are Popconfirm, batch submits guard double-clicks, empties carry an action', async () => {
  const detail = await readFile(new URL('../views/merchants/MerchantOrderDetailView.vue', import.meta.url), 'utf8')
  // Close-order used to be a Modal; a small confirm is a Popconfirm.
  assert.ok(orders.includes('@confirm="close(row)"'))
  assert.ok(orders.includes('title="确认关闭这笔订单吗？关闭后不再计入待接单。"'))
  assert.ok(detail.includes('@confirm="close"'))
  assert.ok(detail.includes('title="确认关闭这笔订单吗？"'))
  // High-stakes confirms stay Modal: payment check and refund.
  assert.ok(orders.includes("ElMessageBox.confirm(confirmPaymentHtml(row), '确认收款核对'"))
  assert.ok(detail.includes("ElMessageBox.confirm('请确认退款金额和原因。"))
  // Batch submits cannot double-fire.
  assert.ok(orders.includes('const batchSaving = ref(false)'))
  assert.ok(orders.includes(':loading="batchSaving" @click="batchAccept"'))
  assert.ok(orders.includes(':loading="batchSaving" @click="batchComplete"'))
  // Product off-shelf had no confirm at all; now a Popconfirm.
  assert.ok(products.includes('@confirm="disableProduct(row)"'))
  assert.ok(products.includes('下架「${storeLabel}」的该商品后顾客端不再展示，可随时重新上架。'))
  // Empty states carry a reason and a primary action.
  assert.ok(orders.includes('<el-button type="primary" plain @click="resetFilters">清空筛选</el-button>'))
  assert.ok(products.includes(':description="emptyDescription"')) // wording in merchantProductEmptyDescription, covered by merchantPcCountScope.test.js
  assert.ok(products.includes('@click="openCreate">新增商品</el-button>'))
})

test('A-7 orders list precedes handoff and queue, notice and refresh stay', () => {
  assert.ok(orders.indexOf('title="订单列表"') < orders.indexOf('class="cashier-handoff"'))
  assert.ok(orders.indexOf('title="订单列表"') < orders.indexOf('class="queue-board"'))
  assert.ok(orders.includes('class="order-notice"'))
  assert.ok(orders.includes('自动刷新'))
  assert.ok(orders.includes('@click="orderNotice.go"'))
})

test('A-7 products quality and launch check fold above search, stats kept', () => {
  assert.ok(products.includes('title="展开查看本页质量指标与开卖检查"'))
  assert.ok(products.indexOf('class="quality-more"') < products.indexOf('placeholder="搜索商品名称、描述"'))
  assert.ok(products.includes('PRODUCT_QUALITY_SCOPE_NOTE'))
  assert.ok(products.includes('class="ops-focus"'))
  assert.ok(products.includes('class="launch-board"'))
  assert.ok(products.includes('当前筛选结果'))
  assert.ok(products.includes('本页上架'))
})
