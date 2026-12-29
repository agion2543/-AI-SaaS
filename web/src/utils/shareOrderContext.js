// Proposed common context for the share UI. Provider-specific adapters must
// map their own order formats before calling this function.
export function normalizeShareOrderContext(input = {}) {
  const source = input.source
  if (!['shangqing', 'external', 'self_selected'].includes(source)) {
    return { error: '未知的订单来源' }
  }
  const orderRef = String(input.orderRef ?? '').trim()
  if (source !== 'self_selected' && !orderRef) return { error: '订单来源需要订单引用' }
  if (!Array.isArray(input.items) || !input.items.length) return { error: '请提供菜品' }
  const items = []
  for (const item of input.items) {
    const name = String(item?.name ?? '').trim()
    const quantity = Number(item?.quantity)
    if (!name || !Number.isSafeInteger(quantity) || quantity <= 0) return { error: '菜品信息不完整' }
    items.push({ name, quantity })
  }
  const amountCents = source === 'self_selected' || input.amountCents == null ? null : input.amountCents
  if (amountCents !== null && (!Number.isSafeInteger(amountCents) || amountCents < 0)) {
    return { error: '订单金额格式不正确' }
  }
  return { context: { source, orderRef: source === 'self_selected' ? null : orderRef, items, amountCents } }
}
