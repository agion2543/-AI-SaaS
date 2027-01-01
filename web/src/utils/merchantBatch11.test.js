import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'

const read = (path) => readFileSync(new URL(path, import.meta.url), 'utf8')

test('batch 1-1 C: PC product page shows the real store context', () => {
  const page = read('../views/merchants/MerchantStoreProductsView.vue')
  assert.ok(page.includes('fetchMerchantStores'))
  assert.ok(page.includes('Number(item.id) === storeId'))
  assert.ok(page.includes('`门店 ID ${storeId}`'))
  assert.ok(page.includes('新增商品 · ${storeLabel}'))
  assert.ok(page.includes('编辑商品 · ${storeLabel}'))
  assert.ok(page.includes('批量导入商品 · ${storeLabel}'))
  assert.ok(page.includes('下架「${storeLabel}」'))
  assert.ok(page.includes('批量${actionLabel} · ${storeLabel.value}'))
})

test('batch 1-1 C: mobile single-store mode names the store, multi-store keeps tabs', () => {
  // UI 批5：选门店收进 SqStorePicker（单店显店名、多店横滑页签），语义不变
  const page = read('../mobile/merchant/MerchantProducts.vue')
  assert.ok(page.includes('<SqStorePicker :stores="stores"'))
  const picker = read('../components/mobile/SqStorePicker.vue')
  assert.ok(picker.includes('stores.length > 1'))
  assert.ok(picker.includes('stores.length === 1'))
  assert.ok(picker.includes('{{ stores[0].name }}'))
})

test('batch 1-1 A: merchant amount wording has no bare ROI / 实收 labels', () => {
  const files = [
    '../views/merchants/MerchantFinanceView.vue',
    '../views/merchants/MerchantOrdersView.vue',
    '../views/merchants/MerchantOrderDetailView.vue',
    '../views/merchants/MerchantPromotionsView.vue',
    '../views/merchants/MerchantCustomersView.vue',
    '../views/merchants/MerchantSubscriptionView.vue',
    '../mobile/merchant/MerchantOrders.vue',
    '../mobile/merchant/MerchantOrderDetail.vue'
  ]
  for (const file of files) {
    const page = read(file)
    assert.ok(!page.includes('ROI'), `${file} still mentions ROI`)
    assert.ok(!page.includes('实收'), `${file} still mentions 实收`)
    assert.ok(!page.includes('支付转化率'), `${file} still mentions 支付转化率`)
  }
  const promotions = read('../views/merchants/MerchantPromotionsView.vue')
  assert.ok(promotions.includes('效果判断'))
  assert.ok(promotions.includes('带单支付比例'))
  assert.ok(promotions.includes('活动关联已确认金额'))
})
