import test from 'node:test'
import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

const read = (path) => readFile(new URL(path, import.meta.url), 'utf8')

test('platform customer list has a store filter wired to the API', async () => {
  const view = await read('../views/users/UsersView.vue')
  assert.ok(view.includes('按门店筛选'))
  assert.ok(view.includes('filters.store_id'))
  assert.ok(view.includes('storeOptions'))
  assert.ok(view.includes('store_id: filters.store_id || undefined'))
})

test('customer ordering pages keep legal links only in a small footer', async () => {
  const mobile = await read('../mobile/customer/CustomerStore.vue')
  const pc = await read('../views/customer/CustomerStoreView.vue')
  for (const view of [mobile, pc]) {
    assert.ok(view.includes('customer-footer'))
    assert.ok(view.includes('隐私政策'))
    assert.ok(view.includes('顾客服务告知'))
    assert.ok(view.includes('CustomerPrivacyPanel'))
    assert.doesNotMatch(view, /《顾客服务告知》/)
    assert.doesNotMatch(view, /个人信息权利申请（查询/)
  }
  // Footer comes after the product list on mobile, not in the main flow.
  assert.ok(mobile.indexOf('customer-footer') > mobile.indexOf('product-list'))
})

test('AI usage is a weekly percentage, not a daily count', async () => {
  const view = await read('../views/merchants/MerchantAIView.vue')
  assert.ok(view.includes('本周 AI 用量'))
  assert.ok(view.includes('每周刷新'))
  assert.ok(view.includes('used_percent'))
  assert.ok(view.includes('不直接做图或做视频'))
  assert.doesNotMatch(view, /今日 AI 可用额度/)
  assert.doesNotMatch(view, /aiQuota\.limit/)
  assert.doesNotMatch(view, /生成次数已经用完/)
})
