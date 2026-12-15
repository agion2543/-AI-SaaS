// Merchant mobile home metric credibility helpers (M-C-C).
//
// The top "today" metrics and the overview section are independent scopes:
// the overview period/store filter must never relabel the today metrics,
// and a local sample (e.g. the latest 20 orders) must never stand in for
// the backend today summary. A summary is only trusted when its echoed
// scope (period / store_id / dates) matches the request that produced it.

function isNonNegativeInteger(value) {
  return typeof value === 'number' && Number.isFinite(value) && Number.isInteger(value) && value >= 0
}

function isDateString(value) {
  return typeof value === 'string' && /^\d{4}-\d{2}-\d{2}$/.test(value)
}

// Validate an overview summary against the exact scope that was requested.
// request: { period, storeId, startDate, endDate } (storeId 0 = all stores).
export function overviewScopeMatches(summary, request) {
  if (!summary || typeof summary !== 'object' || Array.isArray(summary)) return false
  if (!request || typeof request !== 'object') return false
  const period = request.period || 'today'
  if (summary.period !== period) return false
  if (Number(summary.store_id ?? -1) !== Number(request.storeId || 0)) return false
  if (!isDateString(summary.start_date) || !isDateString(summary.end_date)) return false
  if (summary.start_date > summary.end_date) return false
  if (period === 'custom') {
    if (summary.start_date !== request.startDate || summary.end_date !== request.endDate) return false
  }
  if (period === 'today' && summary.start_date !== summary.end_date) return false
  return true
}

// A today summary is only usable for the top metrics when it is the
// backend "today, all stores" scope with well-formed counters. Returns a
// normalized copy, or null when the payload cannot be trusted (unknown
// must render as unknown, never as zero or an estimate).
export function validatedTodaySummary(summary) {
  if (!overviewScopeMatches(summary, { period: 'today', storeId: 0 })) return null
  if (!isNonNegativeInteger(summary.order_count)) return null
  if (!isNonNegativeInteger(summary.trade_cents)) return null
  if (!isNonNegativeInteger(summary.merchant_confirmed_cents)) return null
  if (!isNonNegativeInteger(summary.unverified_cents)) return null
  return {
    orderCount: summary.order_count,
    tradeCents: summary.trade_cents,
    merchantConfirmedCents: summary.merchant_confirmed_cents,
    unverifiedCents: summary.unverified_cents,
    startDate: summary.start_date,
    endDate: summary.end_date
  }
}

// Display state for the top today metrics.
// - staff: never estimated, always unknown with a permission note
// - ready: validated backend values (a real zero stays zero)
// - stale: refresh failed, previous validated values kept and labelled
// - error/loading: unknown, rendered as an em dash, never zero
export function todayMetricDisplay({ isStaff, status, summary } = {}) {
  if (isStaff) return { kind: 'staff', ordersText: '—', revenueCents: null, note: '当前账号暂无该项统计权限' }
  if ((status === 'ready' || status === 'stale') && summary) {
    return {
      kind: status,
      ordersText: String(summary.orderCount),
      revenueCents: summary.tradeCents,
      note: status === 'stale' ? '今日指标刷新失败，显示上一次数据' : ''
    }
  }
  if (status === 'error') return { kind: 'error', ordersText: '—', revenueCents: null, note: '今日指标加载失败' }
  return { kind: 'loading', ordersText: '—', revenueCents: null, note: '' }
}

// AI summary copy may only quote numbers from the validated today summary;
// any other state falls back to number-free copy.
export function aiTodaySummarySource({ isStaff, status, summary } = {}) {
  if (isStaff || !summary) return null
  if (status !== 'ready' && status !== 'stale') return null
  return summary
}
