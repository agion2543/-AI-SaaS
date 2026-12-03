// 后端 NormalizePage 会把 page_size>100 压成 10，财务/活动汇总不能靠
// 一次 page_size=500 拉全量；按 100/页顺序拉完 total，超限明确报错。
export async function fetchAllMerchantOrders(fetchPage, params = {}, { pageSize = 100, maxPages = 100 } = {}) {
  const rows = []
  let total = null
  for (let page = 1; page <= maxPages; page += 1) {
    const res = await fetchPage({ ...params, page, page_size: pageSize })
    const data = res?.data ?? res ?? {}
    const list = Array.isArray(data?.list) ? data.list : (Array.isArray(data?.items) ? data.items : (Array.isArray(data) ? data : []))
    rows.push(...list)
    if (Number.isFinite(Number(data?.total))) total = Number(data.total)
    if (total !== null && rows.length >= total) return rows
    if (list.length < pageSize) return rows
  }
  throw new Error(`订单数量超过 ${maxPages * pageSize} 条，请缩小筛选范围后重试`)
}
