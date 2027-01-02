// 经营数据页范围：今日/昨日走后端 period，近7天/近30天/自定义走 custom
// 起止日期（与后端 opsAnalyticsRange 同口径，含首尾）。日期按设备本地日
// 计算，商家手机与门店同为北京时间时与后端归集一致。
export const BUSINESS_DATA_RANGES = [
  { key: 'today', label: '今日' },
  { key: 'yesterday', label: '昨日' },
  { key: 'last7', label: '近7天' },
  { key: 'last30', label: '近30天' },
  { key: 'custom', label: '自定义' }
]

const fmt = (d) => `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`

// Returns overview request params + scope-check fields, or { error }.
export function businessDataRequest(range, custom = {}, now = new Date()) {
  const today = new Date(now.getFullYear(), now.getMonth(), now.getDate())
  const shift = (days) => { const d = new Date(today); d.setDate(d.getDate() + days); return fmt(d) }
  if (range === 'today') return { params: { period: 'today' }, scope: { period: 'today', storeId: 0 } }
  if (range === 'yesterday') return { params: { period: 'yesterday' }, scope: { period: 'yesterday', storeId: 0 } }
  let startDate; let endDate
  if (range === 'last7') { startDate = shift(-6); endDate = shift(0) } else if (range === 'last30') { startDate = shift(-29); endDate = shift(0) } else if (range === 'custom') {
    startDate = String(custom.startDate || ''); endDate = String(custom.endDate || '')
    if (!/^\d{4}-\d{2}-\d{2}$/.test(startDate) || !/^\d{4}-\d{2}-\d{2}$/.test(endDate)) return { error: '请选择开始和结束日期' }
    if (startDate > endDate) return { error: '开始日期不能晚于结束日期' }
    const days = (Date.parse(endDate) - Date.parse(startDate)) / 86400000 + 1
    if (!(days >= 1) || days > 366) return { error: '自定义范围不能超过 366 天' }
  } else return { error: '未知时间范围' }
  return {
    params: { period: 'custom', start_date: startDate, end_date: endDate },
    scope: { period: 'custom', storeId: 0, startDate, endDate }
  }
}

// Bar heights (%) against the range max; zero days keep a visible stub.
export function businessDataBars(trend = []) {
  const rows = Array.isArray(trend) ? trend : []
  const max = Math.max(1, ...rows.map(d => Number(d?.trade_cents || 0)))
  return rows.map(d => ({ ...d, height: Math.max(4, Math.round(Number(d?.trade_cents || 0) / max * 100)) }))
}
