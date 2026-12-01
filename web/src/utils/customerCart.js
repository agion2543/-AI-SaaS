/**
 * 顾客端购物车本地持久化（`cart_<storeId>`）。
 *
 * 只存正整数数量。0 / 负数 / 非整数 / 非数字条目在写盘与读盘时一律剪掉，
 * 不再加回来。
 *
 * 背景：门店页每个商品都绑了一个 van-stepper（`v-model="cart[product.id]"`，
 * `:min="0"`）。Vant stepper 在挂载时会对未绑定的值用 `default-value`（0）
 * 补发一次 `update:modelValue`，于是所有已渲染商品都会先在内存购物车里
 * 留下一个 0 数量条目；下一次写盘就把 `{"17":1,"18":0,"19":0}` 这类脏数据
 * 持久化下来。合计与件数不受影响（0 本来就不计入），但脏条目会一直残留。
 * 桌模式不受影响：桌模式不写 localStorage，购物车只来自服务端快照，而
 * 服务端 `set quantity=0` 会直接删行，快照里不可能出现 0 数量行。
 */

export function pruneCartEntries(cart) {
  const pruned = {}
  if (!cart || typeof cart !== 'object') return pruned
  for (const [id, count] of Object.entries(cart)) {
    const quantity = Number(count)
    if (Number.isInteger(quantity) && quantity > 0) pruned[id] = quantity
  }
  return pruned
}

function storageKey(storeId) {
  return `cart_${storeId}`
}

export function saveCustomerCart(storeId, cart) {
  if (typeof localStorage === 'undefined') return
  try {
    localStorage.setItem(storageKey(storeId), JSON.stringify(pruneCartEntries(cart)))
  } catch (e) {
    // 隐私模式等写盘失败时不阻塞点单流程。
  }
}

export function loadCustomerCart(storeId) {
  if (typeof localStorage === 'undefined') return {}
  try {
    const saved = localStorage.getItem(storageKey(storeId))
    if (!saved) return {}
    const pruned = pruneCartEntries(JSON.parse(saved))
    // 读到旧脏数据时顺手写回剪干净的结果，0 条目不再加回来。
    if (JSON.stringify(pruned) !== saved) {
      localStorage.setItem(storageKey(storeId), JSON.stringify(pruned))
    }
    return pruned
  } catch (e) {
    return {}
  }
}
