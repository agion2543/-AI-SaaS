// 代客点单菜品搜索：按菜名/分类过滤（大小写不敏感、去首尾空格）。
// 已选数量独立保存，搜索过滤不清除已选（见 MerchantCounterOrder quantities）。
export function filterCounterProducts(products = [], keyword = '') {
  const kw = String(keyword || '').trim().toLowerCase()
  if (!kw) return [...products]
  return products.filter(p =>
    String(p?.name || '').toLowerCase().includes(kw) ||
    String(p?.category || '').toLowerCase().includes(kw))
}
