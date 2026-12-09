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
