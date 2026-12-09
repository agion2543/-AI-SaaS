// A-6 count-scope helpers: server-filter params, latest-request race guard,
// and current-page product metrics. Pure functions so scope rules are testable.

export const ORDER_COUNT_SCOPE_NOTE = '各状态数量仅统计当前页，‘全部’显示当前筛选结果总数。'

export const PRODUCT_QUALITY_SCOPE_NOTE = '以下质量指标仅统计当前页已加载商品。'

// Build GET /merchant/stores/:storeId/products params. keyword matches
// name OR description server-side; empty filters are omitted.
export function buildMerchantProductListParams(filters = {}, page = 1, pageSize = 20) {
  const params = { page, page_size: pageSize }
  const keyword = String(filters.keyword || '').trim()
  const category = String(filters.category || '').trim()
  const status = String(filters.status || '').trim()
  if (keyword) params.keyword = keyword
  if (category) params.category = category
  if (status) params.status = status
  return params
}

// Only the most recently begun request may commit its result; stale
// responses (slow earlier search) are dropped instead of overwriting.
export function createLatestRequestTracker() {
  let latest = 0
  return {
    begin() {
      latest += 1
      return latest
    },
    isLatest(token) {
      return token === latest
    }
  }
}

// Metrics over the currently loaded page only — never divide these by the
// server-filtered total.
export function merchantProductPageMetrics(products = []) {
  const rows = Array.isArray(products) ? products : []
  return {
    pageCount: rows.length,
    active: rows.filter((item) => item.status === 'active').length,
    inactive: rows.filter((item) => item.status !== 'active').length,
    missingImage: rows.filter((item) => !String(item.image_url || '').trim()).length,
    missingDescription: rows.filter((item) => !String(item.description || '').trim()).length,
    lateSort: rows.filter((item) => Number(item.sort || 100) >= 100).length
  }
}

// Page-local quality filter (missing image/description, late sort). This
// only filters the currently loaded page; it is never a server filter.
export function matchesMerchantProductQuality(item = {}, quality = '') {
  if (quality === 'missing_image') return !String(item.image_url || '').trim()
  if (quality === 'missing_description') return !String(item.description || '').trim()
  if (quality === 'sort_late') return Number(item.sort || 100) >= 100
  return true
}

export function filterMerchantProductsByQuality(products = [], quality = '') {
  const rows = Array.isArray(products) ? products : []
  return rows.filter((item) => matchesMerchantProductQuality(item, quality))
}

// Server-filter (keyword/category/status) changes start over: first page,
// no stale selection, and the old page-local quality filter is dropped so
// it cannot silently filter the new server result. preserveQuality is only
// for the ops-card path that sets quality and clears status in one action.
export function merchantProductServerFilterChange({ preserveQuality = false, quality = '' } = {}) {
  return { page: 1, selected: [], quality: preserveQuality ? quality : '' }
}

// Empty-state wording keeps load failure, page-local quality filtering,
// server-filter empty, and genuinely-empty distinct from each other.
export function merchantProductEmptyDescription({
  loadFailed = false,
  quality = '',
  pageCount = 0,
  hasServerFilter = false,
  canWrite = false
} = {}) {
  if (loadFailed) return '商品加载失败，当前筛选结果不可用，请重试'
  if (quality && pageCount > 0) return '当前页没有符合该运营问题的商品'
  if (hasServerFilter) return '当前筛选无结果，清空搜索条件后可恢复列表'
  return canWrite
    ? '暂无商品，先新增一个商品，顾客扫码页会实时同步展示'
    : '暂无可查看商品，续费后可新增商品'
}

// Loader owning list/total/categories state. A failed latest request
// clears previous data so old results never pose as the new filter's
// result; stale responses (success or failure) never commit.
export function createMerchantProductListLoader(fetchPage) {
  const tracker = createLatestRequestTracker()
  const state = {
    products: [],
    total: 0,
    categories: [],
    loading: false,
    loadFailed: false,
    errorMessage: ''
  }
  async function load(params) {
    const token = tracker.begin()
    state.loading = true
    try {
      const res = await fetchPage(params)
      if (!tracker.isLatest(token)) return { committed: false, ok: false, state }
      state.products = Array.isArray(res?.data?.list) ? res.data.list : []
      state.total = Number(res?.data?.total || 0)
      state.categories = Array.isArray(res?.data?.categories) ? res.data.categories : []
      state.loadFailed = false
      state.errorMessage = ''
      return { committed: true, ok: true, state }
    } catch (err) {
      if (!tracker.isLatest(token)) return { committed: false, ok: false, state }
      state.products = []
      state.total = 0
      state.categories = []
      state.loadFailed = true
      state.errorMessage = err?.response?.data?.message || '商品加载失败，请稍后重试'
      return { committed: true, ok: false, state }
    } finally {
      if (tracker.isLatest(token)) state.loading = false
    }
  }
  return { state, load }
}
