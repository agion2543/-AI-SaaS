import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const orders = await readFile(new URL('../views/merchants/MerchantOrdersView.vue', import.meta.url), 'utf8')
const products = await readFile(new URL('../views/merchants/MerchantStoreProductsView.vue', import.meta.url), 'utf8')
const detail = await readFile(new URL('../views/merchants/MerchantOrderDetailView.vue', import.meta.url), 'utf8')

test('UI V1 order/product pages use PageHeader and summary strip, no hero or metric cards', () => {
  for (const page of [orders, products]) {
    assert.ok(page.includes('<PageHeader'))
    assert.doesNotMatch(page, /PageHero|MetricCard|linear-gradient|radial-gradient/)
    assert.doesNotMatch(page, /库存管理|库存数量/)
  }
  assert.ok(orders.includes('class="orders-strip"'))
  assert.ok(products.includes('class="products-strip"'))
})

test('UI V1 keeps order refund and product shelf actions wired', () => {
  assert.ok(orders.includes('@click="confirmPayment(row)"'))
  assert.ok(detail.includes('v-model="refundDrawerVisible"'))
  assert.ok(detail.includes('@click="openManualRefundForm"'))
  assert.ok(products.includes('@confirm="disableProduct(row)"'))
  assert.ok(products.includes('@click="enableProduct(row)"'))
  assert.ok(products.includes('@click="openEdit(row)"'))
})
