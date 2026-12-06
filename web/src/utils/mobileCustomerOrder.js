export const isValidCustomerPhone = (value) => /^1\d{10}$/.test(String(value || '').trim())

export const customerResponseList = (response) => {
  const list = response?.data?.list
  return Array.isArray(list) ? list : []
}

export const customerProductCategoryName = (product) => (
  String(product?.category || product?.category_name || '').trim() || '默认分类'
)

// The public product API exposes category as a string. Derive the mobile
// sidebar from that field (with legacy category_name as a fallback) so counts
// and filtering agree instead of falling back to an empty "all" badge.
export const customerProductCategories = (products = []) => {
  const counts = new Map()
  for (const product of Array.isArray(products) ? products : []) {
    const name = customerProductCategoryName(product)
    counts.set(name, (counts.get(name) || 0) + 1)
  }
  return [
    { id: 'all', name: '全部商品', count: Array.isArray(products) ? products.length : 0 },
    ...Array.from(counts.entries()).map(([name, count]) => ({ id: name, name, count }))
  ]
}

// Sidebar badges represent selected quantity, not how many products exist in
// a category. Returning 0 lets positiveBadgeValue hide the badge entirely.
export const customerSelectedCategoryCount = (products = [], cart = {}, categoryId = 'all') => (
  (Array.isArray(products) ? products : []).reduce((sum, product) => {
    if (categoryId !== 'all' && customerProductCategoryName(product) !== categoryId) return sum
    const entry = cart?.[product.id]
    const quantity = Number(entry && typeof entry === 'object' ? entry.quantity : entry)
    return sum + (Number.isFinite(quantity) && quantity > 0 ? quantity : 0)
  }, 0)
)

export const fetchCustomerCouponsForPhone = async (fetchCoupons, storeId, phone) => {
  const normalizedPhone = String(phone || '').trim()
  if (!isValidCustomerPhone(normalizedPhone)) return null
  const response = await fetchCoupons(storeId, { phone: normalizedPhone })
  return customerResponseList(response)
}

export const buildCustomerOrderPayload = ({
  storeId,
  customerPhone = '',
  customerNote = '',
  shareCode = '',
  couponNo = '',
  paymentChannel = 'merchant_qr',
  payMode = 'page',
  items = []
}) => ({
  store_id: Number(storeId),
  customer_phone: String(customerPhone || '').trim(),
  customer_note: String(customerNote || '').trim(),
  share_code: String(shareCode || '').trim(),
  coupon_no: String(couponNo || '').trim(),
  payment_channel: paymentChannel,
  pay_mode: payMode,
  items: items.map((item) => ({
    product_id: Number(item.product_id ?? item.id),
    quantity: Number(item.quantity ?? item.count),
    price: Number(item.price)
  }))
})

export const isDevMockPaymentFlagEnabled = (env) => (
  env?.DEV === true && env?.VITE_ENABLE_MOCK_PAYMENT === 'true'
)

export const isCustomerOrderPaid = (order) => Boolean(order?.paid_at)
