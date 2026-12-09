import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  ORDER_COUNT_SCOPE_NOTE,
  PRODUCT_QUALITY_SCOPE_NOTE,
  buildMerchantProductListParams,
  createLatestRequestTracker,
  merchantProductPageMetrics
} from './merchantPcCountScope.js'

const read = (rel) => readFileSync(new URL(rel, import.meta.url), 'utf8')
const stores = read('../views/merchants/MerchantStoresView.vue')
const products = read('../views/merchants/MerchantStoreProductsView.vue')
const orders = read('../views/merchants/MerchantOrdersView.vue')

test('A-6 product search params: keyword covers name/description, category/status/combo/clear/page', () => {
  // Backend keyword matches name OR description; one param serves both.
  assert.deepEqual(buildMerchantProductListParams({ keyword: ' 羊肉串 ' }, 1, 20),
    { page: 1, page_size: 20, keyword: '羊肉串' })
  assert.deepEqual(buildMerchantProductListParams({ keyword: '微辣' }, 1, 20),
    { page: 1, page_size: 20, keyword: '微辣' })
  assert.deepEqual(buildMerchantProductListParams({ category: '烧烤' }, 1, 20),
    { page: 1, page_size: 20, category: '烧烤' })
  assert.deepEqual(buildMerchantProductListParams({ status: 'inactive' }, 1, 20),
    { page: 1, page_size: 20, status: 'inactive' })
  assert.deepEqual(
    buildMerchantProductListParams({ keyword: '串', category: '烧烤', status: 'active' }, 3, 20),
    { page: 3, page_size: 20, keyword: '串', category: '烧烤', status: 'active' })
  // Cleared conditions are omitted so the full list is restored.
  assert.deepEqual(buildMerchantProductListParams({ keyword: '', category: '', status: '' }, 1, 20),
    { page: 1, page_size: 20 })
})

test('A-6 product search race: only latest request commits', () => {
  const tracker = createLatestRequestTracker()
  const slow = tracker.begin()
  const fast = tracker.begin()
  assert.equal(tracker.isLatest(slow), false)
  assert.equal(tracker.isLatest(fast), true)
})

test('A-6 product page metrics are current-page only', () => {
  const rows = [
    { status: 'active', image_url: 'a.png', description: 'x', sort: 10 },
    { status: 'active', image_url: '', description: '', sort: 100 },
    { status: 'inactive', image_url: '', description: 'y', sort: 120 }
  ]
  assert.deepEqual(merchantProductPageMetrics(rows), {
    pageCount: 3, active: 2, inactive: 1,
    missingImage: 2, missingDescription: 1, lateSort: 2
  })
  assert.deepEqual(merchantProductPageMetrics([]), {
    pageCount: 0, active: 0, inactive: 0,
    missingImage: 0, missingDescription: 0, lateSort: 0
  })
})

test('A-6 products page wires server search, scheme-a numbers, quality scope', () => {
  assert.match(products, /buildMerchantProductListParams\(filters, page\.value, pageSize\)/)
  assert.match(products, /serverCategories\.value = Array\.isArray\(res\.data\.categories\)/)
  // Filter changes reset page + clear selection; keyword debounced.
  assert.match(products, /watch\(\(\) => filters\.keyword/)
  assert.match(products, /watch\(\(\) => \[filters\.category, filters\.status\]/)
  assert.match(products, /selectedProducts\.value = \[\]/)
  // Scheme a: filtered total separate from page counts, no page/total ratio.
  assert.match(products, /当前筛选结果/)
  assert.match(products, /本页上架/)
  assert.match(products, /本页商品/)
  assert.doesNotMatch(products, /activeCount \}\}<small> \/ \{\{ products\.length/)
  assert.doesNotMatch(products, /activeCount[^\n]*\/[^\n]*total/)
  assert.match(products, /PRODUCT_QUALITY_SCOPE_NOTE/)
  assert.equal(PRODUCT_QUALITY_SCOPE_NOTE, '以下质量指标仅统计当前页已加载商品。')
  for (const label of ['本页缺图商品', '本页缺描述商品', '本页已下架商品', '本页菜单健康度', '本页第 ']) {
    assert.ok(products.includes(label), label)
  }
  // Failure is surfaced, empty-filter state is distinct, quality stays local.
  assert.match(products, /商品加载失败，请稍后重试/)
  assert.match(products, /当前筛选无结果，清空搜索条件后可恢复列表/)
  assert.match(products, /keyword\/category\/status are server-side filters; quality stays page-local/)
})

test('A-6 stores page: total is full count, state cards page-scoped, second-store rule unchanged', () => {
  assert.match(stores, /\{ label: '门店总数', value: total\.value/)
  for (const label of ['本页接单中', '本页暂停接单', '本页手动接单']) {
    assert.ok(stores.includes(label), label)
  }
  // Q3: enabledStores judgement retained, not total/stores.length.
  assert.match(stores, /isBasicFree\.value && enabledStores\.value\.length >= 1/)
  assert.doesNotMatch(stores, /isBasicFree\.value && total\.value/)
})

test('A-6 orders page: unified scope note, tab counts stay page vs filtered total', () => {
  assert.equal(ORDER_COUNT_SCOPE_NOTE, '各状态数量仅统计当前页，‘全部’显示当前筛选结果总数。')
  assert.match(orders, /\{\{ ORDER_COUNT_SCOPE_NOTE \}\}/)
  assert.match(orders, /\{ label: '全部', value: '', count: total\.value \}/)
  assert.match(orders, /count: pageStatusCount\.value\.pending/)
  assert.doesNotMatch(orders, /当前筛选范围/)
  // Amount formulas untouched.
  assert.match(orders, /Math\.max\(orderAmount\(row\) - Number\(row\.refunded_amount \|\| 0\), 0\)/)
})
