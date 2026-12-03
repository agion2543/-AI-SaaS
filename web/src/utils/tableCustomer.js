const TABLE_CODE_PATTERN = /^[a-zA-Z0-9_-]{32,64}$/

export const tableSessionCustomerState = (snapshot) => {
  const status = snapshot?.status || ''
  if (status === 'dining' || snapshot?.add_dishes) {
    return {
      locked: false,
      addDishes: true,
      statusText: '本桌正在就餐，可继续加菜；加菜会生成新订单',
      tagText: '继续加菜'
    }
  }
  if (status === 'cleaning') {
    return {
      locked: true,
      addDishes: false,
      statusText: '本桌待清台，不能加菜；请等待门店清理完成',
      tagText: '待清台'
    }
  }
  if (status === 'checkout_locked' || snapshot?.locked) {
    return {
      locked: true,
      addDishes: false,
      statusText: '本桌已有订单待处理，购物车已锁定',
      tagText: '已锁定'
    }
  }
  return {
    locked: false,
    addDishes: false,
    statusText: '同桌顾客可共同选购',
    tagText: '可点单'
  }
}

const tableAccessKey = (storeId, tableNo) => `table_access_${Number(storeId)}_${Number(tableNo)}`

export const rememberTableAccess = (storage, { storeId, tableNo, tableCode } = {}) => {
  const normalizedStoreId = Number(storeId)
  const normalizedTableNo = Number(tableNo)
  const normalizedCode = String(tableCode || '')
  if (!storage || !Number.isInteger(normalizedStoreId) || normalizedStoreId <= 0 ||
    !Number.isInteger(normalizedTableNo) || normalizedTableNo <= 0 ||
    !TABLE_CODE_PATTERN.test(normalizedCode)) return false
  try {
    storage.setItem(tableAccessKey(normalizedStoreId, normalizedTableNo), JSON.stringify({
      store_id: normalizedStoreId,
      table_no: normalizedTableNo,
      table_code: normalizedCode
    }))
    return true
  } catch {
    return false
  }
}

export const readTableAccess = (storage, storeId, tableNo) => {
  const normalizedStoreId = Number(storeId)
  const normalizedTableNo = Number(tableNo)
  if (!storage || !Number.isInteger(normalizedStoreId) || normalizedStoreId <= 0 ||
    !Number.isInteger(normalizedTableNo) || normalizedTableNo <= 0) return null
  try {
    const parsed = JSON.parse(storage.getItem(tableAccessKey(normalizedStoreId, normalizedTableNo)) || 'null')
    if (Number(parsed?.store_id) !== normalizedStoreId ||
      Number(parsed?.table_no) !== normalizedTableNo ||
      !TABLE_CODE_PATTERN.test(String(parsed?.table_code || ''))) return null
    return {
      storeId: normalizedStoreId,
      tableNo: normalizedTableNo,
      tableCode: String(parsed.table_code)
    }
  } catch {
    return null
  }
}
