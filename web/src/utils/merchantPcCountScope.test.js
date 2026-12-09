import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import test from 'node:test'
import {
  ORDER_COUNT_SCOPE_NOTE,
  PRODUCT_QUALITY_SCOPE_NOTE,
  buildMerchantProductListParams,
  createLatestRequestTracker,
  createMerchantProductListLoader,
  filterMerchantProductsByQuality,
  merchantProductEmptyDescription,
  merchantProductPageMetrics,
  merchantProductServerFilterChange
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
  assert.match(products, /serverCategories\.value = productLoader\.state\.categories/)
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
  assert.equal(
    merchantProductEmptyDescription({ hasServerFilter: true }),
    '当前筛选无结果，清空搜索条件后可恢复列表')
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

const deferred = () => {
  let resolve
  let reject
  const promise = new Promise((res, rej) => { resolve = res; reject = rej })
  return { promise, resolve, reject }
}
const pageResponse = (list, total, categories = []) => ({ data: { list, total, categories } })

test('A-6 fix load failure clears old products/total instead of posing as new result', async () => {
  const first = deferred()
  const second = deferred()
  const queue = [first, second]
  const queued = createMerchantProductListLoader(() => queue.shift().promise)
  const okLoad = queued.load({ keyword: '串' })
  first.resolve(pageResponse([{ id: 1, name: '羊肉串' }], 30, ['烧烤']))
  const ok = await okLoad
  assert.equal(ok.committed, true)
  assert.equal(queued.state.total, 30)
  assert.equal(queued.state.products.length, 1)
  assert.equal(queued.state.loadFailed, false)

  const failLoad = queued.load({ keyword: '不存在' })
  second.reject(Object.assign(new Error('boom'), { response: { data: { message: '搜索失败' } } }))
  const failed = await failLoad
  assert.equal(failed.committed, true)
  assert.equal(failed.ok, false)
  assert.deepEqual(queued.state.products, [])
  assert.equal(queued.state.total, 0)
  assert.deepEqual(queued.state.categories, [])
  assert.equal(queued.state.loadFailed, true)
  assert.equal(queued.state.errorMessage, '搜索失败')
  assert.equal(queued.state.loading, false)
  // Failure wording is distinct from server-empty and quality-empty.
  assert.equal(
    merchantProductEmptyDescription({ loadFailed: true, quality: 'missing_image', pageCount: 0, hasServerFilter: true }),
    '商品加载失败，当前筛选结果不可用，请重试')
})

test('A-6 fix real Promise race: slow earlier response never overwrites newer', async () => {
  const slow = deferred()
  const fast = deferred()
  const queue = [slow, fast]
  const loader = createMerchantProductListLoader(() => queue.shift().promise)
  const slowLoad = loader.load({ keyword: '旧' })
  const fastLoad = loader.load({ keyword: '新' })
  fast.resolve(pageResponse([{ id: 2, name: '新结果' }], 1))
  const fastResult = await fastLoad
  assert.equal(fastResult.committed, true)
  assert.equal(loader.state.products[0].name, '新结果')
  // Earlier request resolves afterwards: dropped, state untouched.
  slow.resolve(pageResponse([{ id: 1, name: '旧结果' }], 99))
  const slowResult = await slowLoad
  assert.equal(slowResult.committed, false)
  assert.equal(loader.state.products[0].name, '新结果')
  assert.equal(loader.state.total, 1)
  assert.equal(loader.state.loading, false)

  // Stale failure likewise must not clear the newer success.
  const staleFail = deferred()
  const fresh = deferred()
  const queue2 = [staleFail, fresh]
  const loader2 = createMerchantProductListLoader(() => queue2.shift().promise)
  const staleLoad = loader2.load({ keyword: '旧' })
  const freshLoad = loader2.load({ keyword: '新' })
  fresh.resolve(pageResponse([{ id: 3 }], 5))
  await freshLoad
  staleFail.reject(new Error('late failure'))
  const staleResult = await staleLoad
  assert.equal(staleResult.committed, false)
  assert.equal(loader2.state.total, 5)
  assert.equal(loader2.state.loadFailed, false)
})

test('A-6 fix quality filter is page-local, cleared on server-filter change', () => {
  const rows = [
    { id: 1, image_url: 'a.png', description: 'x', sort: 10 },
    { id: 2, image_url: '', description: '', sort: 120 }
  ]
  assert.deepEqual(filterMerchantProductsByQuality(rows, 'missing_image').map((r) => r.id), [2])
  assert.deepEqual(filterMerchantProductsByQuality(rows, 'missing_description').map((r) => r.id), [2])
  assert.deepEqual(filterMerchantProductsByQuality(rows, 'sort_late').map((r) => r.id), [2])
  assert.deepEqual(filterMerchantProductsByQuality(rows, '').map((r) => r.id), [1, 2])
  // Quality alone with no page match: accurate page-scoped wording.
  assert.equal(
    merchantProductEmptyDescription({ quality: 'missing_image', pageCount: 2 }),
    '当前页没有符合该运营问题的商品')
  // Server-filter empty (no page rows) is not blamed on quality.
  assert.equal(
    merchantProductEmptyDescription({ quality: 'missing_image', pageCount: 0, hasServerFilter: true }),
    '当前筛选无结果，清空搜索条件后可恢复列表')
  // keyword/category/status change: page resets, selection and quality cleared.
  assert.deepEqual(
    merchantProductServerFilterChange({ quality: 'missing_image' }),
    { page: 1, selected: [], quality: '' })
  // Ops-card path (set quality + clear status together) preserves quality.
  assert.deepEqual(
    merchantProductServerFilterChange({ preserveQuality: true, quality: 'missing_image' }),
    { page: 1, selected: [], quality: 'missing_image' })
  // Combined server params never carry the page-local quality filter.
  assert.deepEqual(
    buildMerchantProductListParams({ keyword: '串', category: '烧烤', status: 'active', quality: 'missing_image' }, 1, 20),
    { page: 1, page_size: 20, keyword: '串', category: '烧烤', status: 'active' })
})

test('A-6 fix products page wiring: failure state, quality clearing, empty wording', () => {
  assert.match(products, /createMerchantProductListLoader/)
  assert.match(products, /loadFailed\.value = productLoader\.state\.loadFailed/)
  assert.match(products, /加载失败，结果不可用/)
  assert.match(products, /:description="emptyDescription"/)
  assert.match(products, /v-if="loadFailed"[^>]*@click="load">重新加载/)
  // Server-filter watchers clear quality via the shared change helper.
  assert.match(products, /applyServerFilterChange\(\)/)
  assert.match(products, /applyServerFilterChange\(preserveQuality\)/)
  assert.match(products, /merchantProductServerFilterChange\(\{ preserveQuality, quality: filters\.quality \}\)/)
  assert.match(products, /watch\(\(\) => filters\.quality/)
  assert.match(products, /filterMerchantProductsByQuality\(products\.value, filters\.quality\)/)
})
